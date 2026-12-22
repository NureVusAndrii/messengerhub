package messenger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DiscordClient handles communication with Discord webhooks.
type DiscordClient struct {
	webhookURL string
	httpClient *http.Client
}

// discordRequest represents the webhook request payload.
type discordRequest struct {
	Content         string                 `json:"content"`
	AllowedMentions discordAllowedMentions `json:"allowed_mentions"`
}

// discordAllowedMentions controls automatic mentions.
type discordAllowedMentions struct {
	Parse []string `json:"parse"`
}

// discordResponse represents a Discord API error response.
type discordResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// NewDiscordClient creates a Discord client with the given webhook URL.
func NewDiscordClient(webhookURL string) (*DiscordClient, error) {
	webhookURL = strings.TrimSpace(webhookURL)

	if webhookURL == "" {
		return nil, fmt.Errorf("Discord webhook URL is not configured")
	}

	parsedURL, err := url.Parse(webhookURL)
	if err != nil {
		return nil, fmt.Errorf("invalid Discord webhook URL")
	}

	if parsedURL.Scheme != "https" ||
		!strings.EqualFold(parsedURL.Host, "discord.com") ||
		parsedURL.User != nil ||
		!strings.HasPrefix(parsedURL.Path, "/api/webhooks/") {
		return nil, fmt.Errorf("invalid Discord webhook URL")
	}

	pathParts := strings.Split(
		strings.TrimPrefix(parsedURL.Path, "/api/webhooks/"),
		"/",
	)

	if len(pathParts) != 2 ||
		pathParts[0] == "" ||
		pathParts[1] == "" {
		return nil, fmt.Errorf("invalid Discord webhook URL")
	}

	query := parsedURL.Query()
	query.Set("wait", "true")
	parsedURL.RawQuery = query.Encode()

	return &DiscordClient{
		webhookURL: parsedURL.String(),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Send sends a text message to the configured Discord channel.
func (d *DiscordClient) Send(message string) error {
	if strings.TrimSpace(message) == "" {
		return fmt.Errorf("message cannot be empty")
	}

	payload := discordRequest{
		Content: message,
		AllowedMentions: discordAllowedMentions{
			Parse: []string{},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to encode Discord request: %w", err)
	}

	request, err := http.NewRequest(
		http.MethodPost,
		d.webhookURL,
		bytes.NewReader(body),
	)
	if err != nil {
		return fmt.Errorf("failed to create Discord request")
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := d.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("Discord request failed: network error or timeout")
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusOK ||
		response.StatusCode == http.StatusNoContent {
		return nil
	}

	var result discordResponse

	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return fmt.Errorf(
			"Discord API error (HTTP %d)",
			response.StatusCode,
		)
	}

	return fmt.Errorf(
		"Discord API error (HTTP %d, API code %d)",
		response.StatusCode,
		result.Code,
	)
}
