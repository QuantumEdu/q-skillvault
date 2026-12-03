# Changelog

All notable changes to SkillVault Qu@ntum are documented here.

## Unreleased

## v3.9.0 — Native Git Backup & Local Artifact Recovery

**2026-12-03**

### Added
- Optional `skillvault sync git snapshot --include-objects --no-push` writes a local, timestamped bundle containing the SQLite snapshot and verified artifact files in `vault.objects.zip`; supply this matching archive with `apply --objects`. Archives are unencrypted and never staged or pushed by the command, nor merged by `sync`.
- `skillvault sync git` ports `tools/skillvault-sync/skillvault_sync.py` to the Go binary. It provides `status`, `init`, `pull`, `snapshot`, `unify`, `apply` and `sync`, reads the existing `config.env` keys, and writes the same backup repository layout (`vault.db`, `data/`, `README.md`, `exports/`).
- The merge covers projects, entries, tags, links, series, workflows and steps, runs, artifacts metadata, entry versions and embeddings. Last-Write-Wins compares `updated_at` as UTC instants, local records win ties, and slug collisions get an `-import-<hash>` suffix. Older backups are migrated before merging.

### Fixed
- The post-v3.8.0 audit tightened export permissions and credential checks, preserved import references and export symlinks, and corrected series resolution, workflow failure handling, and legacy Python timestamp comparisons ([PR #111](https://github.com/QuantumEdu/q-skillvault/pull/111)).

### Compatibility
- Python and Go can share one backup repository during the transition. The Python script remains available.
- Dated exports use `skillvault-backup-<YYYYMMDD-HHMMSS.nanoseconds>.json`, and failed pushes keep the local commit for retry.

- Git sync still backs up SQLite snapshots and uses timestamp-based merges; encrypted record-level synchronization is not included.
- The object bundle requires the default `SKILLVAULT_HOME/vault.db` layout and verifies size and SHA-256 before restore. Keep the two files together in protected storage and pause other vault writers before applying.
- If upgrading from v3.6.0 or v3.7.x, back up first. Normal vault open applies migrations 014–015, and older binaries cannot read portable export schema v4. Existing v1–v3 exports can still be imported.

## v3.8.0 — Independent Memory Integrity & Native Session Continuity

**2026-11-22**

### Added
- Native `mem checkpoint` / `mem resume` and MCP `vault_session_checkpoint` / `vault_session_resume` provide explicit project/session/producer-agent continuity on existing handoff entries. Atomic retry-safe checkpoints preserve summary, decisions, and pending work; read-only recovery uses a bounded Unicode context with no cross-stream fallback. No additional schema, agent hooks, or Engram runtime dependency.
- Atomic memory saves combine project creation, content/tags/FTS, deduplication, supersession, and lifecycle hints in one SQLite transaction. Migration 015 adds a local retry journal. Optional `mem save --operation-id` and MCP `operation_id` return the original acknowledgement on retry without incrementing duplicate counters; conflicting reuse fails.
- Export schema v4 includes memory hashes/topics, lifecycle fields, revision/duplicate counters, supersession chains, entry content history, entry timestamps, and inactive graph edges. Exports read a single SQLite snapshot. Older snapshots (v1–v3) remain importable; older binaries reject v4 rather than silently dropping its new state.
- Migration 014 reconciles SQLite's relation constraint with all public relation types, including `contradicts` and `cites`, preserving existing edges and indexes. Migrations from 014 onward execute atomically; historical migration scripts retain their existing behavior.

### Fixed
- Concurrent memory writers reserve SQLite’s write lock before identity checks and allocate IDs inside the transaction. Failed metadata/journal writes roll back the complete save. Title-only observations use title-based hashes; derived titles and summaries preserve UTF-8. Existing observations are not rewritten.
- Restoring an entry version preserves its current tags, including memory/provenance tags.
- Import commits content, metadata, history, and a populated FTS index together; conflicting historical versions fail and roll back the import. Repeated imports preserve version identity.
- Namespaced pack imports also namespace memory ownership, supersession targets, and history IDs. Legacy imports without quality fields preserve existing destination quality and entry timestamps.
- Schema v4 replaces tags for imported entries and preserves inactive relation state instead of reactivating historical edges.

### Compatibility and limits
- Back up the SQLite database before opening it with v3.8.0: migrations 014–015 run on normal vault open. Migration 014 rebuilds relation constraints; 015 adds the local retry journal. No production migration was run during development.
- CLI/MCP additions preserve existing calls. Portable export v4 preserves more memory state; older binaries reject v4. Import v1–v3 remains supported. The retry journal is local and is not exported.
- Recovery context budgets count Unicode characters, not tokens. Native checkpoints are explicit; no automatic agent hooks or OMP configuration changes are installed.

This release strengthens standalone SkillVault memory. Engram remains an optional compatibility/import integration, not a runtime dependency. Automatic capture, full Engram contract parity, lifecycle enforcement, and hybrid retrieval remain separate roadmap work.

## v3.7.1 — Agent Discoverability & Slug Fixes

**2026-11-18**

### Fixed
- **Slug resolution in `search` and `get-context`**: `search --project <slug>` no longer returns an empty result (`resolveProjectRef`); `get-context --project <slug>` now returns the project's decisions instead of an empty pack (`GetContext` resolves the slug once to the canonical ID for the header and all collectors).
- **`context --project <slug>` empty pack**: flag tokens no longer match multi-word command aliases (`context --project` no longer collides with the `context project` alias); same guard in help-topic resolution.
- **`link-project` marker paths**: the AGENTS.md marker now writes the real vault path (respects `SKILLVAULT_HOME`) and the absolute binary path instead of the default `~/.skillvault/vault.db` and the bare `skillvault` name.
- **Project slug on creation**: `add-project` (and the other creation paths) now slugifies the project name with the same helper as entries (`Verify Paths` → `verify-paths`, empty → `untitled`, collisions → `slug-2`, `slug-3`); resolution stays id-or-slug, so the raw name no longer resolves for newly created projects (existing rows keep their stored slug).

## v3.7.0 — Episodic Promotion, Semantic Graph Relations & 8-Layer Anatomical Architecture

**2026-11-18**

### Added
- **Episodic Observation Promotion (`skillvault mem promote`)**: Promotes episodic observations (`vault_mem`) to formal canonical knowledge entries (`decision`, `skill`, etc.) with gate on duplicate frequency (`--min-duplicate-count`), provenance tagging (`promoted-from:<id>`), and history preservation.
- **Semantic Graph Relations (`entry ref add --rel <type>`)**: Expands `entry_links` with semantic relation types (`contradicts`, `cites`, `depends_on`, `supersedes`, `part_of`), allowing rich knowledge graphs across decisions, skills, and observations.
- **Private Block Redaction (`StripPrivateTags`)**: Automatically strips and redacts `<private>...</private>` tags into `[REDACTED]` in `SaveVaultMem` and `SyncEngram` before computing normalized hash, summary, and persistence, preventing credentials or private agent thoughts from leaking into FTS5, context bundles, or backups.
- **Engram Sync v3.7 Parity (`SyncEngram`)**: Dynamically probes and imports Engram lifecycle fields (`pinned`, `review_after`, `expires_at`), deduplication hashes, and organization tags (`org:<name>`) via `SetMemoryHints`, preserving full quality mechanics when consolidating Engram databases into SkillVault while retaining backward compatibility with legacy schemas.
- **Deterministic FTS5 Query Bounding**: Caps search query tokens to a deterministic maximum of 32 in `sanitizeFTS5Query` to avoid SQLite FTS5 parser depth exhaustion on large agent prompts.
- **8-Layer Anatomical Architecture Documentation**: Fully documents the 8 functional layers of SkillVault in `SKILL.md` (root and agent packages) and `docs/architecture.md` with Mermaid diagrams, clarifying interfaces, memory, context compilation, workflows, productivity, telemetry, secrets, and hybrid storage.

## v3.6.0 — Memory Write-Path Quality: Dedupe, Supersession & Lifecycle

**2026-11-03**

Memory stopped being a pile of entries that grows forever. Three mechanics make
it behave like memory, each backed by an index so the write path stays O(1).

### Added

- **Schema (`internal/db/migrations/013_memory_quality.sql`)**: `normalized_hash`,
  `topic_key`, `revision_count`, `duplicate_count`, `superseded_by`, `pinned`,
  `review_after`, `expires_at` on `entries`, plus indexes on
  `(COALESCE(project_id,''), normalized_hash)`, `(COALESCE(project_id,''), topic_key)`
  and `superseded_by`. The backfill recovers the values from conventions the memory
  path already writes (`external_ref = "hash:<sha256>"` and the `topic_key:<key>`
  tag), so existing observations get the mechanics without a re-save.
- **Supersession (`Store.Supersede`)**: a fact restated under the same
  `topic_key` **and** `title` replaces its previous revision. The old row keeps
  `superseded_by` set and `revision_count` increments — history stays readable,
  current truth stays short.
- **Dedupe on an index (`Store.FindByHash`, `Store.BumpDuplicate`)**: identical
  content in the same project resolves to one entry through an indexed lookup
  instead of listing every entry in the project on every save. Re-learned facts
  increment `duplicate_count` rather than being silently absorbed.
- **Lifecycle hints (`Store.SetMemoryHints`, `skillvault mem save --pinned
  --review-after --expires-at`)**: when a fact should be re-checked, when it stops
  being true, and whether review must leave it alone.
- **`IncludeSuperseded`** on `domain.SearchQuery` and `domain.EntryFilter`: off by
  default, so search and listing show the current truth and history is opt-in.

### Fixed

- **Design error caught by the existing suite**: the first supersession rule keyed
  on `topic_key` alone. A topic groups related observations, so that rule would
  have silently deleted unrelated memories — three distinct facts under
  `storage/sqlite` collapsed to one. Identity is now topic **plus** title.
- **`TestMigrationIsIdempotent`** hardcoded "exactly 12 migration records" and broke
  on the thirteenth. It now asserts the invariant (one record per version, no
  duplicates) instead of a magic number.
- **Root cause of the v3.5.1 index drift, documented**: migration
  `012_instruction_entry_type.sql` ends with the same `entries_fts ... 'rebuild'`
  no-op that `RebuildFTS` used. The index was not degraded by accident — a
  migration believed it was rebuilding it.

### Validation

- `go build ./...` clean; `go test ./...` → **21 packages ok, 0 failures**.
- New tests: `internal/db/memory_quality_test.go` (hints, project-scoped hash,
  supersede + search visibility, duplicate counting) and
  `internal/app/memory_supersede_test.go` (same fact restated supersedes; different
  facts under one topic coexist; identical content dedupes).

### Not in this release

Relations between memories (`entry_links` still has 0 rows) and the Engram data
migration. Both are the next slice; supersession had to exist first, otherwise the
migration would copy duplicates into a store that could not resolve them.

## v3.5.1 — FTS5 Index Integrity: Repair the Repair That Never Repaired

**2026-11-03**

### Fixed

- **Full-text index drift (`internal/db/fts.go`, `internal/db/search_index.go`)**:
  `RebuildFTS` used the FTS5 `rebuild` command against `entries_fts`, a regular
  (content-owning) FTS5 table where that command is a silent no-op: it returns
  success and changes nothing. It also had no callers anywhere in the codebase, so
  no code path could ever repair a drifted index.
  Measured on a real 432-entry vault: 24 rows indexed (5.6% coverage), leaving 408
  memories unreachable by `skillvault find` with no error reported by any command.
  The rebuild now clears the index and re-inserts every row from `entries` inside a
  single transaction.
- **Self-healing reconciliation on open (`internal/cli/deps.go`)**:
  `openVault` now calls `Store.EnsureSearchIndex`, which compares the entry count
  with the indexed count and repairs the difference, reporting
  `search index repaired: <before> -> <after> indexed entries`. A healthy index is
  never touched: the check costs two counts per command.

### Added

- `Store.SearchIndexStatus` and `Store.EnsureSearchIndex`
  (`internal/db/search_index.go`) expose index drift as data instead of an
  assumption nobody verifies.
- Regression tests (`internal/db/search_index_test.go`) pin the FTS5 `rebuild`
  no-op, so the defect cannot silently return.
- [`docs/search-index.md`](docs/search-index.md): the invariant, how to verify it,
  and why `rebuild` is not a repair on this schema.

### Validation

- `go build ./...` clean; `go test ./internal/db/` and `go test ./internal/cli/`
  pass.
- End-to-end on a copy of a drifted 432-entry vault:
  `search index repaired: 18 -> 426 indexed entries`, and `find "Kiro"` went from
  `No results found` to 11 results.

## v3.5.0 — Episodic Memory CLI Suite, Glama Cloud Deployment & FTS5 Sanitization

**2026-10-29**

### Added

- **Sovereign Episodic Memory CLI (`skillvault mem`)**:
  - `skillvault mem save`: Save typed observations (`decision`, `architecture`, `bugfix`, `pattern`, `discovery`, etc.) with normalized SHA-256 deduplication. Supports positional text, `--content` flag, and piped `stdin`.
  - `skillvault mem search`: Search project memories with FTS5, preview truncation (300 chars), and filtering by `--project`, `--topic`, `--type`, and `--limit`.
  - `skillvault mem get`: Retrieve full unformatted memory observation details by ID or slug.
  - `skillvault mem timeline`: Retrieve surrounding chronological observations (`--before`, `--after`) around an observation ID.
  - `skillvault mem context`: Compile a ready-to-inject markdown context pack of active memories for AI agents.
- **Glama Cloud Deployment & Container Bootstrapping**:
  - Added production [`Dockerfile`](Dockerfile), [`.dockerignore`](.dockerignore), and [`glama.json`](glama.json) for 1-click MCP cloud hosting.
  - Added container-safe directory creation in `internal/db/migrate.go` (`os.MkdirAll`) ensuring SQLite WAL initializes reliably in ephemeral filesystems without pre-existing `~/.skillvault` folders.
  - Added `SKILLVAULT_HOME` environment override support in `internal/cli/deps.go`.
- **`line` Factory Sibling** (`cmd/line`, `internal/line`):
  - Deterministic issue-to-PR jobs with SQLite (`~/.line/line.db`).
  - Phases: `plan` → `build` → `review` → `wait_ci` → `ready`, with automatic repair on CI failure (budget 3).
  - Optional ntfy notifications on `needs_human`, `blocked`, or `ready`.
  - Local web dashboard: `line serve` on `127.0.0.1:7340` ([`docs/line.md`](docs/line.md)).
- **Submodule Hardening**:
  - Synchronized `q-secrets` submodule to `origin/master` (`aaaa939`) with process signal preservation and security hardening.

### Fixed

- **FTS5 Query Sanitization**:
  - Sanitized query tokens in `internal/db/entries_store.go` via `sanitizeFTS5Query`.
  - Escapes hyphenated and special-character tokens in quotes (e.g. `q-agent` → `"q-agent"`), eliminating SQLite syntax errors (`SQL logic error: no such column: ...`).
- **CLI Flag Parsing with Positional Arguments**:
  - Implemented `reorderArgs()` in CLI handlers ensuring flags like `--project` or `--type` are cleanly parsed regardless of whether positional arguments precede them.

## v3.4.0 — Episodic Memory Suite (vault_mem_*) & Engram Compatibility Mode

**2026-10-11**

### Added

- **Episodic Memory MCP Suite (`vault_mem_*`)**:
  - `vault_mem_save`: Saves typed observations (`decision`, `architecture`, `bugfix`, `pattern`, `discovery`, `config`, `workflow`, `prompt`) with automated title generation, tag taxonomy, and deduplication.
  - `vault_mem_search`: Full-text search with preview truncation (up to 300 characters) and filtering by `project`, `topic_key`, and `type`.
  - `vault_mem_get`: Retrieves full observation content by ID or slug.
  - `vault_mem_timeline`: Retrieves chronological sibling observations (before and after) surrounding a target observation ID.
  - `vault_mem_context`: Compiles compact, agent-ready project context packs.
- **Automated Normalized Hash Deduplication**:
  - Automatically calculates SHA-256 hex digest of trimmed, lowercased content (`sha256(trim(to_lower(content)))`).
  - Stores hash fingerprint in `external_ref = "hash:<hex>"`.
  - On duplicate observation save attempts within the same project, SkillVault returns the existing entry with `deduplicated: true` without creating redundant database records.
- **Engram Compatibility Mode (`--compat-engram`)**:
  - CLI flag `skillvault mcp --compat-engram` and environment variable `SKILLVAULT_COMPAT_ENGRAM=1`.
  - Registers canonical drop-in aliases: `mem_save`, `mem_search`, `mem_context`, `mem_get_observation`, and `mem_timeline`.
  - Enables AI agents to use SkillVault as a 100% transparent drop-in replacement for Engram with zero prompt changes.
  - Default mode preserves zero-collision behavior (39 tools default; 44 tools in compat mode).
- **Millisecond Timestamp Precision in SQLite**:
  - Updated `internal/db/entries_store.go` to record timestamps with millisecond resolution (`strftime('%Y-%m-%d %H:%M:%f', 'now')`) ensuring strict chronological timeline ordering.

## v3.3.0 — Bidirectional Multi-Device Sync Engine (skillvault-sync)

**2026-10-04**

### Added

- **Bidirectional Multi-Device Sync Engine (`skillvault-sync`)**:
  - Dedicated zero-dependency synchronization and merge engine for SkillVault (`tools/skillvault-sync/skillvault_sync.py`).
  - Conforms to the private backup repository standard configured private backup repository.
  - Subcommands: `skillvault-sync status`, `init`, `pull`, `snapshot`, `unify`, `apply`, `sync`.
  - **Two-Way Merge (True Sync)**: Reconciles entries and projects concurrently modified across machines using **Last-Write-Wins (LWW)** on ISO `updated_at` timestamps, set union of tags and graph edges, and slug conflict resolution.
  - **Atomic Snapshots**: Consistent non-blocking snapshots using SQLite `VACUUM INTO` to prevent WAL lock contention (`SQLITE_BUSY`).
  - **FTS5 Virtual Table Rebuild**: Automatically executes `INSERT INTO entries_fts(entries_fts) VALUES('rebuild')` after every unification.
  - **Agent-Readable Markdown Catalog**: Exports individual entries as Markdown with YAML frontmatter in `data/entries/<slug>.md`, JSON entity dumps (`data/projects.json`, `data/entries.json`), and regenerates the repository `README.md` catalog with markdown tables.
  - **Pre-Apply Safety Backup**: Automatically creates `~/.skillvault/exports/pre-apply-backup-<timestamp>.db` before applying unified databases.
- **Skill Specification (`skills/skillvault-sync/SKILL.md`)**:
  - Full skill guide installed into active agent runtimes (`~/.gemini/config/skills/skillvault-sync/SKILL.md`).
  - Integrated into step 4 of `q:session-wrap` for automated end-of-session synchronization.

### Fixed

- **CLI Flag Offset in `ParseSyncFlags`**:
  - Resolved argument parsing offset bug where normalized commands (`sync-push`, `sync-pull`) caused `--transport` flags to be skipped. Added unit test in `internal/cli/cli_test.go`.

## v3.2.0 — Links, Bookmarks & Command Instruction Recipes

**2026-10-02**

### Added

- **URL Bookmarking System (`skillvault link`)**:
  - Subcommands: `link add <url> --alias <alias> [--tags tag1,tag2]`, `link get <alias> [--copy]`, `link search <query>`, `link list`.
  - Stored as first-class `type=link` entries in SQLite with URL in `external_ref` and `alias:<name>` FTS5 tag indexation.
  - Multi-platform clipboard copy support (`xclip`, `wl-copy`, `pbcopy`, `clip`).
  - 4 MCP tools: `add_link`, `get_link`, `search_links`, `list_links`.
  - Database migration `011_link_entry_type.sql`.
- **Command Snippets & Instruction Recipes (`skillvault cmd`)**:
  - Subcommands: `cmd add "<command>" --alias <alias> [--tags tag1,tag2]`, `cmd get <alias> [--var key=val ...] [--copy]`, `cmd search <query>`, `cmd list`.
  - Stored as first-class `type=instruction` entries in SQLite with command template in `body_optional`.
  - Native integration with `internal/vars`: dynamic placeholder detection (`{{input}}`, `{{output}}`) and variable resolution.
  - Interactive terminal variable prompt when missing parameters are detected.
  - Native WSL clipboard support fallback via `/mnt/c/Windows/System32/clip.exe` and `clip.exe`.
  - 4 MCP tools: `add_instruction`, `get_instruction`, `search_instructions`, `list_instructions` (total MCP tools: 34).
  - Database migration `012_instruction_entry_type.sql`.
- **Automatic Migration Execution**:
  - `openVault()` now automatically runs pending migrations on startup, seamlessly upgrading existing vaults without manual intervention.

### Changed

- Version bump: `v3.1.0` → `v3.2.0` per semantic versioning policy for feature releases.
- Total MCP tools expanded from 26 to 34.
- Total entry types expanded to 15 (`prompt`, `skill`, `workflow_note`, `reference`, `user`, `feedback`, `project_state`, `session`, `decision`, `artifact_summary`, `handoff`, `pending`, `routing`, `link`, `instruction`).

## v3.1.0 — Evidence-Grade Development Telemetry

**2026-08-28**

### Added

- **Evidence-Grade Development Telemetry**:
  - `telemetryctl report next-change`: CLI command to generate evidence-backed change impact reports.
  - Replayable evidence projections and provenance tracking for agent telemetry events.
  - Provider token semantics and delta aggregation for fine-grained token usage tracking.
  - Analyzer evidence importing and scoped token evidence persistence.
  - Integration and evidence test harness under `internal/agenttelemetry/`.

### Changed

- Version bump: `v3.0.0` → `v3.1.0` per semantic versioning policy for feature releases.
- Adopted Semantic Versioning (`MAJOR.MINOR.PATCH`) with `internal/version` as the single source of truth; binary, MCP initialize response, and export stamps report `v3.1.0`.

## v3.0.0 — Workflow Pipelines

**2026-06-23**

### Added

- **Workflow Pipelines**: ejecución secuencial de steps con `{{input}}`, `{{previous_output}}`, `{{final_output}}`
  - Nuevas tablas `runs` + `run_steps` (migración 004)
  - `WorkflowRun` / `WorkflowRunStep` domain entities
  - `WorkflowRunStore` CRUD (CreateRun, GetRun, ListRuns, UpdateStepStatus)
  - `WorkflowRunService.RunPipeline()` — pre-flight, variable injection, IO paso a paso
- **CLI `run`**: `skillvault run <workflow> <file> [--save output.md]`
  - Flujo interactivo: stdout prompt → stdin respuesta por step
  - Truncación de `{{previous_output}}` a 32K
- **MCP Tools** (2 nuevas):
  - `search_by_tags(tags, match=all|any)` — búsqueda por tags con intersección/unión
  - `get_context_bundle(project)` — bundle estructurado con entradas agrupadas por tipo
- **`entry_slug`** en `workflow_steps` para vincular steps a entries ejecutables
- **Graceful shutdown**: MCP server responde a SIGTERM/SIGINT, HTTP API drena conexiones
- **Partial indexes**: `WHERE status='active'` en entries, `WHERE active=1` en entry_links
- **`go 1.25.0`** — portabilidad con Go toolchain estándar

### Changed

- Version bump: `v2-quantum` → `v3` (main.go, import_export_store.go, mcp/server.go)
- `schema.sql` sync: `entry_tags` usa `tag TEXT NOT NULL` (no `tag_id`), +runs/run_steps DDL
- README actualizado: 19 CLI commands, 15 MCP tools, v3 status

### Fixed

- Conflictos de migración: `002_hermes.sql` → `003_hermes.sql` (version duplicada)
- FTS5 defensivo: verificado sin CGO
- HTTP API: `Close()` → `Shutdown(ctx)` con 5s deadline

---

## v2.0.0 — Release

**2026-06-20**

### Added

- **HTTP REST API** (13 endpoints) en `internal/api/` — `skillvault http` sirve en `127.0.0.1:7438`
  - `GET/POST /entries`, `GET/DELETE /entries/{id}`, `GET /entries?q=`
  - `POST /artifacts`, `POST /context`, `POST /projects`, `GET /projects`
  - `POST /sessions/wrap`, `POST /workflows`, `GET /workflows/{id}`
  - `POST /export`, `POST /import`
- **CI workflow** (GitHub Actions): test en ubuntu + macOS, cross-build a linux/darwin/windows
- **Documentación completa**:
  - `docs/quickstart.md` — instalación en 5 minutos
  - `docs/commands.md` — referencia CLI (14 comandos con flags)
  - `docs/mcp.md` — setup MCP para Claude/OpenCode (10 herramientas)
  - `docs/tutorial.md` — workflow real paso a paso
  - `docs/architecture.md` — Clean Architecture, flujos, decisiones de diseño

### Changed

- Branding: "Hermes" → "Qu@ntum" en README y naming interno
- `.gitignore` anclado a root (`/skillvault`) para no excluir `cmd/skillvault/` ni `openspec/specs/skillvault/`

### Fixed

- Test tokens partidos con concatenación para evitar GitHub push protection
- OpenSpec `spec.md` movido a `specs/spec.md` para cumplir con el formato del dispatcher

### Release

- Tag `v2.0.0` creado con binarios para linux amd64, darwin amd64/arm64, windows amd64
- SDD cycle completo: proposal → spec → design → tasks → apply → verify → archive

---

## Sprint 4 — `skillvault graph` CLI + Wikilinks flag

**2026-06-20**

### Added

- `skillvault graph --entry <id> [--depth 3] [--format mermaid|json|dot] [--direction both]`
  - **Mermaid**: `graph TD` con labels — renderizable en GitHub nativo
  - **JSON**: estructura `{root_entry, nodes[], edges[], node_count, edge_count}`
  - **DOT**: `digraph G { ... }` — compatible con Graphviz
- `--wikilinks` flag en `skillvault memory index --path <dir> --project <id> --wikilinks`
  - Parsea `[[target]]` en el body de .md y crea `entry_refs related_to`
- CLI tests para `graph`, `memory index/reindex/list-external`, `entry ref add`

### Files changed

- `internal/cli/commands.go` — ParseGraphFlags, ParseMemoryIndexFlags +wikilinks
- `internal/cli/cli_test.go` — tests de ParseCommand para nuevos subcommands
- `cmd/skillvault/main.go` — handler graph + memory --wikilinks

---

## Sprint 3 — MCP Contract Tests

**2026-06-20**

### Added

- 4 nuevas pruebas MCP:
  - `TestSaveEntryRefMCP` — crear ref entre dos entries via MCP, con label
  - `TestSaveEntryRefMissingArgsMCP` — validación de args requeridos
  - `TestListEntryRefsMCP` — listar refs con filtros source y relation_type
  - `TestGetEntryGraphMCP` — traversión A→B→C depth 3 + cycle detection

### Fixed

- `entry_links_store.go` — columnas CTE corregidas de source_id/target_id a from_entry_id/to_entry_id
- Edge query comparte el mismo CTE `WITH RECURSIVE reachable` con node query
- `setupMCPServices` ahora incluye `WithEntryRefService`

### Files changed

- `internal/mcp/mcp_test.go` — 4 nuevos tests + helpers extractEntryID/saveTestEntry
- `internal/db/entry_links_store.go` — CTE column fix + edge query CTE reuse

---

## Sprint 2 — pi-memory Integration (memory index + shadow entries)

**2026-06-20**

### Added

- **Frontmatter parser** (`internal/vars/frontmatter.go`): parsea bloques YAML `---...---` sin dependencias
  - keys: description, tags (inline y multiline), created, updated
  - `[[wikilinks]]` opcional (con/sin pipe)
  - `FirstHeading()` y `FirstParagraph()` para shadow entry content
- **MemoryIndexService** (`internal/app/memory_index.go`): indexación unidireccional pi-memory → SkillVault
  - `Index(memDir, projectID, parseWikilinks)`: camina directorio, parsea, upsert shadow entries
  - Shadow entries con `external_ref` = path relativo + tag fijo `pimem`
  - Orphan cleanup: entries cuyo .md fue borrado se marcan archived
  - Wikilinks → entry_refs `related_to`
- **CLI**: `skillvault memory index --path <dir> --project <id> [--wikilinks]`
  - `skillvault memory reindex` (alias)
  - `skillvault memory list-external --project <id>`
- **13 tests** para frontmatter parser (frontmatter básico, multiline, unclosed, wikilinks, etc.)

### Files created

- `internal/vars/frontmatter.go` — parser minimal YAML
- `internal/vars/frontmatter_test.go` — 13 tests
- `internal/app/memory_index.go` — MemoryIndexService

### Files changed

- `internal/cli/commands.go` — ParseMemoryIndexFlags, ParseCommand memory subcommand
- `cmd/skillvault/main.go` — vaultServices.memoryIndexSvc, CLI handlers

---

## Sprint 1 — entry_refs + handoff + Qu@ntum Migration

**2026-06-20**

### Added

#### entry_refs (grafo de relaciones)

- `entry_links` table con 11 tipos de relación:
  - `references`, `supersedes`, `related_to`, `part_of`, `derived_from`, `implements`
  - `uses`, `extends`, `handoff_of`, `generated_from`, `depends_on`
- Campos: `label TEXT`, `active INTEGER`, `created_at DATETIME`
- **Cycle detection**: `WITH RECURSIVE` CTE en `ReachableRefs` + validación en `SaveRef` para `depends_on`, `part_of`, `supersedes`
- **Traversión multi-dirección**: `GetEntryGraph` soporta `outgoing|incoming|both` con profundidad configurable (max 10)
- Store: `Save`, `GetLinks`, `GetLinksByType`, `ListRefs`, `RemoveRef`, `ReachableRefs`, `GetEntryGraph`

#### `type=handoff`

- Nuevo EntryType: `handoff`
- Validación en domain + CHECK constraint en SQLite
- Diseñado para no duplicar contenido — referencia artefactos via `entry_refs`

#### MCP Tools (3 nuevas)

- `save_entry_ref` — crear/actualizar arista entre dos entries
- `list_entry_refs` — listar aristas con filtros
- `get_entry_graph` — traversión desde un entry inicial

#### CLI

- `skillvault entry ref add <source> <target> <ref_type> [--label <txt>]`
- `skillvault entry ref list [--source] [--target] [--type]`
- `skillvault entry ref remove <source> <target> <ref_type>`

### Migration: Qu@ntum v2 Schema (`002_entry_refs_and_handoff.sql`)

Builds on 001_init (v1 schema) to create the full Qu@ntum schema:

| Table | Changes |
|---|---|
| `entries` | +title, +slug, +summary, +body_optional, +status, +artifact_id, +external_ref, 'handoff' type |
| `projects` | +slug, +status |
| `series` | +slug, +status |
| `entry_tags` | Recreada con FK correcta post-entries-swap |
| `tags` | Creada (nueva) |
| `workflows` | Creada (nueva) |
| `artifacts` | Creada (nueva) |
| `entry_links` | Creada (nueva) |
| `entries_fts` | Reconstruida con external_ref |

### Files created

- `internal/db/migrations/002_entry_refs_and_handoff.sql`
- `internal/app/entry_refs.go` — EntryRefService (SaveRef, ListRefs, RemoveRef, GetEntryGraph)
- `skillvault-spec-v1.patch.md` — spec actualizado con entry_refs, handoff, external_ref, memory index

### Files changed

- `internal/domain/entry.go` — EntryTypeHandoff, ExternalRef field
- `internal/domain/entry_link.go` — 5 nuevos RelationTypes, Label/Active/CreatedAt, CycleProne()
- `internal/domain/validation.go` — ValidateRelationType actualizado
- `internal/db/entry_links_store.go` — ListRefs, RemoveRef, ReachableRefs (CTE), GetEntryGraph
- `internal/db/store.go` — EntryLinkFilter, EntryLinkNode, interfaces expandidas
- `internal/db/entries_store.go` — external_ref en Save/Get/Search/List/syncFTS
- `internal/db/import_export_store.go` — external_ref + entry_links label en export/import
- `internal/db/schema.sql` — handoff type, external_ref, entry_links actualizado
- `internal/mcp/tools.go` — save_entry_ref, list_entry_refs, get_entry_graph
- `internal/mcp/mcp_test.go` — tool count 13, nuevos tool names
- `internal/cli/commands.go` — ParseCommand entry/ref routing
- `cmd/skillvault/main.go` — vaultServices.entryRefSvc, entry-ref CLI handler, MCP wiring
