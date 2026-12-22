package messenger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// TelegramClient handles communication with the Telegram Bot API.
type TelegramClient struct {
	token      string
	chatID     string
	httpClient *http.Client
}

// telegramRequest represents the sendMessage request payload.
type telegramRequest struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

// telegramResponse represents a Telegram Bot API response.
type telegramResponse struct {
	OK          bool   `json:"ok"`
	ErrorCode   int    `json:"error_code"`
	Description string `json:"description"`
}

// NewTelegramClient creates a Telegram client with the given credentials.
func NewTelegramClient(token, chatID string) (*TelegramClient, error) {
	token = strings.TrimSpace(token)
	chatID = strings.TrimSpace(chatID)

	if token == "" {
		return nil, fmt.Errorf("Telegram bot token is not configured")
	}

	if chatID == "" {
		return nil, fmt.Errorf("Telegram chat ID is not configured")
	}

	return &TelegramClient{
		token:  token,
		chatID: chatID,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Send sends a text message to the configured Telegram chat.
func (t *TelegramClient) Send(message string) error {
	if strings.TrimSpace(message) == "" {
		return fmt.Errorf("message cannot be empty")
	}

	endpoint := fmt.Sprintf(
		"https://api.telegram.org/bot%s/sendMessage",
		t.token,
	)

	payload := telegramRequest{
		ChatID: t.chatID,
		Text:   message,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to encode Telegram request: %w", err)
	}

	request, err := http.NewRequest(
		http.MethodPost,
		endpoint,
		bytes.NewReader(body),
	)
	if err != nil {
		return fmt.Errorf("failed to create Telegram request")
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := t.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("Telegram request failed: network error or timeout")
	}
	defer response.Body.Close()

	var result telegramResponse

	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return fmt.Errorf(
			"invalid Telegram response (HTTP %d)",
			response.StatusCode,
		)
	}

	if response.StatusCode != http.StatusOK || !result.OK {
		description := strings.ReplaceAll(
			result.Description,
			t.token,
			"[REDACTED]",
		)

		return fmt.Errorf(
			"Telegram API error (HTTP %d, API code %d): %s",
			response.StatusCode,
			result.ErrorCode,
			description,
		)
	}

	return nil
}
