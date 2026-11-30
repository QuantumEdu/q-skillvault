package db

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// RunMigrations applies all pending migrations to the database.
// It is idempotent — running it multiple times is safe.
func RunMigrations(db *sql.DB) error {
	// Ensure the schema_migrations table exists first
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (
		version     INTEGER PRIMARY KEY,
		name        TEXT NOT NULL,
		applied_at  DATETIME DEFAULT CURRENT_TIMESTAMP
	)`)
	if err != nil {
		return fmt.Errorf("failed to create schema_migrations: %w", err)
	}

	// Get already-applied versions
	applied := make(map[int]bool)
	rows, err := db.Query("SELECT version FROM schema_migrations")
	if err != nil {
		return fmt.Errorf("failed to query schema_migrations: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return fmt.Errorf("failed to scan version: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to read schema migrations: %w", err)
	}
	rows.Close()

	migrations, err := embeddedMigrations()
	if err != nil {
		return err
	}

	for version := range applied {
		if version > migrations[len(migrations)-1].version {
			return fmt.Errorf("vault schema version %d requires a newer SkillVault", version)
		}
	}

	// Apply pending migrations
	for _, m := range migrations {
		if applied[m.version] {
			continue
		}

		sqlBytes, err := fs.ReadFile(migrationsFS, m.path)
		if err != nil {
			return fmt.Errorf("failed to read migration %s: %w", m.name, err)
		}

		// New migrations run atomically on a single connection. Legacy scripts
		// retain their existing PRAGMA behavior (some rebuild tables with FK off).
		if m.version >= 14 {
			err = applyAtomicMigration(db, string(sqlBytes))
		} else {
			_, err = db.Exec(string(sqlBytes))
		}
		if err != nil {
			return fmt.Errorf("migration %s (v%d) failed: %w", m.name, m.version, err)
		}
	}

	return nil
}

type migration struct {
	version int
	name    string
	path    string
}

func embeddedMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("failed to read migrations directory: %w", err)
	}

	var migrations []migration
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		// Parse version from prefix: "001_init.sql" → version 1
		parts := strings.SplitN(e.Name(), "_", 2)
		if len(parts) < 2 {
			continue
		}
		version, err := strconv.Atoi(parts[0])
		if err != nil {
			continue
		}
		migrations = append(migrations, migration{
			version: version,
			name:    strings.TrimSuffix(parts[1], ".sql"),
			path:    "migrations/" + e.Name(),
		})
	}
	sort.Slice(migrations, func(i, j int) bool {
		return migrations[i].version < migrations[j].version
	})

	if len(migrations) == 0 {
		return nil, fmt.Errorf("no embedded vault migrations")
	}
	return migrations, nil
}

// OpenDB opens a SQLite database at the given path.
// Use ":memory:" for an in-memory database.
func OpenDB(dbPath string) (*sql.DB, error) {
	if dbPath != ":memory:" {
		dir := filepath.Dir(dbPath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return nil, fmt.Errorf("failed to create database directory: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Enable WAL mode and foreign keys
	pragmas := []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			db.Close()
			return nil, fmt.Errorf("failed to set %s: %w", p, err)
		}
	}

	return db, nil
}

func applyAtomicMigration(db *sql.DB, script string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(script); err != nil {
		return err
	}
	return tx.Commit()
}
