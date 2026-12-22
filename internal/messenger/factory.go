package messenger

import (
	"fmt"
	"strings"

	"messengerhub/internal/config"
)

// NewClient creates a messenger client for the specified platform.
func NewClient(platform string, cfg config.Config) (Messenger, error) {
	platform = strings.ToLower(strings.TrimSpace(platform))

	if err := cfg.Validate(platform); err != nil {
		return nil, err
	}

	switch platform {
	case "telegram":
		client, err := NewTelegramClient(
			cfg.Telegram.BotToken,
			cfg.Telegram.ChatID,
		)
		if err != nil {
			return nil, err
		}

		return client, nil

	case "discord":
		client, err := NewDiscordClient(
			cfg.Discord.WebhookURL,
		)
		if err != nil {
			return nil, err
		}

		return client, nil

	case "slack":
		client, err := NewSlackClient(
			cfg.Slack.WebhookURL,
		)
		if err != nil {
			return nil, err
		}

		return client, nil

	default:
		return nil, fmt.Errorf("unsupported platform %q", platform)
	}
}
