package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"messengerhub/internal/database"
	"messengerhub/internal/destination"
	"messengerhub/internal/messenger"
	"messengerhub/internal/service"
)

func TestParseHistoryID(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    int64
		wantErr bool
	}{
		{
			name: "valid ID",
			args: []string{"42"},
			want: 42,
		},
		{
			name:    "missing ID",
			wantErr: true,
		},
		{
			name:    "zero ID",
			args:    []string{"0"},
			wantErr: true,
		},
		{
			name:    "negative ID",
			args:    []string{"-1"},
			wantErr: true,
		},
		{
			name:    "invalid ID",
			args:    []string{"abc"},
			wantErr: true,
		},
		{
			name:    "extra arguments",
			args:    []string{"1", "2"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := parseHistoryID(tt.args)

			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}

			if id != tt.want {
				t.Errorf("got ID %d, want %d", id, tt.want)
			}
		})
	}
}

func TestMessagePreview(t *testing.T) {
	tests := []struct {
		content string
		limit   int
		want    string
	}{
		{"Hello", 10, "Hello"},
		{"Hello world", 6, "Hello…"},
		{"Hello\nworld", 20, "Hello world"},
		{"  Hello   world  ", 20, "Hello world"},
		{"你好世界", 3, "你好…"},
		{"🚀🚀🚀", 2, "🚀…"},
		{"Hello", 0, ""},
	}

	for _, tt := range tests {
		got := messagePreview(tt.content, tt.limit)

		if got != tt.want {
			t.Errorf(
				"got %q, want %q",
				got,
				tt.want,
			)
		}
	}
}

func TestPrintEmptyHistory(t *testing.T) {
	var output bytes.Buffer

	printHistoryList(nil, &output)

	if !strings.Contains(
		output.String(),
		"No history entries found.",
	) {
		t.Error("expected an empty history message")
	}
}

func TestPrintHistoryList(t *testing.T) {
	var output bytes.Buffer

	entries := []database.HistoryEntry{
		{
			Message: database.Message{
				ID:        1,
				Content:   "Test message",
				CreatedAt: time.Now().UTC(),
			},
			Deliveries: []database.Delivery{
				{Status: database.StatusSuccess},
				{Status: database.StatusFailed},
			},
		},
	}

	printHistoryList(entries, &output)

	expected := []string{
		"#1",
		"Test message",
		"Deliveries: 2",
		"Successful: 1",
		"Failed: 1",
	}

	for _, value := range expected {
		if !strings.Contains(output.String(), value) {
			t.Errorf("output does not contain %q", value)
		}
	}
}

func TestHistoryInvalidArguments(t *testing.T) {
	tests := [][]string{
		{"history", "--limit", "0"},
		{"history", "--limit", "1001"},
		{"history", "--status", "invalid"},
		{"history", "--platform", "unknown"},
		{"history", "show", "abc"},
		{"history", "delete"},
	}

	for _, args := range tests {
		var stdout bytes.Buffer
		var stderr bytes.Buffer

		code := Run(args, &stdout, &stderr)

		if code != 2 {
			t.Errorf(
				"arguments %v returned code %d, want 2",
				args,
				code,
			)
		}
	}
}

func TestSaveDeliveryHistory(t *testing.T) {
	ctx := context.Background()

	path := filepath.Join(t.TempDir(), "history.db")

	db, err := database.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repository := database.NewHistoryRepository(db)

	targetMap := map[string]destination.Target{
		"telegram-dev": {
			Name:     "telegram-dev",
			Platform: "telegram",
		},
		"discord-dev": {
			Name:     "discord-dev",
			Platform: "discord",
		},
	}

	report := service.DeliveryReport{
		Results: []service.DeliveryResult{
			{
				Platform: "telegram-dev",
				Duration: 100 * time.Millisecond,
			},
			{
				Platform: "discord-dev",
				Duration: 200 * time.Millisecond,
				Error: messenger.NewDeliveryError(
					"discord",
					messenger.ErrorRateLimit,
					429,
					"API rate limit exceeded",
				),
			},
		},
	}

	createdAt := time.Now().UTC()

	id, err := saveDeliveryHistory(
		ctx,
		repository,
		"History integration test",
		createdAt,
		report,
		targetMap,
	)
	if err != nil {
		t.Fatal(err)
	}

	entry, err := repository.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Message.Content != "History integration test" {
		t.Error("unexpected message content")
	}

	if !entry.Message.CreatedAt.Equal(createdAt) {
		t.Error("message timestamp was not preserved")
	}

	if len(entry.Deliveries) != 2 {
		t.Fatalf(
			"got %d deliveries, want 2",
			len(entry.Deliveries),
		)
	}

	first := entry.Deliveries[0]

	if first.Platform != "telegram" ||
		first.Destination != "telegram-dev" ||
		first.Status != database.StatusSuccess {
		t.Errorf("unexpected successful delivery: %+v", first)
	}

	second := entry.Deliveries[1]

	if second.Platform != "discord" ||
		second.Destination != "discord-dev" ||
		second.Status != database.StatusFailed {
		t.Errorf("unexpected failed delivery: %+v", second)
	}

	if second.StatusCode != 429 {
		t.Errorf("unexpected HTTP status: %d", second.StatusCode)
	}

	if second.ErrorKind != string(messenger.ErrorRateLimit) {
		t.Errorf("unexpected error kind: %s", second.ErrorKind)
	}
}
