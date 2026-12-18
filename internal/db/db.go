package db

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/mbagusaditya/scrobbles-cli/internal/config"
)

// Driver defines the standard interface for each database driver implementation.
type Driver interface {
	Name() string
	Open() (*sql.DB, error)
}

// OpenLocal opens the local SQLite database and runs pending forward-only schema migrations.
func OpenLocal(cfg *config.Config) (*sql.DB, error) {
	driver := NewSQLiteDriver(cfg.LocalDBPath)
	database, err := driver.Open()
	if err != nil {
		return nil, err
	}

	if err := Migrate(context.Background(), database); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("failed to migrate local SQLite schema: %w", err)
	}

	return database, nil
}

// OpenRemote validates Turso credentials, opens the remote connection, and ensures v3 schema compatibility.
func OpenRemote(cfg *config.Config) (*sql.DB, error) {
	if err := cfg.ValidateRemote(); err != nil {
		return nil, err
	}

	driver := NewTursoDriver(cfg.DatabaseURL, cfg.DatabaseAuthToken)
	database, err := driver.Open()
	if err != nil {
		return nil, err
	}

	if err := EnsureRemoteSchema(context.Background(), database); err != nil {
		_ = database.Close()
		return nil, fmt.Errorf("failed to migrate remote Turso schema: %w", err)
	}

	return database, nil
}
