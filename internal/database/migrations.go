package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type migration struct {
	Version int
	Name    string
}

var migrations = []migration{
	{
		Version: 1,
		Name:    "001_initial.sql",
	},
}

// migrate applies all pending database migrations.
func migrate(ctx context.Context, db *sql.DB) error {
	const createMigrationTable = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
		)
	`

	if _, err := db.ExecContext(
		ctx,
		createMigrationTable,
	); err != nil {
		return fmt.Errorf("failed to create migration table: %w", err)
	}

	for _, item := range migrations {
		if err := applyMigration(ctx, db, item); err != nil {
			return fmt.Errorf(
				"migration %d failed: %w",
				item.Version,
				err,
			)
		}
	}

	return nil
}

// applyMigration executes a migration if it has not been applied.
func applyMigration(
	ctx context.Context,
	db *sql.DB,
	item migration,
) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var applied bool

	err = tx.QueryRowContext(
		ctx,
		`SELECT EXISTS (
			SELECT 1
			FROM schema_migrations
			WHERE version = ?
		)`,
		item.Version,
	).Scan(&applied)

	if err != nil {
		return err
	}

	if applied {
		return nil
	}

	content, err := migrationFiles.ReadFile(
		"migrations/" + item.Name,
	)
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(
		ctx,
		string(content),
	); err != nil {
		return err
	}

	if _, err := tx.ExecContext(
		ctx,
		"INSERT INTO schema_migrations (version) VALUES (?)",
		item.Version,
	); err != nil {
		return err
	}

	return tx.Commit()
}
