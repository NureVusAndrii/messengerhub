package config

import (
	"fmt"
	"os"
	"strings"
)

// TelegramConfig contains Telegram-specific settings.
type TelegramConfig struct {
	BotToken string
	ChatID   string
}

// DiscordConfig contains Discord-specific settings.
type DiscordConfig struct {
	WebhookURL string
}

// SlackConfig contains Slack-specific settings.
type SlackConfig struct {
	WebhookURL string
}

// Config contains all application configuration settings.
type Config struct {
	Telegram TelegramConfig
	Discord  DiscordConfig
	Slack    SlackConfig

	values map[string]string
}

// Load reads configuration from a local file and environment variables.
func Load(path string) (Config, error) {
	values, err := loadEnvFile(path)
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		values: values,
	}

	cfg.Telegram = TelegramConfig{
		BotToken: cfg.Value("TELEGRAM_BOT_TOKEN"),
		ChatID:   cfg.Value("TELEGRAM_CHAT_ID"),
	}

	cfg.Discord = DiscordConfig{
		WebhookURL: cfg.Value("DISCORD_WEBHOOK_URL"),
	}

	cfg.Slack = SlackConfig{
		WebhookURL: cfg.Value("SLACK_WEBHOOK_URL"),
	}

	return cfg, nil
}

// Value returns a configuration value by its key.
// Environment variables take precedence over file-based values.
func (c Config) Value(key string) string {
	return getValue(c.values, key)
}

// getValue returns an environment variable or a file-based value.
func getValue(values map[string]string, key string) string {
	if value, exists := os.LookupEnv(key); exists {
		return strings.TrimSpace(value)
	}

	return strings.TrimSpace(values[key])
}

// Validate checks the required settings for the selected platform.
func (c Config) Validate(platform string) error {
	platform = strings.ToLower(strings.TrimSpace(platform))

	var missing []string

	switch platform {
	case "telegram":
		if c.Telegram.BotToken == "" {
			missing = append(missing, "TELEGRAM_BOT_TOKEN")
		}

		if c.Telegram.ChatID == "" {
			missing = append(missing, "TELEGRAM_CHAT_ID")
		}

	case "discord":
		if c.Discord.WebhookURL == "" {
			missing = append(missing, "DISCORD_WEBHOOK_URL")
		}

	case "slack":
		if c.Slack.WebhookURL == "" {
			missing = append(missing, "SLACK_WEBHOOK_URL")
		}

	default:
		return fmt.Errorf("unsupported platform %q", platform)
	}

	if len(missing) > 0 {
		return fmt.Errorf(
			"missing configuration for %s: %s",
			platform,
			strings.Join(missing, ", "),
		)
	}

	return nil
}
