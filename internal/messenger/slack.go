package messenger

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SlackClient handles communication with Slack incoming webhooks.
type SlackClient struct {
	webhookURL string
	httpClient *http.Client
}

// slackRequest represents the webhook request payload.
type slackRequest struct {
	Text      string `json:"text"`
	Mrkdwn    bool   `json:"mrkdwn"`
	LinkNames bool   `json:"link_names"`
}

// NewSlackClient creates a Slack client with the given webhook URL.
func NewSlackClient(webhookURL string) (*SlackClient, error) {
	webhookURL = strings.TrimSpace(webhookURL)

	if webhookURL == "" {
		return nil, fmt.Errorf("Slack webhook URL is not configured")
	}

	parsedURL, err := url.Parse(webhookURL)
	if err != nil {
		return nil, fmt.Errorf("invalid Slack webhook URL")
	}

	if parsedURL.Scheme != "https" ||
		!strings.EqualFold(parsedURL.Host, "hooks.slack.com") ||
		parsedURL.User != nil ||
		!strings.HasPrefix(parsedURL.Path, "/services/") ||
		parsedURL.RawQuery != "" ||
		parsedURL.Fragment != "" {
		return nil, fmt.Errorf("invalid Slack webhook URL")
	}

	pathParts := strings.Split(
		strings.TrimPrefix(parsedURL.Path, "/services/"),
		"/",
	)

	if len(pathParts) != 3 ||
		pathParts[0] == "" ||
		pathParts[1] == "" ||
		pathParts[2] == "" {
		return nil, fmt.Errorf("invalid Slack webhook URL")
	}

	return &SlackClient{
		webhookURL: parsedURL.String(),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Send sends a text message to the configured Slack channel.
func (s *SlackClient) Send(message string) error {
	if strings.TrimSpace(message) == "" {
		return fmt.Errorf("message cannot be empty")
	}

	payload := slackRequest{
		Text:      message,
		Mrkdwn:    false,
		LinkNames: false,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to encode Slack request: %w", err)
	}

	request, err := http.NewRequest(
		http.MethodPost,
		s.webhookURL,
		bytes.NewReader(body),
	)
	if err != nil {
		return fmt.Errorf("failed to create Slack request")
	}

	request.Header.Set("Content-Type", "application/json")

	response, err := s.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("Slack request failed: network error or timeout")
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(
		io.LimitReader(response.Body, 4096),
	)
	if err != nil {
		return fmt.Errorf(
			"failed to read Slack response (HTTP %d)",
			response.StatusCode,
		)
	}

	result := strings.TrimSpace(string(responseBody))

	if response.StatusCode == http.StatusOK && result == "ok" {
		return nil
	}

	return fmt.Errorf(
		"Slack API error (HTTP %d): %s",
		response.StatusCode,
		slackErrorDescription(result),
	)
}

// slackErrorDescription converts known Slack errors into safe descriptions.
func slackErrorDescription(code string) string {
	switch code {
	case "invalid_payload":
		return "invalid request payload"
	case "invalid_token":
		return "invalid webhook token"
	case "no_service":
		return "webhook does not exist or has been disabled"
	case "no_active_hooks":
		return "webhook is inactive"
	case "channel_not_found":
		return "destination channel not found"
	case "channel_is_archived":
		return "destination channel is archived"
	case "action_prohibited":
		return "action prohibited by workspace policy"
	case "posting_to_general_channel_denied":
		return "posting to the general channel is not permitted"
	case "rollup_error":
		return "internal Slack server error"
	case "no_text":
		return "message text is required"
	default:
		return "unexpected API response"
	}
}
