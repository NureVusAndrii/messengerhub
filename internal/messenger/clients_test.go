package messenger

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"messengerhub/internal/formatter"
)

// releaseRoundTripper intercepts requests without opening network connections.
type releaseRoundTripper func(*http.Request) (*http.Response, error)

func (f releaseRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func releaseHTTPResponse(status int, body string, headers http.Header) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     headers,
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

// releaseTestClient constructs a real platform client with a fake HTTP transport.
type releaseTestMessenger interface {
	Send(string) error
	SendFormatted(string, formatter.Format) error
}

func releaseTestClient(t *testing.T, platform string, transport releaseRoundTripper) releaseTestMessenger {
	t.Helper()

	httpClient := newHTTPClient()
	httpClient.Transport = transport

	switch platform {
	case "telegram":
		client, err := NewTelegramClient("12345:test_token", "42")
		if err != nil {
			t.Fatal(err)
		}
		client.httpClient = httpClient
		return client
	case "discord":
		client, err := NewDiscordClient("https://discord.com/api/webhooks/12345/test_token")
		if err != nil {
			t.Fatal(err)
		}
		client.httpClient = httpClient
		return client
	case "slack":
		client, err := NewSlackClient("https://hooks.slack.com/services/T123/B123/test_token")
		if err != nil {
			t.Fatal(err)
		}
		client.httpClient = httpClient
		return client
	default:
		t.Fatalf("unexpected platform: %s", platform)
		return nil
	}
}

func TestClientRequestPayloads(t *testing.T) {
	tests := []struct {
		name     string
		platform string
		format   formatter.Format
		wantText string
		response string
	}{
		{"Telegram plain", "telegram", formatter.Plain, "**Build**", `{"ok":true}`},
		{"Telegram Markdown", "telegram", formatter.Markdown, "<b>Build</b>", `{"ok":true}`},
		{"Discord plain", "discord", formatter.Plain, "**Build**", `{"id":"123"}`},
		{"Discord Markdown", "discord", formatter.Markdown, "**Build**", `{"id":"123"}`},
		{"Slack plain", "slack", formatter.Plain, "**Build**", "ok"},
		{"Slack Markdown", "slack", formatter.Markdown, "*Build*", "ok"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requestCount := 0
			client := releaseTestClient(t, tt.platform, func(req *http.Request) (*http.Response, error) {
				requestCount++
				if req.Method != http.MethodPost {
					t.Errorf("method = %s, want POST", req.Method)
				}
				if req.Header.Get("Content-Type") != "application/json" {
					t.Error("expected JSON request content type")
				}
				defer req.Body.Close()

				var payload map[string]any
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}

				switch tt.platform {
				case "telegram":
					if req.URL.Host != "api.telegram.org" || req.URL.Path != "/bot12345:test_token/sendMessage" {
						t.Error("unexpected Telegram endpoint")
					}
					if payload["chat_id"] != "42" || payload["text"] != tt.wantText {
						t.Errorf("unexpected Telegram payload: %v", payload)
					}
					mode, exists := payload["parse_mode"]
					if tt.format == formatter.Markdown {
						if mode != "HTML" {
							t.Errorf("parse_mode = %v, want HTML", mode)
						}
					} else if exists {
						t.Error("plain Telegram messages must omit parse_mode")
					}
				case "discord":
					if req.URL.Host != "discord.com" || req.URL.Query().Get("wait") != "true" {
						t.Error("unexpected Discord endpoint or wait option")
					}
					if payload["content"] != tt.wantText {
						t.Errorf("unexpected Discord content: %v", payload["content"])
					}
					mentions, ok := payload["allowed_mentions"].(map[string]any)
					if !ok {
						t.Fatal("allowed_mentions is missing")
					}
					parse, ok := mentions["parse"].([]any)
					if !ok || len(parse) != 0 {
						t.Error("automatic Discord mentions must be disabled")
					}
				case "slack":
					if req.URL.Host != "hooks.slack.com" {
						t.Error("unexpected Slack endpoint")
					}
					if payload["text"] != tt.wantText ||
						payload["mrkdwn"] != (tt.format == formatter.Markdown) ||
						payload["link_names"] != false {
						t.Errorf("unexpected Slack payload: %v", payload)
					}
				}

				return releaseHTTPResponse(http.StatusOK, tt.response, nil), nil
			})

			var err error
			if tt.format == formatter.Plain {
				err = client.Send("**Build**")
			} else {
				err = client.SendFormatted("**Build**", tt.format)
			}
			if err != nil {
				t.Fatal(err)
			}
			if requestCount != 1 {
				t.Errorf("got %d requests, want 1", requestCount)
			}
		})
	}
}

func TestClientAPIErrorResponses(t *testing.T) {
	tests := []struct {
		name      string
		platform  string
		status    int
		body      string
		retry     string
		wantKind  ErrorKind
		wantRetry time.Duration
	}{
		{"Telegram unauthorized", "telegram", 401, `{"ok":false,"error_code":401}`, "", ErrorAuthentication, 0},
		{"Telegram rate limit", "telegram", 429, `{"ok":false,"error_code":429,"parameters":{"retry_after":5}}`, "", ErrorRateLimit, 5 * time.Second},
		{"Telegram invalid JSON", "telegram", 200, "not json", "", ErrorInvalidResponse, 0},
		{"Discord missing webhook", "discord", 404, `{"message":"Unknown Webhook"}`, "", ErrorNotFound, 0},
		{"Discord fractional rate limit", "discord", 429, `{"retry_after":2.5}`, "", ErrorRateLimit, 2500 * time.Millisecond},
		{"Discord missing confirmation", "discord", 204, "", "", ErrorInvalidResponse, 0},
		{"Discord missing ID", "discord", 200, `{}`, "", ErrorInvalidResponse, 0},
		{"Slack archived channel", "slack", 410, "channel_is_archived", "", ErrorNotFound, 0},
		{"Slack invalid token", "slack", 400, "invalid_token", "", ErrorAuthentication, 0},
		{"Slack rate limit", "slack", 429, "rate_limited", "3", ErrorRateLimit, 3 * time.Second},
		{"Slack unexpected response", "slack", 200, "not ok", "", ErrorInvalidResponse, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := releaseTestClient(t, tt.platform, func(req *http.Request) (*http.Response, error) {
				req.Body.Close()
				headers := make(http.Header)
				if tt.retry != "" {
					headers.Set("Retry-After", tt.retry)
				}
				return releaseHTTPResponse(tt.status, tt.body, headers), nil
			})

			err := client.Send("Test message")
			var deliveryErr *DeliveryError
			if !errors.As(err, &deliveryErr) || deliveryErr == nil {
				t.Fatalf("expected a DeliveryError, got %v", err)
			}
			if deliveryErr.Platform != tt.platform ||
				deliveryErr.Kind != tt.wantKind ||
				deliveryErr.StatusCode != tt.status ||
				deliveryErr.RetryAfter != tt.wantRetry {
				t.Errorf("unexpected delivery error: %+v", deliveryErr)
			}
		})
	}
}

type releaseTimeoutError struct{}

func (releaseTimeoutError) Error() string   { return "private diagnostic: test_token" }
func (releaseTimeoutError) Timeout() bool   { return true }
func (releaseTimeoutError) Temporary() bool { return true }

func TestClientTransportErrorsHideCredentials(t *testing.T) {
	for _, platform := range []string{"telegram", "discord", "slack"} {
		for _, timeout := range []bool{false, true} {
			name := platform + "/network"
			if timeout {
				name = platform + "/timeout"
			}

			t.Run(name, func(t *testing.T) {
				client := releaseTestClient(t, platform, func(req *http.Request) (*http.Response, error) {
					req.Body.Close()
					if timeout {
						return nil, releaseTimeoutError{}
					}
					return nil, errors.New("private diagnostic: " + req.URL.String())
				})

				err := client.Send("Test")
				var deliveryErr *DeliveryError
				if !errors.As(err, &deliveryErr) || deliveryErr == nil {
					t.Fatalf("expected a DeliveryError, got %v", err)
				}

				wantKind := ErrorNetwork
				if timeout {
					wantKind = ErrorTimeout
				}
				if deliveryErr.Kind != wantKind {
					t.Errorf("kind = %s, want %s", deliveryErr.Kind, wantKind)
				}
				if strings.Contains(err.Error(), "test_token") ||
					strings.Contains(err.Error(), "private diagnostic") {
					t.Error("transport error exposed private diagnostics")
				}
			})
		}
	}
}

func TestClientInvalidMessageDoesNotSend(t *testing.T) {
	for _, platform := range []string{"telegram", "discord", "slack"} {
		t.Run(platform, func(t *testing.T) {
			client := releaseTestClient(t, platform, func(*http.Request) (*http.Response, error) {
				t.Fatal("invalid message must not trigger an HTTP request")
				return nil, errors.New("unexpected request")
			})

			for _, message := range []string{"", "  \n\t"} {
				err := client.Send(message)
				var deliveryErr *DeliveryError
				if !errors.As(err, &deliveryErr) || deliveryErr == nil || deliveryErr.Kind != ErrorValidation {
					t.Errorf("expected a validation error, got %v", err)
				}
			}

			err := client.SendFormatted("Test", formatter.Format("unknown"))
			var deliveryErr *DeliveryError
			if !errors.As(err, &deliveryErr) || deliveryErr == nil || deliveryErr.Kind != ErrorValidation {
				t.Errorf("expected a format validation error, got %v", err)
			}
		})
	}
}
