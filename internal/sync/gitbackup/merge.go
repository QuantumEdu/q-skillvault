package gitbackup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/quantum-6/skillvault/internal/db"
)

type mergeResult struct {
	added, updated int
	backup         string
}

// These are the fields used by the vector service to embed entry text.
const sameEmbeddingText = `COALESCE(l.title, '') = COALESCE(r.title, '')
	AND COALESCE(l.summary, '') = COALESCE(r.summary, '')
	AND COALESCE(l.body_optional, '') = COALESCE(r.body_optional, '')`

func unify(ctx context.Context, local, remote, output string) (mergeResult, error) {
	for _, source := range []string{local, remote} {
		same, err := sameFile(source, output)
		if err != nil {
			return mergeResult{}, err
		}
		if same {
			return mergeResult{}, errors.New("the merge output must differ from both source databases")
		}
	}
	stage, err := os.MkdirTemp(filepath.Dir(output), ".skillvault-unify-")
	if err != nil {
		return mergeResult{}, err
	}
	defer os.RemoveAll(stage)
	working := filepath.Join(stage, "vault.db")
	if err := snapshot(ctx, local, working); err != nil {
		return mergeResult{}, err
	}
	result, err := mergeWithRemote(ctx, working, remote, false)
	if err != nil {
		return result, err
	}
	if err := checkDatabase(ctx, working); err != nil {
		return result, err
	}
	return result, publishDatabase(working, output)
}

func mergeWithRemote(ctx context.Context, local, remote string, backUp bool) (mergeResult, error) {
	same, err := sameFile(local, remote)
	if err != nil {
		return mergeResult{}, err
	}
	if same {
		return mergeResult{}, errors.New("active and repository databases must be different files")
	}
	stage, err := os.MkdirTemp("", "skillvault-merge-")
	if err != nil {
		return mergeResult{}, err
	}
	defer os.RemoveAll(stage)
	incoming := filepath.Join(stage, "incoming.db")
	if err := snapshot(ctx, remote, incoming); err != nil {
		return mergeResult{}, err
	}
	if err := migrateDatabase(incoming); err != nil {
		return mergeResult{}, fmt.Errorf("migrate repository snapshot: %w", err)
	}
	if err := checkDatabase(ctx, local); err != nil {
		return mergeResult{}, err
	}
	localVersion, err := databaseVersion(ctx, local)
	if err != nil {
		return mergeResult{}, err
	}
	incomingVersion, err := databaseVersion(ctx, incoming)
	if err != nil {
		return mergeResult{}, err
	}
	if localVersion > incomingVersion {
		return mergeResult{}, fmt.Errorf("local vault schema %d requires a newer SkillVault", localVersion)
	}
	var oldSchemaBackup string
	if backUp && localVersion < incomingVersion {
		oldSchemaBackup, err = makeBackup(ctx, local)
		if err != nil {
			return mergeResult{}, fmt.Errorf("back up vault before schema migration: %w", err)
		}
	}
	if err := migrateDatabase(local); err != nil {
		return mergeResult{backup: oldSchemaBackup}, fmt.Errorf("migrate active database: %w", err)
	}
	result, err := mergeDatabases(ctx, local, incoming, backUp && oldSchemaBackup == "")
	if oldSchemaBackup != "" {
		result.backup = oldSchemaBackup
	}
	return result, err
}

// Sync uses this transaction directly against the active database so updates
// made by other vault clients are coordinated by SQLite, including WAL mode.
func mergeDatabases(ctx context.Context, local, incoming string, backUp bool) (mergeResult, error) {
	result := mergeResult{}
	database, err := openDatabase(local, "rw")
	if err != nil {
		return result, err
	}
	defer database.Close()
	conn, err := database.Conn(ctx)
	if err != nil {
		return result, err
	}
	defer conn.Close()
	uri, err := dbURI(incoming, "ro")
	if err != nil {
		return result, err
	}
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS incoming", uri); err != nil {
		return result, err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	var localVersion, remoteVersion int
	err = tx.QueryRowContext(ctx, `SELECT
		(SELECT max(version) FROM main.schema_migrations),
		(SELECT max(version) FROM incoming.schema_migrations)`).Scan(&localVersion, &remoteVersion)
	if err != nil {
		return result, err
	}
	if localVersion != remoteVersion {
		return result, fmt.Errorf("incompatible vault schemas: local %d, repository %d", localVersion, remoteVersion)
	}
	if backUp {
		result.backup, err = makeBackup(ctx, local)
		if err != nil {
			return result, fmt.Errorf("create pre-apply backup: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "CREATE TEMP TABLE incoming_winners (table_name TEXT, id TEXT, PRIMARY KEY (table_name, id))"); err != nil {
		return result, err
	}
	for _, table := range []string{"projects", "entries", "series", "workflows", "artifacts"} {
		added, updated, err := mergeRecords(ctx, tx, table)
		if err != nil {
			return result, err
		}
		if table == "entries" {
			result.added, result.updated = added, updated
		}
	}
	for _, statement := range []string{
		"INSERT OR IGNORE INTO main.tags(id, name, slug) SELECT id, name, slug FROM incoming.tags",
		`INSERT OR IGNORE INTO main.entry_tags(entry_id, tag)
			SELECT entry_id, tag FROM incoming.entry_tags
			WHERE entry_id IN (SELECT id FROM main.entries)`,
		`INSERT OR IGNORE INTO main.entry_links(from_entry_id, to_entry_id, relation_type, label, active, created_at)
			SELECT from_entry_id, to_entry_id, relation_type, label, active, created_at FROM incoming.entry_links
			WHERE from_entry_id IN (SELECT id FROM main.entries) AND to_entry_id IN (SELECT id FROM main.entries)`,
		`UPDATE main.entries SET tags_denorm = COALESCE((
		SELECT group_concat(tag, ' ') FROM (
				SELECT tag FROM main.entry_tags WHERE entry_id = entries.id ORDER BY tag
			)
		), '') WHERE EXISTS (SELECT 1 FROM main.entry_tags WHERE entry_id = entries.id)`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return result, err
		}
	}
	if err := mergeRelated(ctx, tx); err != nil {
		return result, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO main.entry_embeddings(entry_id, embedding, dims, model, updated_at)
		SELECT b.entry_id, b.embedding, b.dims, b.model, b.updated_at FROM incoming.entry_embeddings b
		JOIN incoming.entries r ON r.id = b.entry_id JOIN main.entries l ON l.id = b.entry_id
		WHERE `+sameEmbeddingText+`
		ON CONFLICT(entry_id) DO UPDATE SET
			embedding=excluded.embedding, dims=excluded.dims, model=excluded.model, updated_at=excluded.updated_at
		WHERE EXISTS (SELECT 1 FROM incoming_winners WHERE table_name = 'entries' AND id = excluded.entry_id)`); err != nil {
		return result, err
	}
	if err := db.RebuildFTSInTransaction(ctx, tx); err != nil {
		return result, err
	}
	return result, tx.Commit()
}

type recordRef struct {
	id, slug, updatedAt string
}

func mergeRecords(ctx context.Context, conn *sql.Tx, table string) (added, updated int, err error) {
	// Callers supply literal table names. Columns are quoted from the local schema.
	local, err := readRefs(ctx, conn, "main."+table)
	if err != nil {
		return 0, 0, err
	}
	incoming, err := readRefs(ctx, conn, "incoming."+table)
	if err != nil {
		return 0, 0, err
	}
	columns, err := tableColumns(ctx, conn, "main."+table)
	if err != nil {
		return 0, 0, err
	}
	var targets, values, assignments []string
	for _, column := range columns {
		quoted := identifier(column)
		targets = append(targets, quoted)
		switch column {
		case "slug":
			values = append(values, "?")
		case "project_id":
			values = append(values, "CASE WHEN project_id IN (SELECT id FROM main.projects) THEN project_id END")
		case "source_entry_id":
			values = append(values, "CASE WHEN source_entry_id IN (SELECT id FROM main.entries) THEN source_entry_id END")
		default:
			values = append(values, quoted)
		}
		if column != "id" && column != "slug" && column != "created_at" {
			assignments = append(assignments, quoted+"=excluded."+quoted)
		}
	}
	// table is a literal from mergeDatabases and columns come from PRAGMA
	// table_info, quoted above. Values remain bound parameters.
	statement := "INSERT INTO main." + table + "(" + strings.Join(targets, ",") + ") SELECT " + // #nosec G202 -- identifiers are internal and quoted
		strings.Join(values, ",") + " FROM incoming." + table + " WHERE id=? ON CONFLICT(id) DO UPDATE SET " +
		strings.Join(assignments, ",")
	localByID := make(map[string]recordRef, len(local))
	usedSlugs := make(map[string]bool)
	for _, row := range local {
		localByID[row.id] = row
		usedSlugs[row.slug] = row.slug != ""
	}
	for _, row := range incoming {
		slug := row.slug
		if existing, ok := localByID[row.id]; ok {
			if !timestamp(row.updatedAt).After(timestamp(existing.updatedAt)) {
				continue
			}
			slug = existing.slug
			updated++
		} else {
			if usedSlugs[slug] {
				hash := sha256.Sum256([]byte(row.id))
				base := fmt.Sprintf("%s-import-%x", slug, hash[:3])
				slug = base
				for n := 2; usedSlugs[slug]; n++ {
					slug = fmt.Sprintf("%s-%d", base, n)
				}
			}
			usedSlugs[slug] = slug != ""
			added++
		}
		var insertedSlug any = slug
		if slug == "" {
			// Preserve NULL versus empty on new entries whose legacy slug is absent.
			// Projects use the empty string because their slug column is NOT NULL.
			if table == "entries" {
				insertedSlug = nil
			}
		}
		if table == "entries" {
			if _, err := conn.ExecContext(ctx, `DELETE FROM main.entry_embeddings WHERE entry_id = ?
				AND EXISTS (SELECT 1 FROM main.entries l JOIN incoming.entries r USING (id)
					WHERE l.id = ? AND NOT (`+sameEmbeddingText+`))`, row.id, row.id); err != nil {
				return 0, 0, err
			}
		}
		if _, err := conn.ExecContext(ctx, statement, insertedSlug, row.id); err != nil {
			return 0, 0, fmt.Errorf("merge %s: %w", table, err)
		}
		if _, err := conn.ExecContext(ctx, "INSERT INTO incoming_winners VALUES (?, ?)", table, row.id); err != nil {
			return 0, 0, err
		}
	}
	return added, updated, nil
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readRefs(ctx context.Context, conn queryer, table string) ([]recordRef, error) {
	rows, err := conn.QueryContext(ctx, "SELECT id, COALESCE(slug,''), COALESCE(CAST(updated_at AS TEXT),'') FROM "+table+" ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var refs []recordRef
	for rows.Next() {
		var row recordRef
		if err := rows.Scan(&row.id, &row.slug, &row.updatedAt); err != nil {
			return nil, err
		}
		refs = append(refs, row)
	}
	return refs, rows.Err()
}

func tableColumns(ctx context.Context, conn queryer, table string) ([]string, error) {
	rows, err := conn.QueryContext(ctx, "SELECT * FROM "+table+" LIMIT 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return rows.Columns()
}

func identifier(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `""`) + `"`
}
