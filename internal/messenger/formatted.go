package messenger

import "messengerhub/internal/formatter"

// FormattedMessenger supports platform-specific message formatting.
type FormattedMessenger interface {
	Messenger
	SendFormatted(message string, format formatter.Format) error
}

// formattedClient adapts a formatted messenger to the Messenger interface.
type formattedClient struct {
	client FormattedMessenger
	format formatter.Format
}

// Send sends a message using the configured formatting mode.
func (c *formattedClient) Send(message string) error {
	return c.client.SendFormatted(message, c.format)
}

// WithFormat wraps a messenger client with a formatting mode.
func WithFormat(
	client Messenger,
	format formatter.Format,
) (Messenger, error) {
	switch format {
	case formatter.Plain:
		return client, nil

	case formatter.Markdown:
		formatted, ok := client.(FormattedMessenger)

		if !ok {
			return nil, NewDeliveryError(
				"messenger",
				ErrorConfiguration,
				0,
				"client does not support message formatting",
			)
		}

		return &formattedClient{
			client: formatted,
			format: format,
		}, nil

	default:
		return nil, NewDeliveryError(
			"messenger",
			ErrorValidation,
			0,
			"unsupported message format",
		)
	}
}

// Compile-time interface checks.
var (
	_ FormattedMessenger = (*TelegramClient)(nil)
	_ FormattedMessenger = (*DiscordClient)(nil)
	_ FormattedMessenger = (*SlackClient)(nil)
	_ Messenger          = (*formattedClient)(nil)
)
