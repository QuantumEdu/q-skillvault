package gitbackup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/quantum-6/skillvault/internal/app"
)

func mergeRelated(ctx context.Context, tx *sql.Tx) error {
	if err := remapRoutingEntries(ctx, tx); err != nil {
		return err
	}
	// Series positions and history versions are numbered independently on
	// each machine. Keep free positions and append colliding incoming rows.
	for _, query := range []string{
		`WITH incoming_slots AS (
			SELECT s.*, EXISTS (SELECT 1 FROM main.series_entries l
				WHERE l.series_id = s.series_id AND l.step_num = s.step_num) AS collision,
				max(s.step_num) OVER (PARTITION BY s.series_id) AS remote_max
			FROM incoming.series_entries s
			WHERE NOT EXISTS (SELECT 1 FROM main.series_entries l
				WHERE l.series_id = s.series_id AND l.entry_id = s.entry_id)
		), numbered AS (
			SELECT *, max(remote_max, COALESCE((
				SELECT max(l.step_num) FROM main.series_entries l WHERE l.series_id = s.series_id
			), 0)) + row_number() OVER (PARTITION BY series_id ORDER BY step_num, entry_id) AS new_step
			FROM incoming_slots s
		)
		INSERT INTO main.series_entries(series_id, entry_id, step_num, order_index, label, required, notes, active)
		SELECT series_id, entry_id, CASE WHEN collision THEN new_step ELSE step_num END,
			CASE WHEN collision THEN new_step ELSE order_index END, label, required, notes, active FROM numbered`,
		`WITH incoming_versions AS (
			SELECT v.*, EXISTS (SELECT 1 FROM main.entry_versions l
				WHERE l.entry_id = v.entry_id AND l.version_number = v.version_number) AS collision,
				max(v.version_number) OVER (PARTITION BY v.entry_id) AS remote_max
			FROM incoming.entry_versions v
			WHERE NOT EXISTS (SELECT 1 FROM main.entry_versions l WHERE l.version_id = v.version_id)
		), numbered AS (
			SELECT *, max(remote_max, COALESCE((
				SELECT max(l.version_number) FROM main.entry_versions l WHERE l.entry_id = v.entry_id
			), 0)) + row_number() OVER (PARTITION BY entry_id ORDER BY version_number, version_id) AS new_version
			FROM incoming_versions v
		)
		INSERT INTO main.entry_versions(version_id, entry_id, version_number, title, summary, body_optional, saved_at)
		SELECT version_id, entry_id, CASE WHEN collision THEN new_version ELSE version_number END,
			title, summary, body_optional, saved_at FROM numbered`,
	} {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("merge series membership or entry history: %w", err)
		}
	}
	if err := mergeWorkflowSteps(ctx, tx); err != nil {
		return err
	}
	for _, table := range []string{"runs", "run_steps"} {
		if err := mergeRuns(ctx, tx, table); err != nil {
			return fmt.Errorf("merge %s: %w", table, err)
		}
	}
	return nil
}

func remapRoutingEntries(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT r.slug, r.id
		FROM incoming.workflows r JOIN main.workflows l ON l.id = r.id
		WHERE r.slug != '' AND r.slug IS NOT l.slug
			AND NOT EXISTS (SELECT 1 FROM incoming.workflows w WHERE w.id = r.slug)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	workflows := map[string]string{}
	for rows.Next() {
		var slug, id string
		if err := rows.Scan(&slug, &id); err != nil {
			return err
		}
		workflows[slug] = id
	}
	if err := rows.Err(); err != nil || len(workflows) == 0 {
		return err
	}
	routes, err := tx.QueryContext(ctx, `SELECT e.id, e.body_optional FROM main.entries e
		JOIN incoming_winners w ON w.table_name = 'entries' AND w.id = e.id
		WHERE e.type = 'routing' AND e.body_optional != ''`)
	if err != nil {
		return err
	}
	defer routes.Close()
	updates := map[string]string{}
	for routes.Next() {
		var id, body string
		if err := routes.Scan(&id, &body); err != nil {
			return err
		}
		if remapped := app.RemapRouteTargets(body, workflows, nil); remapped != body {
			updates[id] = remapped
		}
	}
	if err := routes.Err(); err != nil {
		return err
	}
	for id, body := range updates {
		if _, err := tx.ExecContext(ctx, "UPDATE main.entries SET body_optional = ? WHERE id = ?", body, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM main.entry_embeddings WHERE entry_id = ?", id); err != nil {
			return err
		}
	}
	return nil
}

func mergeWorkflowSteps(ctx context.Context, tx *sql.Tx) error {
	// SQLite allocates workflow step IDs per device. Match logical positions
	// and remap incoming run references to the corresponding local IDs.
	for _, query := range []string{
		`CREATE TEMP TABLE step_map AS
		WITH local_steps AS (
			SELECT id, workflow_id, entry_id, step_num, order_index,
				row_number() OVER (PARTITION BY workflow_id, entry_id, step_num, order_index ORDER BY id) AS position
			FROM main.workflow_steps
		), remote_steps AS (
			SELECT id, workflow_id, entry_id, step_num, order_index,
				row_number() OVER (PARTITION BY workflow_id, entry_id, step_num, order_index ORDER BY id) AS position
			FROM incoming.workflow_steps
		)
		SELECT r.id AS remote_id, l.id AS local_id FROM remote_steps r
		LEFT JOIN local_steps l ON l.workflow_id IS r.workflow_id AND l.entry_id IS r.entry_id
			AND l.step_num IS r.step_num AND l.order_index IS r.order_index AND l.position = r.position`,
		`CREATE UNIQUE INDEX step_map_remote_id ON step_map(remote_id)`,
		`WITH new_steps AS MATERIALIZED (
			SELECT remote_id, row_number() OVER (ORDER BY remote_id) AS n FROM step_map WHERE local_id IS NULL
		)
		UPDATE step_map SET local_id =
			max(COALESCE((SELECT max(id) FROM main.workflow_steps), 0),
				COALESCE((SELECT seq FROM main.sqlite_sequence WHERE name = 'workflow_steps'), 0)) + new_steps.n
			FROM new_steps WHERE step_map.remote_id = new_steps.remote_id`,
		`INSERT INTO main.workflow_steps(id, workflow_id, entry_id, step_num, order_index, role, content,
			title, instruction, required, expected_output, label, entry_slug)
		SELECT m.local_id, s.workflow_id, s.entry_id, s.step_num, s.order_index, s.role, s.content,
			s.title, s.instruction, s.required, s.expected_output, s.label,
			COALESCE((SELECT l.slug FROM incoming.entries r JOIN main.entries l ON l.id = r.id
				WHERE r.slug = s.entry_slug AND r.slug != ''
				AND NOT EXISTS (SELECT 1 FROM incoming.entries other WHERE other.slug = r.slug AND other.id != r.id)),
				s.entry_slug)
		FROM incoming.workflow_steps s JOIN step_map m ON m.remote_id = s.id
		WHERE true
		ON CONFLICT(id) DO UPDATE SET role = excluded.role, content = excluded.content,
			title = excluded.title, instruction = excluded.instruction, required = excluded.required,
			expected_output = excluded.expected_output, label = excluded.label, entry_slug = excluded.entry_slug
		WHERE EXISTS (SELECT 1 FROM incoming_winners
			WHERE table_name = 'workflows' AND id = excluded.workflow_id
				OR table_name = 'entries' AND id = excluded.entry_id)`,
	} {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("merge workflow steps: %w", err)
		}
	}
	return nil
}

func mergeRuns(ctx context.Context, tx *sql.Tx, table string) error {
	type progress struct {
		at   string
		rank int
	}
	local := make(map[string]progress)
	var updates []string
	for _, schema := range []string{"main.", "incoming."} {
		// #nosec G202 -- table and schema are literals chosen by mergeRelated.
		rows, err := tx.QueryContext(ctx, `SELECT id, COALESCE(CAST(finished_at AS TEXT),
			CAST(started_at AS TEXT), ''), CASE status WHEN 'pending' THEN 0 WHEN 'running' THEN 1 ELSE 2 END
			FROM `+schema+table)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			var value progress
			if err := rows.Scan(&id, &value.at, &value.rank); err != nil {
				if closeErr := rows.Close(); err != nil {
					err = errors.Join(err, closeErr)
				}
				return err
			}
			if schema == "main." {
				local[id] = value
			} else if current, ok := local[id]; !ok || value.rank > current.rank ||
				(value.rank == current.rank && timestamp(value.at).After(timestamp(current.at))) {
				updates = append(updates, id)
			}
		}
		if err := rows.Err(); err != nil {
			if closeErr := rows.Close(); err != nil {
				err = errors.Join(err, closeErr)
			}
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	query := `INSERT INTO main.runs(id, workflow_id, input, output, status, started_at, finished_at)
		SELECT id, workflow_id, input, output, status, started_at, finished_at FROM incoming.runs WHERE id = ?`
	if table == "run_steps" {
		query = `INSERT INTO main.run_steps(id, run_id, step_id, entry_id, input, output, status, started_at, finished_at)
			SELECT r.id, r.run_id, m.local_id, r.entry_id, r.input, r.output, r.status, r.started_at, r.finished_at
			FROM incoming.run_steps r LEFT JOIN step_map m ON m.remote_id = r.step_id WHERE r.id = ?`
	}
	query += ` ON CONFLICT(id) DO UPDATE SET output = excluded.output, status = excluded.status,
		finished_at = excluded.finished_at`
	for _, id := range updates {
		if _, err := tx.ExecContext(ctx, query, id); err != nil {
			return err
		}
	}
	return nil
}
