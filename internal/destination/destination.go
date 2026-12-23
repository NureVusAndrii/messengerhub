package destination

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"messengerhub/internal/messenger"
)

const DefaultConfigPath = "targets.json"

var validName = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
var validEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Destination represents a configured message recipient.
type Destination struct {
	Platform   string `json:"platform"`
	TokenEnv   string `json:"token_env,omitempty"`
	ChatIDEnv  string `json:"chat_id_env,omitempty"`
	WebhookEnv string `json:"webhook_env,omitempty"`
}

// Target represents a resolved message destination.
type Target struct {
	Name        string
	Platform    string
	Destination Destination
	Builtin     bool
}

// Registry contains named destinations and destination groups.
type Registry struct {
	Destinations map[string]Destination `json:"destinations"`
	Groups       map[string][]string    `json:"groups"`
}

// NewRegistry creates an empty destination registry.
func NewRegistry() *Registry {
	return &Registry{
		Destinations: make(map[string]Destination),
		Groups:       make(map[string][]string),
	}
}

// Load reads and validates a destination configuration file.
// A missing file is allowed for backward compatibility.
func Load(path string) (*Registry, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewRegistry(), nil
	}

	if err != nil {
		return nil, fmt.Errorf("failed to open destination configuration")
	}
	defer file.Close()

	registry := NewRegistry()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(registry); err != nil {
		return nil, fmt.Errorf("invalid destination configuration JSON")
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("unexpected data after destination configuration")
	}

	if err := registry.Validate(); err != nil {
		return nil, err
	}

	return registry, nil
}

// BuiltinPlatforms returns the default messaging platforms.
func BuiltinPlatforms() []string {
	return []string{"telegram", "discord", "slack"}
}

// IsBuiltinPlatform checks whether a name is a default platform.
func IsBuiltinPlatform(name string) bool {
	switch name {
	case "telegram", "discord", "slack":
		return true
	default:
		return false
	}
}

// isReservedName checks whether a name is reserved by the CLI.
func isReservedName(name string) bool {
	return name == "all" || IsBuiltinPlatform(name)
}

// Validate checks destination and group definitions.
func (r *Registry) Validate() error {
	for _, name := range r.DestinationNames() {
		item := r.Destinations[name]

		if !validName.MatchString(name) || isReservedName(name) {
			return fmt.Errorf("invalid or reserved destination name %q", name)
		}

		if _, exists := r.Groups[name]; exists {
			return fmt.Errorf("duplicate target name %q", name)
		}

		if err := item.validate(); err != nil {
			return fmt.Errorf("destination %q: %w", name, err)
		}
	}

	for _, name := range r.GroupNames() {
		members := r.Groups[name]

		if !validName.MatchString(name) || isReservedName(name) {
			return fmt.Errorf("invalid or reserved group name %q", name)
		}

		if len(members) == 0 {
			return fmt.Errorf("group %q cannot be empty", name)
		}

		if _, err := r.Resolve(name); err != nil {
			return fmt.Errorf("group %q: %w", name, err)
		}
	}

	return nil
}

// validate checks platform-specific destination settings.
func (d Destination) validate() error {
	switch d.Platform {
	case "telegram":
		if !validEnvName.MatchString(d.TokenEnv) {
			return fmt.Errorf("invalid or missing token_env")
		}

		if !validEnvName.MatchString(d.ChatIDEnv) {
			return fmt.Errorf("invalid or missing chat_id_env")
		}

		if d.WebhookEnv != "" {
			return fmt.Errorf("webhook_env is not supported for Telegram")
		}

	case "discord", "slack":
		if !validEnvName.MatchString(d.WebhookEnv) {
			return fmt.Errorf("invalid or missing webhook_env")
		}

		if d.TokenEnv != "" || d.ChatIDEnv != "" {
			return fmt.Errorf("unexpected Telegram configuration fields")
		}

	default:
		return fmt.Errorf("unsupported messaging platform")
	}

	return nil
}

// DestinationNames returns destination names in alphabetical order.
func (r *Registry) DestinationNames() []string {
	names := make([]string, 0, len(r.Destinations))

	for name := range r.Destinations {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// GroupNames returns group names in alphabetical order.
func (r *Registry) GroupNames() []string {
	names := make([]string, 0, len(r.Groups))

	for name := range r.Groups {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// readCredential reads a required configuration value.
func readCredential(
	platform string,
	name string,
	lookup func(string) string,
) (string, error) {
	value := strings.TrimSpace(lookup(name))

	if value == "" {
		return "", messenger.NewDeliveryError(
			platform,
			messenger.ErrorConfiguration,
			0,
			fmt.Sprintf("configuration value %s is not configured", name),
		)
	}

	return value, nil
}

// NewClient creates a messenger client for a named destination.
func (d Destination) NewClient(
	lookup func(string) string,
) (messenger.Messenger, error) {
	if err := d.validate(); err != nil {
		return nil, messenger.NewDeliveryError(
			d.Platform,
			messenger.ErrorConfiguration,
			0,
			err.Error(),
		)
	}

	if lookup == nil {
		return nil, messenger.NewDeliveryError(
			d.Platform,
			messenger.ErrorConfiguration,
			0,
			"credential lookup is not configured",
		)
	}

	switch d.Platform {
	case "telegram":
		token, err := readCredential(
			d.Platform,
			d.TokenEnv,
			lookup,
		)
		if err != nil {
			return nil, err
		}

		chatID, err := readCredential(
			d.Platform,
			d.ChatIDEnv,
			lookup,
		)
		if err != nil {
			return nil, err
		}

		client, err := messenger.NewTelegramClient(token, chatID)
		if err != nil {
			return nil, err
		}

		return client, nil

	case "discord":
		webhook, err := readCredential(
			d.Platform,
			d.WebhookEnv,
			lookup,
		)
		if err != nil {
			return nil, err
		}

		client, err := messenger.NewDiscordClient(webhook)
		if err != nil {
			return nil, err
		}

		return client, nil

	case "slack":
		webhook, err := readCredential(
			d.Platform,
			d.WebhookEnv,
			lookup,
		)
		if err != nil {
			return nil, err
		}

		client, err := messenger.NewSlackClient(webhook)
		if err != nil {
			return nil, err
		}

		return client, nil

	default:
		return nil, messenger.NewDeliveryError(
			d.Platform,
			messenger.ErrorConfiguration,
			0,
			"unsupported messaging platform",
		)
	}
}
