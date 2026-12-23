package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"messengerhub/internal/database"
	"messengerhub/internal/formatter"
	"messengerhub/internal/messenger"
	"messengerhub/internal/notification"
)

func TestReleaseCLIArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{"help", nil, 0, "MessengerHub CLI"},
		{"version", []string{"--version"}, 0, "MessengerHub CLI v1.0.0"},
		{"send help", []string{"send", "--help"}, 0, "-level"},
		{"targets help", []string{"targets", "--help"}, 0, "targets"},
		{"history help", []string{"history", "--help"}, 0, "history"},
		{"unknown command", []string{"unknown"}, 2, "unknown command"},
		{"missing target", []string{"send", "--message", "Test"}, 2, "target is required"},
		{"empty message", []string{"send", "--to", "telegram", "--message", "  "}, 2, "message cannot be empty"},
		{"invalid format", []string{"send", "--to", "telegram", "--message", "Test", "--format", "html"}, 2, "format"},
		{"invalid level", []string{"send", "--to", "telegram", "--message", "Test", "--level", "critical"}, 2, "unsupported notification level"},
		{"unexpected argument", []string{"send", "--to", "telegram", "--message", "Test", "extra"}, 2, "unexpected positional arguments"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tt.args, &stdout, &stderr); code != tt.code {
				t.Fatalf("exit code = %d, want %d; output: %s%s", code, tt.code, stdout.String(), stderr.String())
			}
			if !strings.Contains(stdout.String()+stderr.String(), tt.want) {
				t.Errorf("output must contain %q; got %s%s", tt.want, stdout.String(), stderr.String())
			}
		})
	}
}

// releaseMockClient tracks the message and mode passed through the adapter.
type releaseMockClient struct {
	message string
	format  formatter.Format
	err     error
}

func (m *releaseMockClient) Send(message string) error {
	return m.SendFormatted(message, formatter.Plain)
}

func (m *releaseMockClient) SendFormatted(message string, format formatter.Format) error {
	m.message = message
	m.format = format
	return m.err
}

// releaseUseTempDirectory isolates relative data and configuration paths.
// Tests using this helper must not run in parallel.
func releaseUseTempDirectory(t *testing.T) {
	t.Helper()
	original, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	if err := os.Chdir(temp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(original); err != nil {
			t.Errorf("failed to restore working directory: %v", err)
		}
	})
}

func TestReleaseDeliveryHistoryIntegration(t *testing.T) {
	releaseUseTempDirectory(t)

	telegram := &releaseMockClient{}
	discord := &releaseMockClient{err: messenger.NewDeliveryError(
		"discord", messenger.ErrorRateLimit, 429, "API rate limit exceeded",
	)}

	// Each platform receives its own client; the shared factory only reads.
	factory := func(platform string) (messenger.Messenger, error) {
		switch platform {
		case "telegram":
			return telegram, nil
		case "discord":
			return discord, nil
		default:
			return nil, messenger.NewDeliveryError(platform, messenger.ErrorConfiguration, 0, "unexpected platform")
		}
	}

	message := notification.Success.Apply("**Build completed**", true)
	var stdout, stderr bytes.Buffer

	code := sendToTargets("telegram,discord", message, factory, func(string) string {
		return ""
	}, formatter.Markdown, false, &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit code = %d, want 1; output: %s%s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "History: saved as message #") ||
		!strings.Contains(stdout.String(), "Successful: 1") ||
		!strings.Contains(stderr.String(), string(messenger.ErrorRateLimit)) {
		t.Errorf("unexpected delivery summary: %s%s", stdout.String(), stderr.String())
	}

	for _, client := range []*releaseMockClient{telegram, discord} {
		if client.message != message || client.format != formatter.Markdown {
			t.Error("client did not receive expected message and format")
		}
	}

	// Exercise the public history commands against the temporary database.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"history"}, &stdout, &stderr); code != 0 {
		t.Fatalf("history exit code = %d; output: %s%s", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"#1", "Build completed", "Deliveries: 2", "Successful: 1", "Failed: 1"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("history must contain %q; got %s", want, stdout.String())
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"history", "show", "1"}, &stdout, &stderr); code != 0 {
		t.Fatalf("history show exit code = %d; output: %s%s", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"telegram", "discord", "Build completed"} {
		if !strings.Contains(strings.ToLower(stdout.String()), strings.ToLower(want)) {
			t.Errorf("history details must contain %q; got %s", want, stdout.String())
		}
	}
}

func TestReleaseNoHistoryDoesNotCreateDatabase(t *testing.T) {
	releaseUseTempDirectory(t)
	client := &releaseMockClient{}
	factory := func(string) (messenger.Messenger, error) {
		return client, nil
	}

	var stdout, stderr bytes.Buffer
	code := sendToTargets("telegram", "Private test", factory, func(string) string {
		return ""
	}, formatter.Plain, true, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d; output: %s%s", code, stdout.String(), stderr.String())
	}
	if client.message != "Private test" || client.format != formatter.Plain {
		t.Error("unexpected message passed to mock client")
	}
	if !strings.Contains(stdout.String(), "History: disabled for this message.") {
		t.Error("expected history-disabled confirmation")
	}
	if _, err := os.Stat(database.DefaultPath); !os.IsNotExist(err) {
		t.Errorf("database must not be created without history, got %v", err)
	}
}
