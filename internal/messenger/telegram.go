package messenger

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"messengerhub/internal/formatter"
)

// TelegramClient handles communication with the Telegram Bot API.
type TelegramClient struct {
	token      string
	chatID     string
	httpClient *http.Client
}

// telegramRequest represents a Telegram sendMessage payload.
type telegramRequest struct {
	ChatID    string `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
}

// telegramResponseParameters contains additional API error information.
type telegramResponseParameters struct {
	RetryAfter int64 `json:"retry_after"`
}

// telegramResponse represents a Telegram Bot API response.
type telegramResponse struct {
	OK         bool                       `json:"ok"`
	ErrorCode  int                        `json:"error_code"`
	Parameters telegramResponseParameters `json:"parameters"`
}

// NewTelegramClient creates a Telegram client.
func NewTelegramClient(token, chatID string) (*TelegramClient, error) {
	token = strings.TrimSpace(token)
	chatID = strings.TrimSpace(chatID)

	if token == "" {
		return nil, NewDeliveryError(
			"telegram",
			ErrorConfiguration,
			0,
			"Telegram bot token is not configured",
		)
	}

	if chatID == "" {
		return nil, NewDeliveryError(
			"telegram",
			ErrorConfiguration,
			0,
			"Telegram chat ID is not configured",
		)
	}

	return &TelegramClient{
		token:      token,
		chatID:     chatID,
		httpClient: newHTTPClient(),
	}, nil
}

// Send sends a plain text message to the configured Telegram chat.
func (t *TelegramClient) Send(message string) error {
	return t.SendFormatted(message, formatter.Plain)
}

// SendFormatted sends a message using the selected formatting mode.
func (t *TelegramClient) SendFormatted(
	message string,
	format formatter.Format,
) error {
	const platform = "telegram"

	if strings.TrimSpace(message) == "" {
		return NewDeliveryError(
			platform,
			ErrorValidation,
			0,
			"message cannot be empty",
		)
	}

	formatted, err := formatter.FormatMessage(
		platform,
		message,
		format,
	)
	if err != nil {
		return NewDeliveryError(
			platform,
			ErrorValidation,
			0,
			"invalid message format",
		)
	}

	endpoint := fmt.Sprintf(
		"https://api.telegram.org/bot%s/sendMessage",
		t.token,
	)

	payload := telegramRequest{
		ChatID:    t.chatID,
		Text:      formatted.Text,
		ParseMode: formatted.ParseMode,
	}

	statusCode, headers, body, err := postJSON(
		platform,
		t.httpClient,
		endpoint,
		payload,
	)
	if err != nil {
		return err
	}

	var result telegramResponse
	decodeErr := json.Unmarshal(body, &result)

	if statusCode != http.StatusOK {
		deliveryError := newHTTPError(
			platform,
			statusCode,
			headers,
		)

		if decodeErr == nil &&
			deliveryError.Kind == ErrorRateLimit &&
			result.Parameters.RetryAfter > 0 &&
			result.Parameters.RetryAfter <= 9223372036 {
			deliveryError.RetryAfter =
				time.Duration(result.Parameters.RetryAfter) * time.Second
		}

		return deliveryError
	}

	if decodeErr != nil {
		return NewDeliveryError(
			platform,
			ErrorInvalidResponse,
			statusCode,
			"invalid Telegram API response",
		)
	}

	if !result.OK {
		kind := classifyHTTPStatus(result.ErrorCode)

		deliveryError := NewDeliveryError(
			platform,
			kind,
			statusCode,
			httpErrorMessage(kind),
		)

		if kind == ErrorRateLimit &&
			result.Parameters.RetryAfter > 0 &&
			result.Parameters.RetryAfter <= 9223372036 {
			deliveryError.RetryAfter =
				time.Duration(result.Parameters.RetryAfter) * time.Second
		}

		return deliveryError
	}

	return nil
}
