package database

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

const timestampLayout = "2006-01-02T15:04:05.000000000Z"

// HistoryRepository manages stored messages and delivery results.
type HistoryRepository struct {
	db *sql.DB
}

// NewHistoryRepository creates a history repository.
func NewHistoryRepository(db *sql.DB) *HistoryRepository {
	return &HistoryRepository{
		db: db,
	}
}

// Save stores a message and its delivery results in one transaction.
func (r *HistoryRepository) Save(
	ctx context.Context,
	message Message,
	deliveries []Delivery,
) (int64, error) {
	if strings.TrimSpace(message.Content) == "" {
		return 0, fmt.Errorf("message content cannot be empty")
	}

	if len(deliveries) == 0 {
		return 0, fmt.Errorf("at least one delivery is required")
	}

	if message.CreatedAt.IsZero() {
		message.CreatedAt = time.Now().UTC()
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(
		ctx,
		`INSERT INTO messages (content, created_at)
		 VALUES (?, ?)`,
		message.Content,
		formatTimestamp(message.CreatedAt),
	)
	if err != nil {
		return 0, fmt.Errorf("failed to insert message: %w", err)
	}

	messageID, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("failed to retrieve message ID: %w", err)
	}

	for _, delivery := range deliveries {
		if err := insertDelivery(
			ctx,
			tx,
			messageID,
			delivery,
		); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return messageID, nil
}

// insertDelivery inserts a delivery result into a transaction.
func insertDelivery(
	ctx context.Context,
	tx *sql.Tx,
	messageID int64,
	delivery Delivery,
) error {
	if strings.TrimSpace(delivery.Destination) == "" {
		return fmt.Errorf("delivery destination cannot be empty")
	}

	if strings.TrimSpace(delivery.Platform) == "" {
		return fmt.Errorf("delivery platform cannot be empty")
	}

	if delivery.Status != StatusSuccess &&
		delivery.Status != StatusFailed {
		return fmt.Errorf("invalid delivery status")
	}

	if delivery.Duration < 0 {
		return fmt.Errorf("delivery duration cannot be negative")
	}

	if delivery.CreatedAt.IsZero() {
		delivery.CreatedAt = time.Now().UTC()
	}

	const query = `
		INSERT INTO deliveries (
			message_id,
			destination,
			platform,
			status,
			error_kind,
			error_message,
			status_code,
			duration_ms,
			created_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	_, err := tx.ExecContext(
		ctx,
		query,
		messageID,
		delivery.Destination,
		delivery.Platform,
		delivery.Status,
		delivery.ErrorKind,
		delivery.ErrorMessage,
		delivery.StatusCode,
		delivery.Duration.Milliseconds(),
		formatTimestamp(delivery.CreatedAt),
	)
	if err != nil {
		return fmt.Errorf("failed to insert delivery: %w", err)
	}

	return nil
}

// Get retrieves a message and its delivery results by ID.
func (r *HistoryRepository) Get(
	ctx context.Context,
	id int64,
) (HistoryEntry, error) {
	var entry HistoryEntry
	var createdAt string

	const query = `
		SELECT id, content, created_at
		FROM messages
		WHERE id = ?
	`

	err := r.db.QueryRowContext(
		ctx,
		query,
		id,
	).Scan(
		&entry.Message.ID,
		&entry.Message.Content,
		&createdAt,
	)
	if err != nil {
		return HistoryEntry{}, fmt.Errorf(
			"failed to retrieve message: %w",
			err,
		)
	}

	entry.Message.CreatedAt, err = parseTimestamp(createdAt)
	if err != nil {
		return HistoryEntry{}, err
	}

	entry.Deliveries, err = r.getDeliveries(ctx, id)
	if err != nil {
		return HistoryEntry{}, err
	}

	return entry, nil
}

// List retrieves the most recent messages and their delivery results.
func (r *HistoryRepository) List(
	ctx context.Context,
	limit int,
) ([]HistoryEntry, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("history limit must be positive")
	}

	const query = `
		SELECT id, content, created_at
		FROM messages
		ORDER BY created_at DESC, id DESC
		LIMIT ?
	`

	rows, err := r.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query history: %w", err)
	}
	defer rows.Close()

	entries := make([]HistoryEntry, 0)

	for rows.Next() {
		var entry HistoryEntry
		var createdAt string

		err := rows.Scan(
			&entry.Message.ID,
			&entry.Message.Content,
			&createdAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan message: %w", err)
		}

		entry.Message.CreatedAt, err = parseTimestamp(createdAt)
		if err != nil {
			return nil, err
		}

		entries = append(entries, entry)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read history: %w", err)
	}

	// Release the database connection before querying deliveries.
	if err := rows.Close(); err != nil {
		return nil, err
	}

	for i := range entries {
		deliveries, err := r.getDeliveries(
			ctx,
			entries[i].Message.ID,
		)
		if err != nil {
			return nil, err
		}

		entries[i].Deliveries = deliveries
	}

	return entries, nil
}

// getDeliveries retrieves all delivery results for a message.
func (r *HistoryRepository) getDeliveries(
	ctx context.Context,
	messageID int64,
) ([]Delivery, error) {
	const query = `
		SELECT
			id,
			message_id,
			destination,
			platform,
			status,
			error_kind,
			error_message,
			status_code,
			duration_ms,
			created_at
		FROM deliveries
		WHERE message_id = ?
		ORDER BY id ASC
	`

	rows, err := r.db.QueryContext(ctx, query, messageID)
	if err != nil {
		return nil, fmt.Errorf("failed to query deliveries: %w", err)
	}
	defer rows.Close()

	deliveries := make([]Delivery, 0)

	for rows.Next() {
		var delivery Delivery
		var durationMS int64
		var createdAt string

		err := rows.Scan(
			&delivery.ID,
			&delivery.MessageID,
			&delivery.Destination,
			&delivery.Platform,
			&delivery.Status,
			&delivery.ErrorKind,
			&delivery.ErrorMessage,
			&delivery.StatusCode,
			&durationMS,
			&createdAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan delivery: %w", err)
		}

		delivery.Duration = time.Duration(durationMS) * time.Millisecond

		delivery.CreatedAt, err = parseTimestamp(createdAt)
		if err != nil {
			return nil, err
		}

		deliveries = append(deliveries, delivery)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read deliveries: %w", err)
	}

	return deliveries, nil
}

// Delete removes a message and its associated delivery results.
func (r *HistoryRepository) Delete(
	ctx context.Context,
	id int64,
) error {
	result, err := r.db.ExecContext(
		ctx,
		"DELETE FROM messages WHERE id = ?",
		id,
	)
	if err != nil {
		return fmt.Errorf("failed to delete message: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected == 0 {
		return sql.ErrNoRows
	}

	return nil
}

// formatTimestamp converts a timestamp to a fixed-width UTC string.
func formatTimestamp(value time.Time) string {
	return value.UTC().Format(timestampLayout)
}

// parseTimestamp converts a stored timestamp into a time value.
func parseTimestamp(value string) (time.Time, error) {
	result, err := time.Parse(timestampLayout, value)
	if err != nil {
		return time.Time{}, fmt.Errorf(
			"invalid database timestamp: %w",
			err,
		)
	}

	return result, nil
}
