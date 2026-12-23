package messenger

import (
	"net/http"
	"net/url"
	"strings"

	"messengerhub/internal/formatter"
)

// SlackClient handles communication with Slack incoming webhooks.
type SlackClient struct {
	webhookURL string
	httpClient *http.Client
}

// slackRequest represents a Slack webhook payload.
type slackRequest struct {
	Text      string `json:"text"`
	Mrkdwn    bool   `json:"mrkdwn"`
	LinkNames bool   `json:"link_names"`
}

// NewSlackClient creates a Slack webhook client.
func NewSlackClient(webhookURL string) (*SlackClient, error) {
	const platform = "slack"

	webhookURL = strings.TrimSpace(webhookURL)

	if webhookURL == "" {
		return nil, NewDeliveryError(
			platform,
			ErrorConfiguration,
			0,
			"Slack webhook URL is not configured",
		)
	}

	parsedURL, err := url.Parse(webhookURL)
	if err != nil {
		return nil, NewDeliveryError(
			platform,
			ErrorConfiguration,
			0,
			"invalid Slack webhook URL",
		)
	}

	if parsedURL.Scheme != "https" ||
		!strings.EqualFold(parsedURL.Host, "hooks.slack.com") ||
		parsedURL.User != nil ||
		!strings.HasPrefix(parsedURL.Path, "/services/") ||
		parsedURL.RawQuery != "" ||
		parsedURL.Fragment != "" {
		return nil, NewDeliveryError(
			platform,
			ErrorConfiguration,
			0,
			"invalid Slack webhook URL",
		)
	}

	pathParts := strings.Split(
		strings.TrimPrefix(parsedURL.Path, "/services/"),
		"/",
	)

	if len(pathParts) != 3 ||
		pathParts[0] == "" ||
		pathParts[1] == "" ||
		pathParts[2] == "" {
		return nil, NewDeliveryError(
			platform,
			ErrorConfiguration,
			0,
			"invalid Slack webhook URL",
		)
	}

	return &SlackClient{
		webhookURL: parsedURL.String(),
		httpClient: newHTTPClient(),
	}, nil
}

// Send sends a plain text message to the configured Slack channel.
func (s *SlackClient) Send(message string) error {
	return s.SendFormatted(message, formatter.Plain)
}

// SendFormatted sends a message using the selected formatting mode.
func (s *SlackClient) SendFormatted(
	message string,
	format formatter.Format,
) error {
	const platform = "slack"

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

	payload := slackRequest{
		Text:      formatted.Text,
		Mrkdwn:    formatted.Markdown,
		LinkNames: false,
	}

	statusCode, headers, body, err := postJSON(
		platform,
		s.httpClient,
		s.webhookURL,
		payload,
	)
	if err != nil {
		return err
	}

	result := strings.TrimSpace(string(body))

	if statusCode == http.StatusOK {
		if result == "ok" {
			return nil
		}

		return NewDeliveryError(
			platform,
			ErrorInvalidResponse,
			statusCode,
			"unexpected Slack API response",
		)
	}

	deliveryError := newHTTPError(
		platform,
		statusCode,
		headers,
	)

	if deliveryError.Kind == ErrorRateLimit {
		return deliveryError
	}

	switch result {
	case "invalid_payload", "no_text":
		deliveryError.Kind = ErrorValidation
		deliveryError.Message = "invalid request payload"

	case "invalid_token":
		deliveryError.Kind = ErrorAuthentication
		deliveryError.Message = "invalid webhook token"

	case "no_service", "no_active_hooks":
		deliveryError.Kind = ErrorNotFound
		deliveryError.Message = "webhook is unavailable"

	case "channel_not_found":
		deliveryError.Kind = ErrorNotFound
		deliveryError.Message = "destination channel not found"

	case "channel_is_archived":
		deliveryError.Kind = ErrorNotFound
		deliveryError.Message = "destination channel is archived"

	case "action_prohibited", "posting_to_general_channel_denied":
		deliveryError.Kind = ErrorPermission
		deliveryError.Message = "action prohibited by workspace policy"

	case "rollup_error":
		deliveryError.Kind = ErrorServer
		deliveryError.Message = "internal Slack server error"
	}

	return deliveryError
}
