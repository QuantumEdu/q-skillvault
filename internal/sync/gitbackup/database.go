package gitbackup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/quantum-6/skillvault/internal/db"
	"modernc.org/sqlite"
)

func dbURI(path, mode string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	path = filepath.ToSlash(absolute)
	if runtime.GOOS == "windows" && !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	parameters := url.Values{
		"mode":    {mode},
		"_txlock": {"immediate"},
		"_pragma": {"busy_timeout(5000)", "foreign_keys(ON)"},
	}
	return (&url.URL{Scheme: "file", Path: path, RawQuery: parameters.Encode()}).String(), nil
}

func openDatabase(path, mode string) (*sql.DB, error) {
	uri, err := dbURI(path, mode)
	if err != nil {
		return nil, err
	}
	conn, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	return conn, nil
}

// snapshot reads the committed database, including any committed WAL pages.
// destination must be a new path in a private staging directory.
func snapshot(ctx context.Context, source, destination string) error {
	conn, err := openDatabase(source, "ro")
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "VACUUM INTO ?", destination); err != nil {
		return fmt.Errorf("snapshot %s: %w", source, err)
	}
	return checkDatabase(ctx, destination)
}

func checkDatabase(ctx context.Context, path string) error {
	conn, err := openDatabase(path, "ro")
	if err != nil {
		return err
	}
	defer conn.Close()
	var result string
	if err := conn.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("SQLite integrity check failed for %s: %s", path, result)
	}
	// Even a healthy arbitrary SQLite file is not necessarily a vault.
	var count int
	if err := conn.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema
		WHERE type='table' AND name IN ('projects', 'entries', 'schema_migrations')`).Scan(&count); err != nil {
		return err
	}
	if count != 3 {
		return fmt.Errorf("%s is not a SkillVault database", path)
	}
	return nil
}

func migrateDatabase(path string) error {
	conn, err := openDatabase(path, "rw")
	if err != nil {
		return err
	}
	defer conn.Close()
	return db.RunMigrations(conn)
}

func databaseVersion(ctx context.Context, path string) (int, error) {
	conn, err := openDatabase(path, "ro")
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	var version int
	err = conn.QueryRowContext(ctx, "SELECT COALESCE(max(version), 0) FROM schema_migrations").Scan(&version)
	return version, err
}

func sameFile(a, b string) (bool, error) {
	statA, err := os.Stat(a)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	statB, err := os.Stat(b)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	return statA != nil && statB != nil && os.SameFile(statA, statB), nil
}

func makeBackup(ctx context.Context, path string) (string, error) {
	dir := filepath.Join(filepath.Dir(path), "exports")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".pre-apply-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	working := filepath.Join(stage, "vault.db")
	if err := snapshot(ctx, path, working); err != nil {
		return "", err
	}
	destination := filepath.Join(dir, "pre-apply-backup-"+time.Now().UTC().Format("20060102-150405.000000000")+".db")
	return destination, publishDatabase(working, destination)
}

func publishDatabase(source, destination string) error {
	if err := os.Chmod(source, 0600); err != nil {
		return err
	}
	return os.Rename(source, destination)
}

// restore uses SQLite's online backup API so a live database keeps its inode
// and WAL coordination. It does not copy or unlink an active database file.
func restore(ctx context.Context, destination, source string) (string, error) {
	same, err := sameFile(destination, source)
	if err != nil {
		return "", err
	}
	if same {
		return "", errors.New("the restoration source is the active database")
	}
	if err := checkDatabase(ctx, source); err != nil {
		return "", err
	}
	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(dir, ".restore-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	ready := filepath.Join(stage, "vault.db")
	if err := snapshot(ctx, source, ready); err != nil {
		return "", err
	}
	if err := migrateDatabase(ready); err != nil {
		return "", fmt.Errorf("migrate restoration source: %w", err)
	}
	if _, err := os.Stat(destination); os.IsNotExist(err) {
		if err := os.Chmod(ready, 0600); err != nil {
			return "", err
		}
		// Publish a complete image and fail if another client initialized first.
		return "", os.Link(ready, destination)
	} else if err != nil {
		return "", err
	}
	backup := ""
	info, err := os.Stat(destination)
	if err != nil {
		return "", err
	}
	if info.Size() != 0 {
		backup, err = makeBackup(ctx, destination)
		if err != nil {
			return "", fmt.Errorf("create pre-apply backup: %w", err)
		}
	}
	uri, err := dbURI(ready, "ro")
	if err != nil {
		return backup, err
	}
	database, err := openDatabase(destination, "rw")
	if err != nil {
		return backup, err
	}
	defer database.Close()
	conn, err := database.Conn(ctx)
	if err != nil {
		return backup, err
	}
	defer conn.Close()
	err = conn.Raw(func(driverConn any) error {
		backup, err := driverConn.(interface {
			NewRestore(string) (*sqlite.Backup, error)
		}).NewRestore(uri)
		if err != nil {
			return err
		}
		_, stepErr := backup.Step(-1)
		return errors.Join(stepErr, backup.Finish())
	})
	return backup, err
}

func timestamp(value string) time.Time {
	// modernc's default Go-written timestamps can contain a space before
	// the numeric offset and an optional zone name or monotonic suffix.
	if parts := strings.Fields(value); len(parts) >= 3 {
		if parsed, err := time.Parse("2006-01-02 15:04:05 -0700", strings.Join(parts[:3], " ")); err == nil {
			return parsed
		}
	}
	value = strings.Replace(value, " ", "T", 1)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05-0700",
		"2006-01-02T15:04:05-07", "2006-01-02T15:04:05", time.DateOnly} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed
		}
	}
	return time.Time{}
}
