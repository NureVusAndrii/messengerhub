package messenger

// Messenger defines a common interface for messaging platforms.
type Messenger interface {
	Send(message string) error
}

// Compile-time interface implementation checks.
var (
	_ Messenger = (*TelegramClient)(nil)
	_ Messenger = (*DiscordClient)(nil)
	_ Messenger = (*SlackClient)(nil)
)
