package database

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// newTestRepository creates an isolated database for a test.
func newTestRepository(
	t *testing.T,
) (*sql.DB, *HistoryRepository) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "test.db")

	db, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("failed to open test database: %v", err)
	}

	t.Cleanup(func() {
		db.Close()
	})

	return db, NewHistoryRepository(db)
}

// testDeliveries returns sample delivery results.
func testDeliveries() []Delivery {
	return []Delivery{
		{
			Destination: "telegram-dev",
			Platform:    "telegram",
			Status:      StatusSuccess,
			Duration:    420 * time.Millisecond,
		},
		{
			Destination:  "discord-dev",
			Platform:     "discord",
			Status:       StatusFailed,
			ErrorKind:    "rate_limited",
			ErrorMessage: "Too many requests",
			StatusCode:   429,
			Duration:     210 * time.Millisecond,
		},
	}
}

func TestOpenCreatesDatabase(t *testing.T) {
	ctx := context.Background()

	path := filepath.Join(
		t.TempDir(),
		"data",
		"messengerhub.db",
	)

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("database file was not created: %v", err)
	}
}

func TestMigrations(t *testing.T) {
	db, _ := newTestRepository(t)

	var version int

	err := db.QueryRow(
		"SELECT MAX(version) FROM schema_migrations",
	).Scan(&version)

	if err != nil {
		t.Fatal(err)
	}

	if version != 1 {
		t.Errorf("got migration version %d, want 1", version)
	}
}

func TestMigrationsAreIdempotent(t *testing.T) {
	db, _ := newTestRepository(t)

	if err := migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}

	var count int

	err := db.QueryRow(
		"SELECT COUNT(*) FROM schema_migrations",
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 {
		t.Errorf("got %d migration records, want 1", count)
	}
}

func TestSaveAndGetMessage(t *testing.T) {
	_, repository := newTestRepository(t)

	ctx := context.Background()

	message := Message{
		Content:   "Build successful",
		CreatedAt: time.Now().UTC(),
	}

	id, err := repository.Save(
		ctx,
		message,
		testDeliveries(),
	)
	if err != nil {
		t.Fatal(err)
	}

	if id <= 0 {
		t.Fatalf("invalid message ID: %d", id)
	}

	entry, err := repository.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Message.Content != message.Content {
		t.Errorf(
			"got content %q, want %q",
			entry.Message.Content,
			message.Content,
		)
	}

	if !entry.Message.CreatedAt.Equal(message.CreatedAt) {
		t.Error("message timestamp was not preserved")
	}

	if len(entry.Deliveries) != 2 {
		t.Fatalf(
			"got %d deliveries, want 2",
			len(entry.Deliveries),
		)
	}

	first := entry.Deliveries[0]

	if first.Destination != "telegram-dev" {
		t.Errorf("unexpected destination: %s", first.Destination)
	}

	if first.Platform != "telegram" {
		t.Errorf("unexpected platform: %s", first.Platform)
	}

	if first.Status != StatusSuccess {
		t.Errorf("unexpected status: %s", first.Status)
	}

	if first.Duration != 420*time.Millisecond {
		t.Errorf("unexpected duration: %s", first.Duration)
	}

	second := entry.Deliveries[1]

	if second.Status != StatusFailed {
		t.Errorf("unexpected status: %s", second.Status)
	}

	if second.StatusCode != 429 {
		t.Errorf("unexpected status code: %d", second.StatusCode)
	}

	if second.ErrorKind != "rate_limited" {
		t.Errorf("unexpected error kind: %s", second.ErrorKind)
	}

	if second.ErrorMessage != "Too many requests" {
		t.Errorf("unexpected error message: %s", second.ErrorMessage)
	}
}

func TestListMessages(t *testing.T) {
	_, repository := newTestRepository(t)

	ctx := context.Background()

	baseTime := time.Now().UTC()

	messages := []string{
		"First message",
		"Second message",
		"Third message",
	}

	for i, content := range messages {
		_, err := repository.Save(
			ctx,
			Message{
				Content: content,
				CreatedAt: baseTime.Add(
					time.Duration(i) * time.Second,
				),
			},
			testDeliveries(),
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	entries, err := repository.List(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2", len(entries))
	}

	if entries[0].Message.Content != "Third message" {
		t.Error("history is not ordered correctly")
	}

	if entries[1].Message.Content != "Second message" {
		t.Error("history is not ordered correctly")
	}

	if len(entries[0].Deliveries) != 2 {
		t.Error("delivery results were not loaded")
	}
}

func TestListEmptyHistory(t *testing.T) {
	_, repository := newTestRepository(t)

	entries, err := repository.List(
		context.Background(),
		10,
	)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 0 {
		t.Error("expected an empty history")
	}
}

func TestSaveEmptyMessage(t *testing.T) {
	_, repository := newTestRepository(t)

	_, err := repository.Save(
		context.Background(),
		Message{Content: "   "},
		testDeliveries(),
	)

	if err == nil {
		t.Fatal("expected a validation error")
	}
}

func TestSaveWithoutDeliveries(t *testing.T) {
	_, repository := newTestRepository(t)

	_, err := repository.Save(
		context.Background(),
		Message{Content: "Test message"},
		nil,
	)

	if err == nil {
		t.Fatal("expected a validation error")
	}
}

func TestTransactionRollback(t *testing.T) {
	db, repository := newTestRepository(t)

	deliveries := testDeliveries()

	deliveries[1].Status = DeliveryStatus("invalid")

	_, err := repository.Save(
		context.Background(),
		Message{Content: "Rollback test"},
		deliveries,
	)

	if err == nil {
		t.Fatal("expected a transaction error")
	}

	for _, table := range []string{"messages", "deliveries"} {
		var count int

		err := db.QueryRow(
			"SELECT COUNT(*) FROM " + table,
		).Scan(&count)

		if err != nil {
			t.Fatal(err)
		}

		if count != 0 {
			t.Errorf(
				"expected empty table %s after rollback, got %d records",
				table,
				count,
			)
		}
	}
}

func TestDeleteMessage(t *testing.T) {
	db, repository := newTestRepository(t)

	ctx := context.Background()

	id, err := repository.Save(
		ctx,
		Message{Content: "Delete test"},
		testDeliveries(),
	)
	if err != nil {
		t.Fatal(err)
	}

	if err := repository.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}

	_, err = repository.Get(ctx, id)

	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected sql.ErrNoRows, got %v", err)
	}

	var count int

	err = db.QueryRow(
		"SELECT COUNT(*) FROM deliveries WHERE message_id = ?",
		id,
	).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Error("associated deliveries were not deleted")
	}
}

func TestGetMissingMessage(t *testing.T) {
	_, repository := newTestRepository(t)

	_, err := repository.Get(
		context.Background(),
		999,
	)

	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected sql.ErrNoRows, got %v", err)
	}
}

func TestParameterizedQueries(t *testing.T) {
	_, repository := newTestRepository(t)

	ctx := context.Background()

	content := "'; DROP TABLE messages; --"

	id, err := repository.Save(
		ctx,
		Message{Content: content},
		testDeliveries(),
	)
	if err != nil {
		t.Fatal(err)
	}

	entry, err := repository.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Message.Content != content {
		t.Error("message content was not preserved")
	}
}

func TestDatabasePersistence(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "persistent.db")

	db, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}

	repository := NewHistoryRepository(db)

	id, err := repository.Save(
		ctx,
		Message{Content: "Persistent message"},
		testDeliveries(),
	)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repository = NewHistoryRepository(db)

	entry, err := repository.Get(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Message.Content != "Persistent message" {
		t.Error("message was not preserved after reopening")
	}

	if len(entry.Deliveries) != 2 {
		t.Error("delivery results were not preserved")
	}
}
