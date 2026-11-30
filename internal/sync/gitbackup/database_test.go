package gitbackup

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/quantum-6/skillvault/internal/app"
	"github.com/quantum-6/skillvault/internal/db"
)

func openTestVault(t *testing.T, path string) *sql.DB {
	t.Helper()
	conn, err := openDatabase(path, "rwc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	execTestSQL(t, conn, "PRAGMA journal_mode=WAL")
	if err := db.RunMigrations(conn); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestMergedRouteResolvesWorkflowAfterSlugCollision(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	localPath, remotePath := filepath.Join(dir, "local.db"), filepath.Join(dir, "remote.db")
	local, remote := openTestVault(t, localPath), openTestVault(t, remotePath)
	execTestSQL(t, local, `INSERT INTO workflows (id,name,slug) VALUES ('local-flow','Local','onboarding')`)
	execTestSQL(t, local, `INSERT INTO workflows (id,name,slug) VALUES ('local-year','Local numeric','2026')`)
	execTestSQL(t, remote, `
		INSERT INTO workflows (id,name,slug) VALUES ('remote-flow','Remote','onboarding'),('remote-year','Remote numeric','2026');
		INSERT INTO entries (id,title,slug,type,summary,body_optional)
		VALUES ('route','Recruitment','recruitment','routing','Recruitment route','# Routes for the team
recruitment:
  workflow: onboarding # imported workflow
  owner: talent
training:
  skill: training-guide
  owner: learning
annual:
  workflow: &annual-year 2026
training-year:
  skill: *annual-year
forwarding: &shared
  <<: {workflow: 2026, owner: operations}
delegation: *shared
templates:
  destination: &year 2026
  key: &target-key workflow
  extra: &inherited-scenarios
    inventory:
      workflow: 2026
archiving:
  ? *target-key
  : *year
<<: *inherited-scenarios');`)
	if _, err := mergeWithRemote(ctx, localPath, remotePath, false); err != nil {
		t.Fatal(err)
	}
	local.SetMaxOpenConns(0)
	store := db.NewStore(local)
	service := app.NewEntryService(store.Entries, store.Projects, store.Artifacts)
	service.SetWorkflowStore(store.Workflows)
	skill, err := service.RouteScenario(ctx, "training-year")
	if err != nil || skill == nil || skill.Type != app.RouteTypeSkill || skill.Target != "2026" {
		t.Fatalf("shared anchor changed the skill destination: %+v (%v)", skill, err)
	}
	for scenario, workflowID := range map[string]string{
		"recruitment": "remote-flow", "annual": "remote-year", "forwarding": "remote-year",
		"delegation": "remote-year", "archiving": "remote-year", "inventory": "remote-year",
	} {
		result, err := service.RouteScenario(ctx, scenario)
		if err != nil {
			t.Fatalf("route %s: %v", scenario, err)
		}
		if result.Workflow == nil || result.Workflow.ID != workflowID {
			t.Fatalf("route %s resolved to %+v, want %s", scenario, result, workflowID)
		}
	}
	body := vaultValue(t, localPath, "SELECT body_optional FROM entries WHERE id='route'")
	for _, annotation := range []string{"# Routes for the team", "# imported workflow", "owner: talent", "owner: learning", "skill: training-guide"} {
		if !strings.Contains(body, annotation) {
			t.Fatalf("remapped routing YAML is missing %q: %s", annotation, body)
		}
	}
}

func TestMergeKeepsEmbeddingsOnlyForMatchingText(t *testing.T) {
	dir := t.TempDir()
	localPath, remotePath := filepath.Join(dir, "local.db"), filepath.Join(dir, "remote.db")
	local, remote := openTestVault(t, localPath), openTestVault(t, remotePath)
	execTestSQL(t, local, `
		INSERT INTO entries (id,title,slug,type,updated_at) VALUES
			('keep','Same','keep','skill','2026-01-01'),
			('drop','Old','drop','skill','2026-01-01'),
			('fill','Same','fill','skill','2026-01-01');
		INSERT INTO entry_embeddings (entry_id,embedding,dims) VALUES ('keep',X'01',1),('drop',X'02',1);`)
	execTestSQL(t, remote, `
		INSERT INTO entries (id,title,slug,type,updated_at) VALUES
			('keep','Same','keep','skill','2026-01-02'),
			('drop','New','drop','skill','2026-01-02'),
			('fill','Same','fill','skill','2026-01-01');
		INSERT INTO entry_embeddings (entry_id,embedding,dims) VALUES ('fill',X'03',1);`)
	if _, err := mergeWithRemote(t.Context(), localPath, remotePath, false); err != nil {
		t.Fatal(err)
	}
	got := vaultValue(t, localPath, "SELECT group_concat(entry_id || ':' || hex(embedding), ',' ORDER BY entry_id) FROM entry_embeddings")
	if got != "fill:03,keep:01" {
		t.Fatalf("merged vectors: %s", got)
	}
}

func execTestSQL(t *testing.T, conn *sql.DB, query string) {
	t.Helper()
	if _, err := conn.Exec(query); err != nil {
		t.Fatal(err)
	}
}

func vaultValue(t *testing.T, path, query string) string {
	t.Helper()
	conn, err := openDatabase(path, "ro")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var value string
	if err := conn.QueryRow(query).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestMergeAndRestore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	localPath := filepath.Join(dir, "local #1.db")
	remotePath := filepath.Join(dir, "remote?.db")
	// Question marks are legal on Unix only.
	if os.PathSeparator == '\\' {
		remotePath = filepath.Join(dir, "remote #2.db")
	}
	local := openTestVault(t, localPath)
	remote := openTestVault(t, remotePath)
	execTestSQL(t, local, `
		INSERT INTO projects (id,name,slug,updated_at) VALUES ('p','Local','project','2026-01-01 10:00:00');
		INSERT INTO entries (id,title,slug,type,project_id,updated_at) VALUES
		('common','Local','alpha','skill','p','2026-01-01 10:00:00'),
		('local','Local Only','one','skill','p','2026-01-01 10:00:00');
		INSERT INTO entry_tags VALUES ('common', 'local-label');
		INSERT INTO series (id,name) VALUES ('series','Steps');
		INSERT INTO series_entries (series_id,entry_id,step_num) VALUES ('series','common',1);
		INSERT INTO workflows (id,name,slug) VALUES ('local-flow','Local workflow','local-flow');
		INSERT INTO workflow_steps (id,workflow_id,title) VALUES (1,'local-flow','Local step');
		INSERT INTO entry_versions (version_id,entry_id,version_number) VALUES ('local-version','common',1);`)
	execTestSQL(t, remote, `
		INSERT INTO projects (id,name,slug,updated_at) VALUES ('p','Remote','changed','2026-01-01T05:00:00.1-05:00');
		INSERT INTO entries (id,title,slug,type,project_id,updated_at,topic_key) VALUES
		('common','Remote Wins','changed','skill','p','2026-01-01T10:00:00.12Z','example'),
		('remote','Remote Only','one','skill','p','2026-01-01 10:00:00','other'),
		('local','Remote Older','one','skill','p','2026-01-01T05:59:59.82-04:00','old');
		UPDATE entries SET name=title;
		INSERT INTO entry_tags (entry_id, tag) VALUES ('common','synced');
		INSERT INTO entry_links (from_entry_id, to_entry_id, relation_type) VALUES ('common','remote','references');
		INSERT INTO series (id,name) VALUES ('series','Steps');
		INSERT INTO series_entries (series_id,entry_id,step_num) VALUES ('series','remote',1);
		INSERT INTO workflows (id,name,slug) VALUES ('remote-flow','Remote workflow','remote-flow');
		INSERT INTO workflow_steps (id,workflow_id,title,entry_slug) VALUES (1,'remote-flow','Remote step','changed');
		INSERT INTO runs (id,workflow_id,status) VALUES ('remote-run','remote-flow','completed');
		INSERT INTO run_steps (id,run_id,step_id,entry_id,status) VALUES ('remote-run-step','remote-run',1,'common','completed');
		INSERT INTO artifacts (id,title,slug,type,source_entry_id,tags_json)
			VALUES ('artifact','Artifact','artifact','markdown','remote','["tag"]');
		INSERT INTO entry_versions (version_id,entry_id,version_number) VALUES ('remote-version','common',1);`)

	output := filepath.Join(dir, "unified.db")
	result, err := unify(ctx, localPath, remotePath, output)
	if err != nil || result.added != 1 || result.updated != 1 {
		t.Fatalf("unify: %+v, %v", result, err)
	}
	if got := vaultValue(t, output, "SELECT title||':'||slug||':'||topic_key FROM entries WHERE id='common'"); got != "Remote Wins:alpha:example" {
		t.Fatalf("remote winner: %s", got)
	}
	if got := vaultValue(t, output, "SELECT name||':'||slug FROM projects WHERE id='p'"); got != "Remote:project" {
		t.Fatalf("project winner: %s", got)
	}
	if got := vaultValue(t, output, "SELECT slug FROM entries WHERE id='remote'"); !strings.HasPrefix(got, "one-import-") {
		t.Fatalf("collision slug: %s", got)
	}
	for query, want := range map[string]string{
		"SELECT count(*) FROM entries":                                                               "3",
		"SELECT count(*) FROM entry_links":                                                           "1",
		"SELECT count(*) FROM entry_tags":                                                            "2",
		"SELECT count(*) FROM entries_fts WHERE entries_fts MATCH 'Remote'":                          "2",
		"SELECT count(*) FROM entries WHERE id='local' AND project_id IS NOT NULL":                   "1",
		"SELECT title FROM entries WHERE id='local'":                                                 "Local Only",
		"SELECT count(*) FROM entries_fts WHERE entries_fts MATCH 'synced'":                          "1",
		"SELECT step_num FROM series_entries WHERE entry_id='remote'":                                "2",
		"SELECT version_number FROM entry_versions WHERE version_id='remote-version'":                "2",
		"SELECT tags_json FROM artifacts WHERE id='artifact'":                                        `["tag"]`,
		"SELECT w.title||':'||w.entry_slug FROM run_steps r JOIN workflow_steps w ON r.step_id=w.id": "Remote step:alpha",
	} {
		if got := vaultValue(t, output, query); got != want {
			t.Fatalf("%s returned %s, want %s", query, got, want)
		}
	}
	if got := vaultValue(t, localPath, "SELECT title FROM entries WHERE id='common'"); got != "Local" {
		t.Fatalf("unify changed the active DB: %s", got)
	}
	result, err = mergeWithRemote(ctx, localPath, remotePath, true)
	if err != nil || result.backup == "" {
		t.Fatalf("merge active: %+v, %v", result, err)
	}
	if got := vaultValue(t, result.backup, "SELECT title FROM entries WHERE id='common'"); got != "Local" {
		t.Fatalf("pre-merge backup: %s", got)
	}
	backup, err := restore(ctx, localPath, result.backup)
	if err != nil || backup == "" {
		t.Fatalf("restore: %s, %v", backup, err)
	}
	var current string
	if err := local.QueryRow("SELECT title FROM entries WHERE id='common'").Scan(&current); err != nil || current != "Local" {
		t.Fatalf("open connection after restore: %s, %v", current, err)
	}
	if got := vaultValue(t, backup, "SELECT title FROM entries WHERE id='common'"); got != "Remote Wins" {
		t.Fatalf("pre-apply backup: %s", got)
	}

	t.Run("invalid source leaves vault intact", func(t *testing.T) {
		invalid := filepath.Join(dir, "invalid.db")
		if err := os.WriteFile(invalid, []byte("not a database"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := restore(ctx, localPath, invalid); err == nil {
			t.Fatal("expected invalid backup to fail")
		}
		if got := vaultValue(t, localPath, "SELECT title FROM entries WHERE id='common'"); got != "Local" {
			t.Fatalf("failed restore changed the active DB: %s", got)
		}
	})
}
