package destination

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// newTestRegistry creates a registry for resolver tests.
func newTestRegistry() *Registry {
	return &Registry{
		Destinations: map[string]Destination{
			"telegram-dev": {
				Platform:  "telegram",
				TokenEnv:  "TELEGRAM_BOT_TOKEN",
				ChatIDEnv: "TELEGRAM_DEV_CHAT_ID",
			},
			"telegram-alerts": {
				Platform:  "telegram",
				TokenEnv:  "TELEGRAM_BOT_TOKEN",
				ChatIDEnv: "TELEGRAM_ALERTS_CHAT_ID",
			},
			"discord-dev": {
				Platform:   "discord",
				WebhookEnv: "DISCORD_DEV_WEBHOOK_URL",
			},
		},
		Groups: map[string][]string{
			"developers": {
				"telegram-dev",
				"discord-dev",
			},
			"alerts": {
				"telegram-alerts",
			},
			"team": {
				"developers",
				"alerts",
			},
		},
	}
}

// targetNames extracts target names from resolved destinations.
func targetNames(targets []Target) []string {
	names := make([]string, 0, len(targets))

	for _, target := range targets {
		names = append(names, target.Name)
	}

	return names
}

func TestResolve(t *testing.T) {
	registry := newTestRegistry()

	tests := []struct {
		name       string
		expression string
		want       []string
	}{
		{
			name:       "builtin platform",
			expression: "telegram",
			want:       []string{"telegram"},
		},
		{
			name:       "named destination",
			expression: "telegram-dev",
			want:       []string{"telegram-dev"},
		},
		{
			name:       "destination group",
			expression: "developers",
			want:       []string{"telegram-dev", "discord-dev"},
		},
		{
			name:       "nested groups",
			expression: "team",
			want: []string{
				"telegram-dev",
				"discord-dev",
				"telegram-alerts",
			},
		},
		{
			name:       "duplicate destinations",
			expression: "developers,team,telegram-dev",
			want: []string{
				"telegram-dev",
				"discord-dev",
				"telegram-alerts",
			},
		},
		{
			name:       "all builtin platforms",
			expression: "all",
			want:       []string{"telegram", "discord", "slack"},
		},
		{
			name:       "case and whitespace normalization",
			expression: " Telegram-Dev , DISCORD ",
			want:       []string{"telegram-dev", "discord"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			targets, err := registry.Resolve(tt.expression)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			got := targetNames(targets)

			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResolveInvalidTargets(t *testing.T) {
	registry := newTestRegistry()

	expressions := []string{
		"",
		"   ",
		"unknown",
		"telegram,unknown",
		"telegram,,discord",
		"telegram,",
	}

	for _, expression := range expressions {
		t.Run(expression, func(t *testing.T) {
			if _, err := registry.Resolve(expression); err == nil {
				t.Error("expected a resolution error")
			}
		})
	}
}

func TestResolveCircularGroups(t *testing.T) {
	registry := NewRegistry()

	registry.Groups["group-a"] = []string{"group-b"}
	registry.Groups["group-b"] = []string{"group-a"}

	_, err := registry.Resolve("group-a")

	if err == nil {
		t.Fatal("expected a circular reference error")
	}

	if !strings.Contains(err.Error(), "circular") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResolveSelfReferencingGroup(t *testing.T) {
	registry := NewRegistry()

	registry.Groups["loop"] = []string{"loop"}

	if _, err := registry.Resolve("loop"); err == nil {
		t.Fatal("expected a circular reference error")
	}
}

func TestValidateRegistry(t *testing.T) {
	registry := newTestRegistry()

	if err := registry.Validate(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
}

func TestValidateReservedName(t *testing.T) {
	registry := newTestRegistry()

	registry.Destinations["telegram"] = Destination{
		Platform:  "telegram",
		TokenEnv:  "TELEGRAM_BOT_TOKEN",
		ChatIDEnv: "TELEGRAM_CHAT_ID",
	}

	if err := registry.Validate(); err == nil {
		t.Fatal("expected a reserved name error")
	}
}

func TestValidateUnknownGroupMember(t *testing.T) {
	registry := newTestRegistry()

	registry.Groups["invalid-group"] = []string{"unknown"}

	if err := registry.Validate(); err == nil {
		t.Fatal("expected an unknown target error")
	}
}

func TestValidateMissingCredentialsReference(t *testing.T) {
	registry := NewRegistry()

	registry.Destinations["discord-dev"] = Destination{
		Platform: "discord",
	}

	if err := registry.Validate(); err == nil {
		t.Fatal("expected a missing webhook_env error")
	}
}

func TestLoadMissingConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")

	registry, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(registry.Destinations) != 0 || len(registry.Groups) != 0 {
		t.Error("expected an empty registry")
	}
}

func TestLoadValidConfiguration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "targets.json")

	content := `{
		"destinations": {
			"discord-dev": {
				"platform": "discord",
				"webhook_env": "DISCORD_DEV_WEBHOOK_URL"
			}
		},
		"groups": {
			"developers": ["discord-dev"]
		}
	}`

	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	registry, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	targets, err := registry.Resolve("developers")
	if err != nil {
		t.Fatal(err)
	}

	if len(targets) != 1 || targets[0].Name != "discord-dev" {
		t.Errorf("unexpected resolved targets: %v", targets)
	}
}

func TestLoadInvalidConfiguration(t *testing.T) {
	tests := []string{
		`{invalid json}`,
		`{"unknown_field": true}`,
		`{"destinations": {}, "groups": {}} {}`,
	}

	for _, content := range tests {
		t.Run(content, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "targets.json")

			if err := os.WriteFile(
				path,
				[]byte(content),
				0600,
			); err != nil {
				t.Fatal(err)
			}

			if _, err := Load(path); err == nil {
				t.Error("expected a configuration error")
			}
		})
	}
}

func TestNewClientMissingCredential(t *testing.T) {
	item := Destination{
		Platform:   "discord",
		WebhookEnv: "TEST_DISCORD_WEBHOOK_URL",
	}

	lookup := func(key string) string {
		return ""
	}

	client, err := item.NewClient(lookup)

	if err == nil {
		t.Fatal("expected a configuration error")
	}

	if client != nil {
		t.Error("expected a nil client")
	}
}
