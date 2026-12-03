package gitbackup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const objectArchive = "vault.objects.zip"

type objectRecord struct {
	name, hash string
	size       int64
}

func readObjectRecords(ctx context.Context, database string) (map[string]objectRecord, error) {
	if err := checkCheckoutSnapshot(database); err != nil {
		return nil, err
	}
	db, err := openDatabase(database, "ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, `SELECT file_path, COALESCE(content_hash, ''), COALESCE(size_bytes, 0)
		FROM artifacts WHERE file_path <> '' ORDER BY file_path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	records := map[string]objectRecord{}
	for rows.Next() {
		var name string
		var record objectRecord
		if err := rows.Scan(&name, &record.hash, &record.size); err != nil {
			return nil, err
		}
		record.name, err = filepath.Localize(name)
		if err != nil || strings.Contains(name, "\\") || !strings.HasPrefix(name, "objects/") ||
			record.size < 0 || record.size == 1<<63-1 || len(record.hash) != 64 {
			return nil, fmt.Errorf("invalid artifact metadata for %q", name)
		}
		if old, ok := records[name]; ok && old != record {
			return nil, fmt.Errorf("conflicting artifact metadata for %q", name)
		}
		records[name] = record
	}
	return records, rows.Err()
}

// Open an actual regular file, never a symlink or special device in a checkout.
func openObject(root *os.Root, name string) (*os.File, error) {
	for dir := filepath.Dir(name); dir != "."; dir = filepath.Dir(dir) {
		info, err := root.Lstat(dir)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("artifact directory %q is not a real directory", dir)
		}
	}
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("artifact %q is not a regular file", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		_ = f.Close()
		return nil, fmt.Errorf("artifact %q changed while opening", name)
	}
	return f, nil
}

func databaseDigest(database string) (string, error) {
	root, err := os.OpenRoot(filepath.Dir(database))
	if err != nil {
		return "", err
	}
	defer root.Close()
	f, err := openObject(root, filepath.Base(database))
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	_, err = io.Copy(h, f)
	return fmt.Sprintf("%x", h.Sum(nil)), err
}

func copyVerified(dst io.Writer, src io.Reader, record objectRecord) error {
	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(src, record.size+1))
	if err != nil {
		return err
	}
	if written != record.size || fmt.Sprintf("%x", h.Sum(nil)) != record.hash {
		return fmt.Errorf("artifact %q does not match its recorded size or SHA-256", record.name)
	}
	return nil
}

// Build the database and archive as one local bundle. Publishing it outside
// the Git checkout keeps later pulls clean and avoids stale snapshot pairs.
func writeObjectSnapshot(ctx context.Context, database, vaultHome string) (string, error) {
	root, err := os.OpenRoot(vaultHome)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := makeObjectDirs(root, "exports"); err != nil {
		return "", err
	}
	dir := filepath.Join(vaultHome, "exports")
	stage, err := os.MkdirTemp(dir, ".object-snapshot-"+time.Now().UTC().Format("20060102-150405")+"-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	db := filepath.Join(stage, "vault.db")
	if err := snapshot(ctx, database, db); err != nil {
		return "", err
	}
	if err := migrateDatabase(db); err != nil {
		return "", err
	}
	if err := os.Chmod(db, 0600); err != nil {
		return "", err
	}
	if err := writeObjects(ctx, db, vaultHome, filepath.Join(stage, objectArchive)); err != nil {
		return "", err
	}
	final := strings.TrimPrefix(filepath.Base(stage), ".")
	if err := root.Rename(filepath.Join("exports", filepath.Base(stage)), filepath.Join("exports", final)); err != nil {
		return "", err
	}
	return filepath.Join(dir, final), nil
}

func writeObjects(ctx context.Context, database, vaultHome, archive string) error {
	records, err := readObjectRecords(ctx, database)
	if err != nil {
		return err
	}
	digest, err := databaseDigest(database)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(vaultHome)
	if err != nil {
		return err
	}
	defer root.Close()
	dst, err := os.OpenFile(archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	z := zip.NewWriter(dst)
	write := func() error {
		if err := z.SetComment(digest); err != nil {
			return err
		}
		// Stable member order makes repeated snapshots easier to inspect.
		for _, name := range slices.Sorted(maps.Keys(records)) {
			record := records[name]
			if err := ctx.Err(); err != nil {
				return err
			}
			f, err := openObject(root, record.name)
			if err != nil {
				return fmt.Errorf("backup artifact %q: %w", name, err)
			}
			member, err := z.Create(name)
			if err == nil {
				err = copyVerified(member, f, record)
			}
			if err := errors.Join(err, f.Close()); err != nil {
				return err
			}
		}
		return nil
	}
	return errors.Join(write(), z.Close(), dst.Close())
}

// restoreObjects verifies the entire archive before publishing any of its
// members. An existing object is never replaced; an identical one is reused.
func restoreObjects(ctx context.Context, database, archive, vaultHome string) (func(bool) error, error) {
	records, err := readObjectRecords(ctx, database)
	if err != nil {
		return nil, err
	}
	digest, err := databaseDigest(database)
	if err != nil {
		return nil, err
	}
	archiveDir, err := os.OpenRoot(filepath.Dir(archive))
	if err != nil {
		return nil, err
	}
	defer archiveDir.Close()
	archiveFile, err := openObject(archiveDir, filepath.Base(archive))
	if err != nil {
		return nil, err
	}
	defer archiveFile.Close()
	stat, err := archiveFile.Stat()
	if err != nil {
		return nil, err
	}
	z, err := zip.NewReader(archiveFile, stat.Size())
	if err != nil {
		return nil, err
	}
	if z.Comment != digest || len(z.File) != len(records) {
		return nil, errors.New("object archive does not match the selected database snapshot")
	}
	if err := os.MkdirAll(vaultHome, 0700); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(vaultHome)
	if err != nil {
		return nil, err
	}
	stagePath, err := os.MkdirTemp(vaultHome, ".restore-objects-")
	if err != nil {
		_ = root.Close()
		return nil, err
	}
	stage := filepath.Base(stagePath)
	var installed []string
	finish := func(commit bool) error {
		var err error
		if !commit {
			for _, name := range installed {
				err = errors.Join(err, root.Remove(name))
			}
		}
		return errors.Join(err, root.RemoveAll(stage), root.Close())
	}
	seen := map[string]bool{}
	pending := map[string]string{}
	for i, member := range z.File {
		record, ok := records[member.Name]
		if !ok || seen[member.Name] || !member.Mode().IsRegular() ||
			member.UncompressedSize64 != uint64(record.size) {
			return nil, errors.Join(fmt.Errorf("invalid or unexpected archive member %q", member.Name), finish(false))
		}
		seen[member.Name] = true
		temporary := filepath.Join(stage, fmt.Sprint(i))
		if err := extractObject(ctx, root, temporary, member, record); err != nil {
			return nil, errors.Join(err, finish(false))
		}
		pending[record.name] = temporary
	}
	for _, name := range slices.Sorted(maps.Keys(pending)) {
		// os.Root confines path resolution. Reject symlink parent components
		// as well, to avoid writing into aliased directories within the vault.
		parent := filepath.Dir(name)
		if err := makeObjectDirs(root, parent); err != nil {
			return nil, errors.Join(err, finish(false))
		}
		if err := root.Link(pending[name], name); err != nil {
			if !os.IsExist(err) {
				return nil, errors.Join(err, finish(false))
			}
			existing, err := openObject(root, name)
			if err == nil {
				record := records[filepath.ToSlash(name)]
				err = errors.Join(copyVerified(io.Discard, existing, record), existing.Close())
			}
			if err != nil {
				return nil, errors.Join(fmt.Errorf("refusing to overwrite existing artifact %q: %w", name, err), finish(false))
			}
		} else {
			installed = append(installed, name)
		}
	}
	return finish, nil
}

func extractObject(ctx context.Context, root *os.Root, name string, member *zip.File, record objectRecord) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	src, err := member.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	return errors.Join(copyVerified(dst, src, record), dst.Close())
}

func makeObjectDirs(root *os.Root, dir string) error {
	if dir == "." {
		return nil
	}
	if err := makeObjectDirs(root, filepath.Dir(dir)); err != nil {
		return err
	}
	if err := root.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := root.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("artifact directory %q is not a real directory", dir)
	}
	return nil
}

// Copy the immutable snapshot bytes into private staging before opening it with
// SQLite. The same staged image is used for validation and restore even if the
// Git checkout is updated concurrently.
func stageObjectDatabase(source, destination string) (string, func(), error) {
	same, err := sameFile(source, destination)
	if err != nil {
		return "", nil, err
	}
	if same {
		return "", nil, errors.New("the restoration source is the active database")
	}
	root, err := os.OpenRoot(filepath.Dir(source))
	if err != nil {
		return "", nil, err
	}
	defer root.Close()
	f, err := openObject(root, filepath.Base(source))
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	stage, err := os.MkdirTemp("", "skillvault-object-db-")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { _ = os.RemoveAll(stage) }
	path := filepath.Join(stage, "vault.db")
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	_, err = io.Copy(out, f)
	if err := errors.Join(err, out.Close()); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}
