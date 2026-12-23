package database

import (
	"context"
	"fmt"
	"strings"
)

// HistoryFilter defines criteria for filtering message history.
type HistoryFilter struct {
	Limit       int
	Platform    string
	Destination string
	Status      DeliveryStatus
}

// ListFiltered retrieves messages matching the specified filters.
func (r *HistoryRepository) ListFiltered(
	ctx context.Context,
	filter HistoryFilter,
) ([]HistoryEntry, error) {
	if filter.Limit <= 0 {
		return nil, fmt.Errorf("history limit must be positive")
	}

	if filter.Status != "" &&
		filter.Status != StatusSuccess &&
		filter.Status != StatusFailed {
		return nil, fmt.Errorf("invalid delivery status")
	}

	conditions := []string{"d.message_id = m.id"}
	args := make([]any, 0)

	if filter.Platform != "" {
		conditions = append(conditions, "d.platform = ?")
		args = append(args, filter.Platform)
	}

	if filter.Destination != "" {
		conditions = append(conditions, "d.destination = ?")
		args = append(args, filter.Destination)
	}

	if filter.Status != "" {
		conditions = append(conditions, "d.status = ?")
		args = append(args, filter.Status)
	}

	query := `
		SELECT m.id, m.content, m.created_at
		FROM messages AS m
		WHERE EXISTS (
			SELECT 1
			FROM deliveries AS d
			WHERE ` + strings.Join(conditions, " AND ") + `
		)
		ORDER BY m.created_at DESC, m.id DESC
		LIMIT ?
	`

	args = append(args, filter.Limit)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query filtered history: %w", err)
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

	// Release the connection before loading delivery records.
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
