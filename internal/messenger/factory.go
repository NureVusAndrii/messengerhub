package messenger

import (
	"fmt"
	"os"
	"strings"
)

// NewClient creates a messenger client for the specified platform.
func NewClient(platform string) (Messenger, error) {
	platform = strings.ToLower(strings.TrimSpace(platform))

	switch platform {
	case "telegram":
		return NewTelegramClient(
			os.Getenv("TELEGRAM_BOT_TOKEN"),
			os.Getenv("TELEGRAM_CHAT_ID"),
		)

	case "discord":
		return NewDiscordClient(
			os.Getenv("DISCORD_WEBHOOK_URL"),
		)

	case "slack":
		return nil, fmt.Errorf("Slack integration is not implemented yet")

	default:
		return nil, fmt.Errorf("unsupported platform %q", platform)
	}
}
