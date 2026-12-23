package messenger

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"messengerhub/internal/formatter"
)

// DiscordClient handles communication with Discord incoming webhooks.
type DiscordClient struct {
	webhookURL string
	httpClient *http.Client
}

// discordAllowedMentions controls automatic message mentions.
type discordAllowedMentions struct {
	Parse []string `json:"parse"`
}

// discordRequest represents a Discord webhook payload.
type discordRequest struct {
	Content         string                 `json:"content"`
	AllowedMentions discordAllowedMentions `json:"allowed_mentions"`
}

// discordRateLimitResponse represents a Discord rate limit response.
type discordRateLimitResponse struct {
	RetryAfter float64 `json:"retry_after"`
}

// NewDiscordClient creates a Discord webhook client.
func NewDiscordClient(webhookURL string) (*DiscordClient, error) {
	const platform = "discord"

	webhookURL = strings.TrimSpace(webhookURL)

	if webhookURL == "" {
		return nil, NewDeliveryError(
			platform,
			ErrorConfiguration,
			0,
			"Discord webhook URL is not configured",
		)
	}

	parsedURL, err := url.Parse(webhookURL)
	if err != nil {
		return nil, NewDeliveryError(
			platform,
			ErrorConfiguration,
			0,
			"invalid Discord webhook URL",
		)
	}

	if parsedURL.Scheme != "https" ||
		!strings.EqualFold(parsedURL.Host, "discord.com") ||
		parsedURL.User != nil ||
		!strings.HasPrefix(parsedURL.Path, "/api/webhooks/") ||
		parsedURL.RawQuery != "" ||
		parsedURL.Fragment != "" {
		return nil, NewDeliveryError(
			platform,
			ErrorConfiguration,
			0,
			"invalid Discord webhook URL",
		)
	}

	pathParts := strings.Split(
		strings.TrimPrefix(parsedURL.Path, "/api/webhooks/"),
		"/",
	)

	if len(pathParts) != 2 ||
		pathParts[0] == "" ||
		pathParts[1] == "" {
		return nil, NewDeliveryError(
			platform,
			ErrorConfiguration,
			0,
			"invalid Discord webhook URL",
		)
	}

	query := parsedURL.Query()
	query.Set("wait", "true")
	parsedURL.RawQuery = query.Encode()

	return &DiscordClient{
		webhookURL: parsedURL.String(),
		httpClient: newHTTPClient(),
	}, nil
}

// Send sends a text message to the configured Discord channel.
func (d *DiscordClient) Send(message string) error {
	return d.SendFormatted(message, formatter.Plain)
}

// SendFormatted sends a message using the selected formatting mode.
func (d *DiscordClient) SendFormatted(
	message string,
	format formatter.Format,
) error {
	const platform = "discord"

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

	payload := discordRequest{
		Content: formatted.Text,
		AllowedMentions: discordAllowedMentions{
			Parse: []string{},
		},
	}

	statusCode, headers, body, err := postJSON(
		platform,
		d.httpClient,
		d.webhookURL,
		payload,
	)
	if err != nil {
		return err
	}

	if statusCode == http.StatusOK {
		var result struct {
			ID string `json:"id"`
		}

		if err := json.Unmarshal(body, &result); err != nil ||
			result.ID == "" {
			return NewDeliveryError(
				platform,
				ErrorInvalidResponse,
				statusCode,
				"invalid Discord API response",
			)
		}

		return nil
	}

	if statusCode == http.StatusNoContent {
		return NewDeliveryError(
			platform,
			ErrorInvalidResponse,
			statusCode,
			"Discord did not return a message confirmation",
		)
	}

	deliveryError := newHTTPError(
		platform,
		statusCode,
		headers,
	)

	if deliveryError.Kind == ErrorRateLimit {
		var result discordRateLimitResponse

		if err := json.Unmarshal(body, &result); err == nil &&
			result.RetryAfter > 0 &&
			result.RetryAfter <= 9223372036 {
			deliveryError.RetryAfter = time.Duration(
				result.RetryAfter * float64(time.Second),
			)
		}
	}

	return deliveryError
}
