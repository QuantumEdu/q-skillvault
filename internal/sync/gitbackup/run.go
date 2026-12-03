package gitbackup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Options describes a Git backup operation independently of CLI parsing.
type Options struct {
	Action, Config, DefaultDB, Repo, Note, Output, Source string
	VaultHome, Objects                                    string
	NoPush, Yes, IncludeObjects                           bool
}

// Run executes a backup operation with the existing skillvault-sync configuration.
func Run(ctx context.Context, out io.Writer, opts Options) error {
	cfg, err := loadConfig(opts.Config, opts.DefaultDB)
	if err != nil {
		return err
	}
	remoteDB := filepath.Join(cfg.repoDir, "vault.db")
	if opts.IncludeObjects && !opts.NoPush {
		return errors.New("--include-objects requires --no-push: artifact archives are not encrypted")
	}
	if opts.IncludeObjects || opts.Objects != "" {
		home, err := filepath.Abs(opts.VaultHome)
		if err != nil {
			return err
		}
		if cfg.dbPath != filepath.Join(home, "vault.db") {
			return errors.New("artifact backup requires the database to be vault.db in SKILLVAULT_HOME; check SKILLVAULT_DB_PATH")
		}
		opts.VaultHome = home
	}
	if opts.IncludeObjects {
		if opts.Action != "snapshot" {
			return errors.New("--include-objects is only supported by snapshot")
		}
		if opts.Note != "" {
			return errors.New("--note is only supported for Git snapshots, not local artifact bundles")
		}
		path, err := writeObjectSnapshot(ctx, cfg.dbPath, opts.VaultHome)
		if err == nil {
			fmt.Fprintln(out, "Object snapshot:", path)
		}
		return err
	}
	switch opts.Action {
	case "status":
		return cfg.status(ctx, out, remoteDB)
	case "init":
		if opts.Repo != "" {
			cfg.repoURL = opts.Repo
		}
		if err := cfg.init(ctx, opts.Repo != ""); err != nil {
			return err
		}
		fmt.Fprintln(out, "Backup checkout:", cfg.repoDir)
		return nil
	case "apply":
		if !opts.Yes {
			return errors.New("apply replaces the active vault contents; pass --yes to confirm")
		}
		if opts.Objects != "" {
			source, cleanup, err := stageObjectDatabase(opts.Source, cfg.dbPath)
			if err != nil {
				return err
			}
			defer cleanup()
			finish, err := restoreObjects(ctx, source, opts.Objects, opts.VaultHome)
			if err != nil {
				return err
			}
			backup, err := restore(ctx, cfg.dbPath, source)
			printBackup(out, backup)
			err = errors.Join(err, finish(err == nil))
			if err == nil {
				fmt.Fprintln(out, "Restored vault and objects:", cfg.dbPath)
			}
			return err
		}
		backup, err := restore(ctx, cfg.dbPath, opts.Source)
		printBackup(out, backup)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "Restored vault:", cfg.dbPath)
		return nil
	}

	return cfg.withRepoLock(ctx, func() error {
		switch opts.Action {
		case "pull":
			return cfg.pull(ctx)
		case "snapshot":
			return cfg.exportSnapshot(ctx, opts.Note, !opts.NoPush)
		case "unify":
			if err := checkCheckoutSnapshot(remoteDB); err != nil {
				return err
			}
			output := opts.Output
			if output == "" {
				output = filepath.Join(os.TempDir(), "skillvault_unified.db")
			}
			result, err := unify(ctx, cfg.dbPath, remoteDB, output)
			if err == nil {
				fmt.Fprintf(out, "Unified vault: %s (+%d new entries, %d updated)\n", output, result.added, result.updated)
			}
			return err
		case "sync":
			if err := cfg.pull(ctx); err != nil {
				return err
			}
			if err := checkCheckoutSnapshot(remoteDB); err == nil {
				result, err := mergeWithRemote(ctx, cfg.dbPath, remoteDB, true)
				printBackup(out, result.backup)
				if err != nil {
					return err
				}
				fmt.Fprintf(out, "Merged %d new entries and updated %d\n", result.added, result.updated)
			} else if !os.IsNotExist(err) {
				return err
			}
			return cfg.exportSnapshot(ctx, opts.Note, !opts.NoPush)
		default:
			return fmt.Errorf("unknown Git backup action %q", opts.Action)
		}
	})
}

func printBackup(out io.Writer, backup string) {
	if backup != "" {
		fmt.Fprintln(out, "Pre-apply backup:", backup)
	}
}

func (cfg config) status(ctx context.Context, out io.Writer, remoteDB string) error {
	fmt.Fprintf(out, "Config: %s\nCheckout: %s\nBranch: %s\nAuto-push: %t\n", cfg.path, cfg.repoDir, cfg.branch, cfg.autoPush)
	if err := checkCheckoutSnapshot(remoteDB); err != nil && !os.IsNotExist(err) {
		return err
	}
	var available int
	for _, path := range []string{cfg.dbPath, remoteDB} {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			fmt.Fprintf(out, "%s: missing\n", path)
			continue
		} else if err != nil {
			return err
		}
		database, err := openDatabase(path, "ro")
		if err != nil {
			return err
		}
		var projects, entries, version int
		err = database.QueryRowContext(ctx, `SELECT
			(SELECT count(*) FROM projects), (SELECT count(*) FROM entries),
			(SELECT COALESCE(max(version), 0) FROM schema_migrations)`).Scan(&projects, &entries, &version)
		err = errors.Join(err, database.Close())
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		fmt.Fprintf(out, "%s: %d projects, %d entries (schema %d)\n", path, projects, entries, version)
		available++
	}
	if available == 2 {
		conn, err := openDatabase(cfg.dbPath, "ro")
		if err != nil {
			return err
		}
		defer conn.Close()
		uri, err := dbURI(remoteDB, "ro")
		if err != nil {
			return err
		}
		if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS backup", uri); err != nil {
			return err
		}
		for _, table := range []string{"projects", "entries"} {
			var local, remote, shared int
			err := conn.QueryRowContext(ctx, fmt.Sprintf(`SELECT
				(SELECT count(*) FROM (SELECT id FROM main.%[1]s EXCEPT SELECT id FROM backup.%[1]s)),
				(SELECT count(*) FROM (SELECT id FROM backup.%[1]s EXCEPT SELECT id FROM main.%[1]s)),
				(SELECT count(*) FROM (SELECT id FROM main.%[1]s INTERSECT SELECT id FROM backup.%[1]s))`, table)).
				Scan(&local, &remote, &shared)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "%s: %d local only, %d checkout only, %d shared\n", table, local, remote, shared)
		}
	}
	if _, err := os.Lstat(filepath.Join(cfg.repoDir, ".git")); err == nil {
		status, err := git(ctx, cfg.repoDir, "status", "--short", "--branch")
		if err != nil {
			return err
		}
		fmt.Fprintln(out, status)
	}
	return nil
}

// The checkout is populated by Git. Accept regular snapshot files and reject
// filesystem indirections before SQLite opens the database or any sidecars.
func checkCheckoutSnapshot(path string) error {
	for _, name := range []string{path, path + "-wal", path + "-shm", path + "-journal"} {
		info, err := os.Lstat(name)
		if os.IsNotExist(err) && name != path {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("backup snapshot path %s must be a regular file", name)
		}
	}
	return nil
}
