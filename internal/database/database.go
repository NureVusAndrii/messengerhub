package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// DefaultPath defines the default database location.
const DefaultPath = "data/messengerhub.db"

// Open opens and initializes a SQLite database.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	if path == "" {
		return nil, fmt.Errorf("database path cannot be empty")
	}

	if path != ":memory:" {
		directory := filepath.Dir(path)

		if err := os.MkdirAll(directory, 0700); err != nil {
			return nil, fmt.Errorf(
				"failed to create database directory: %w",
				err,
			)
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := initialize(ctx, db); err != nil {
		db.Close()
		return nil, err
	}

	return db, nil
}

// initialize configures the database and applies migrations.
func initialize(ctx context.Context, db *sql.DB) error {
	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("database connection failed: %w", err)
	}

	statements := []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA journal_mode = WAL",
	}

	for _, statement := range statements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("failed to configure database: %w", err)
		}
	}

	if err := migrate(ctx, db); err != nil {
		return fmt.Errorf("database migration failed: %w", err)
	}

	return nil
}
