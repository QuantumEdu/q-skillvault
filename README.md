# q-skillvault · Qu@ntum

**Local-first knowledge operating system for developers and AI agents.**

Store, search, and retrieve prompts, skills, workflows, decisions, project memory, session summaries, and long AI outputs from the SkillVault CLI in the broader local-first tool suite.

```
   _____ _ _    _  __     __          _          _
  / ____| (_)  | | \ \   / /__ _ __ | |__   ___| |
 | (___ | | |  | |  \ \ / / _ \ '_ \| '_ \ / _ \ |
  \___ \| | |  | |   \ V /  __/ | | | |_) |  __/ |
  ____) |_|_|  | |    \_/ \___|_| |_|_.__/ \___|_|
 |_____/       |_|
```

**Author:** Gabriel Magallon Sanchez - Qu@ntum  
**Repository:** [https://github.com/QuantumEdu/q-skillvault](https://github.com/QuantumEdu/q-skillvault)  
**Codename:** Qu@ntum  
**Version:** v3.9.0

**Status:** v3 — Workflow bridge + LifeOS taxonomy + workflow analytics + entry versioning + skill pack export + issue-to-PR factory (`line`) + standalone episodic memory (`skillvault mem`, `checkpoint`/`resume`) + native Go Git backups (`skillvault sync git`)  
**Versioning:** Semantic Versioning `MAJOR.MINOR.PATCH` starting at `v3.0.0` — MINOR bumps per merged feature PR, PATCH per merged fix PR, MAJOR only on breaking changes. Single source of truth: `internal/version/version.go`.  
**Binary size:** varies by platform and build flags
**Dependencies:** Pure-Go SQLite, Bubble Tea, GitHub and S3 clients, OAuth2, and YAML.
**Language:** Go 1.26.11+
**License:** [MIT](LICENSE)

---

## v3.9.0: native Git backups and local artifact recovery

- `skillvault sync git` now runs natively in Go and accepts the existing Python backup config and repository layout.
- `skillvault sync git snapshot --include-objects --no-push` creates a local database and attachment bundle. It neither commits nor pushes, and the bundle is not encrypted.
- Restore from a matching pair with `skillvault sync git apply --unified <bundle>/vault.db --objects <bundle>/vault.objects.zip --yes`.

## v3.8.0: standalone memory foundations

- Atomic memory saves and optional retry identities (`mem save --operation-id`, MCP `operation_id`).
- Native `mem checkpoint` / `mem resume`, scoped to an explicit project, session, and producer agent; no Engram runtime dependency.
- Portable export v4 preserves memory quality, revision history, supersession, timestamps, and inactive graph edges.
- SQLite migrations 014–015 reconcile semantic relations and add local retry bookkeeping. Back up your vault before upgrading; normal CLI/MCP startup applies pending migrations.

Automatic capture/hooks, full Engram contract parity, advanced hybrid retrieval, and lifecycle enforcement remain roadmap work. See [session continuity](docs/session-continuity.md) and [changelog](CHANGELOG.md) for contracts and limits.

## Docs

| Guide | Description |
|-------|-------------|
| [`docs/quickstart.md`](docs/quickstart.md) | Install, init, and first 6 steps in 5 minutes |
| [`docs/commands.md`](docs/commands.md) | Full CLI reference — all commands with flags |
| [`docs/vars.md`](docs/vars.md) | Variable detection, frontmatter, and injection guide |
| [`docs/session-continuity.md`](docs/session-continuity.md) | Native checkpoint/resume identity, retries, bounded context, and portability |
| [`docs/mcp.md`](docs/mcp.md) | MCP server setup for Claude Code / OpenCode |
| [`docs/tutorial.md`](docs/tutorial.md) | Real-world workflow: project → skills → context → session |
| [`docs/architecture.md`](docs/architecture.md) | Clean Architecture deep-dive, data flows, design decisions |
| [`docs/line.md`](docs/line.md) | `line` factory sibling (plan/build/review, ntfy, loopback UI) |
| [`docs/search-index.md`](docs/search-index.md) | Full-text index invariant, drift detection, and why FTS5 `rebuild` is not a repair |
| [`docs/memory-quality.md`](docs/memory-quality.md) | Memory write path: dedupe, supersession, lifecycle hints and their guarantees |

---

## What SkillVault Does

SkillVault is a local knowledge and workflow layer for humans and AI agents:

- Store reusable prompts, skills, references, decisions, session summaries, and workflow notes.
- Classify entries by **type** and by LifeOS-aligned **purpose** (`WORK`, `KNOWLEDGE`, `LEARNING`, `RELATIONSHIP`, `STATE`, `OBSERVABILITY`).
- Import workflow-builder YAML into SkillVault workflows and phase-skill entries.
- Route natural scenarios to the right workflow or skill with `skillvault route <scenario>`.
- Run workflows from the CLI or via MCP with structured JSON-RPC-compatible output.
- Serve agent tools over MCP (`run_workflow`, `route_scenario`, search, context, graph, artifacts, and more).
- Keep standalone episodic project memory with `skillvault mem save/search/get/timeline/context` and resume work across sessions with `skillvault mem checkpoint` / `mem resume`, using Engram-compatible persistence without an Engram runtime dependency.
- Back up, merge, and restore the vault with native Go Git synchronization (`skillvault sync git`), including local database and attachment bundles.
- Run the sibling **`line`** factory for one GitHub issue (`plan` → `build` → `review` → `wait_ci` → `ready`, with `repair` on CI failure). See [`docs/line.md`](docs/line.md).

---

## Pain Problem

Working with AI coding agents creates repeated friction:

**Prompts and skills** scatter across chats, files, tools, and GitHub repos.  
**Agents get overloaded** if every skill is installed globally.  
**Long AI outputs** (PDF analyses, specs, reports) are valuable but pollute context if saved into prompts.  
**Project decisions** are forgotten across sessions.  
**Workflows miss steps** when there's no reusable checklist.  
**Context** is either too little or too much — never the right amount.

SkillVault solves this by becoming a **local source of truth** for everything your agents need, with retrieval designed for both humans and AI.

---

## Innovation: The Qu@ntum Context Layer

Most vaults just store things. SkillVault Qu@ntum **delivers the right context** when agents need it.

- **7 context modes** — profile, project, workflow, skill, planning, session_recall, full_brief
- **Priority-based compilation** — user feedback > project state > decisions > workflows > sessions > artifact summaries > references
- **Token-aware truncation** — respects `max_chars`, drops lowest-priority sections first
- **Output**: clean, structured text ready for agent injection:

```
# CONTEXT PACK

## Scope
Project: MyApp
Mode: planning

## User Preferences
- Prefer practical architecture
- Use TDD for core domain behavior

## Active Decisions
- SQLite for local storage
- No cloud sync in v1

## Suggested Next Action
Generate implementation plan from spec.
```

---

## Installation

```bash
# Prerequisites: Go 1.26.11+
git clone --recurse-submodules https://github.com/QuantumEdu/q-skillvault.git
cd q-skillvault

# Build and install core binary
make install

# Or install the full suite (skillvault + line factory + telemetry + q-secrets)
make install-all

# Initialize the vault
skillvault init

# Verify
skillvault version
```

That's it. Single binary with zero CGO dependencies. No external database servers or heavy frameworks.

> **Self-update**: Use `skillvault update` to rebuild and reinstall from source.
> Configure the source repo with `SKILLVAULT_REPO` env var and target path with
> `SKILLVAULT_INSTALL_PATH`. See `skillvault update --help` for details.

---

## Quickstart

```bash
# Check your local setup first
skillvault doctor

# Create a project
skillvault add-project --name "MyApp" --description "My application"

# Save a reusable skill
skillvault add-entry \
  --title "Clean Architecture Review" \
  --type skill \
  --purpose KNOWLEDGE \
  --summary "Checklist for reviewing clean architecture compliance" \
  --project myapp \
  --tags "architecture,review"

# Search your vault
skillvault find "architecture"

# Filter by LifeOS-style purpose
skillvault search "architecture" --purpose KNOWLEDGE

# Capture a per-project pending item without breaking flow
skillvault pending add --project myapp "Update presentation"

# Review or resolve it later
skillvault pending review --project myapp
skillvault pending list --project myapp --query presentation
skillvault pending show update-presentation
skillvault pending done update-presentation

# Save a long AI output as an artifact (stored on disk, indexed in DB)
skillvault save-artifact \
  --title "PDF Analysis - Security Audit" \
  --type pdf_analysis \
  --content "$(cat /tmp/long-analysis.md)" \
  --project myapp \
  --tags "security,audit"

# Get compact context for your agent
skillvault context --mode planning --project myapp --max-chars 5000

# Optional: build and open the lightweight TUI dashboard
make build-tui
./skillvault-tui tui

# Write a dated backup snapshot
skillvault backup

# Wrap up a session with decisions
skillvault session-wrap \
  --project myapp \
  --summary "Reviewed auth middleware" \
  --decisions "Use JWT,not sessions" \
  --pending "Add refresh token rotation"
```

### Workflow bridge quick path

```bash
# Import workflow-builder YAML into SkillVault
skillvault import-workflow --file .agent/skills/research/workflow.yaml --project myapp

# Add a routing entry that maps scenarios to a workflow or skill
skillvault add-entry \
  --title "Research route" \
  --type routing \
  --purpose WORK \
  --summary "Route research scenarios" \
  --body $'research:\n  workflow: research-workflow' \
  --tags workflow-route

# Resolve what should handle a scenario
skillvault route research
skillvault route research --json

# Execute a workflow pipeline from the CLI
skillvault run research-workflow input.md --save output.md
```

---

## Architecture

### Core Principle

```
DB decides. Disk remembers. Qu@ntum delivers.
```

- **DB decides**: what exists, what type, status, relations, how to find it (SQLite + FTS5).
- **Disk remembers**: long artifacts, AI outputs, specs, reports stored as files in `objects/YYYY/MM/`.
- **Qu@ntum delivers**: compact, filtered, priority-sorted context for agents.

### Package Map

```
cmd/skillvault/
├── internal/cli/         # 25+ CLI commands (stdlib, no Cobra)
├── internal/mcp/         # 42 MCP tools (47 with --compat-engram) over stdio JSON-RPC 2.0
├── internal/api/         # HTTP API (local only)
├── internal/app/         # Use cases: save, search, context, session, refs, memory, pipeline
├── internal/domain/      # Pure entities + validators
├── internal/db/          # SQLite + FTS5 stores + embedded migrations
├── internal/files/       # Artifact filesystem (objects/YYYY/MM/)
├── internal/security/    # Credential detection and security audit
├── internal/vars/        # Variable detection + injection + frontmatter parser
└── internal/api/         # HTTP REST server
```

### Storage Layout

```
~/.skillvault/
├── vault.db              # SQLite + FTS5 (metadata, search, relations)
├── objects/              # Long artifact files
│   └── YYYY/MM/
│       └── <slug>.<ext>  # Content-addressed by SHA256
├── exports/              # JSON exports
└── cache/                # Temporary cache
```

**Rule**: Content goes to DB when small and frequently retrieved. Content goes to filesystem when long, or a final document, or an AI output worth preserving.

---

## CLI Commands

| Command | Description | Example |
|---------|-------------|---------|
| `init` | Create vault directories + DB | `skillvault init` |
| `doctor` | Check whether the local vault is ready | `skillvault doctor` |
| `add-entry` | Save a reusable entry | `skillvault add-entry --title "..." --type skill --summary "..."` |
| `search` / `find` | FTS5 search with filters | `skillvault find "auth" --type skill --project myapp` |
| `get` / `read` | Get entry by ID or slug | `skillvault read clean-architecture-review` |
| `save-artifact` | Save a long file-backed artifact | `skillvault save-artifact --title "..." --type pdf_analysis --file report.md` |
| `save-result` | Save an AI result as a vault entry | `skillvault save-result --name "result" --content "..."` |
| `mcp config` | Print a ready-to-paste MCP client snippet | `skillvault mcp config` |
| `get-context` / `context` | Compile Qu@ntum context pack | `skillvault context --mode planning --project myapp` |
| `add-project` | Create a project | `skillvault add-project --name "MyApp" --description "..."` |
| `list-projects` / `projects` | List all projects | `skillvault projects` |
| `pending` / `todo` | Capture, list, and resolve per-project pending items | `skillvault pending add --project myapp "Update presentation"` |
| `link` / `bookmark` | Save, search, and copy URL bookmarks | `skillvault link add https://github.com/... --alias btea --copy` |
| `cmd` / `instruction` | Save and interpolate command recipes with placeholders | `skillvault cmd get ff-compress --var input=raw.mov --copy` |
| `archive` | Archive an entry | `skillvault archive clean-architecture-review` |
| `add-workflow` | Create a workflow (JSON file) | `skillvault add-workflow workflow.json` |
| `import-workflow` | Import workflow-builder YAML | `skillvault import-workflow --file workflow.yaml --project myapp` |
| `render-workflow` | Render workflow as checklist | `skillvault render-workflow spec-plan-task` |
| `route` | Resolve scenario → workflow or skill | `skillvault route research --json` |
| `run` | Execute a workflow pipeline step by step | `skillvault run research-article article.md --save output.md` |
| `session-wrap` | Save session with decisions | `skillvault session-wrap --project myapp --summary "..." --decisions "d1,d2"` |
| `graph` | Visualize entry graph | `skillvault graph --entry e1 --format mermaid` |
| `ref` | Manage graph edges (alias) | `skillvault ref add e1 e2 depends_on` |
| `entry ref add/list/remove` | Manage graph edges | `skillvault entry ref add e1 e2 depends_on` |
| `entry history` | Show version history for an entry | `skillvault entry history clean-architecture-review` |
| `entry restore` | Restore an entry to a previous version | `skillvault entry restore clean-architecture-review --version 2` |
| `mem save/search/get/timeline/context` | Sovereign episodic memory CLI with FTS5 and deduplication | `skillvault mem save "Decision" --content "..." --project myapp` |
| `memory index/reindex/list-external` | Index pi-memory.md files | `skillvault memory index --path ~/memory --project myapp` |
| `backup` | Write a dated backup under `~/.skillvault/exports/` | `skillvault backup` |
| `sync git` | Merge SQLite vaults and publish a catalog to a private Git backup repository | `skillvault sync git status`, `skillvault sync git` |
| `export` | Export vault to JSON or skill pack (`.svpack`) | `skillvault export vault.json [--pack --author ...]` |
| `import` | Import vault from JSON or skill pack | `skillvault import vault.json [--pack --prefix ns/]` |
| `version` | Show vault version | `skillvault version` |
| `compare-entries` | Vector similarity between two entries | `skillvault compare-entries e1 e2` |
| `stats` | Show vault statistics and entry counts | `skillvault stats [--workflow-runs] [--json]` |
| `update` | Rebuild and reinstall binary from source | `skillvault update [--repo <path>] [--install-path <path>]` |
| `secrets` | Run q-secrets (optional encrypted secret manager) | `skillvault secrets init`, `skillvault secrets add pi KEY` |

---

### Back up artifact files locally

The default snapshot and bidirectional `sync git` copy artifact metadata, not
file contents. To keep the files referenced by a snapshot, explicitly opt in:

```sh
skillvault sync git snapshot --include-objects --no-push
skillvault sync git apply --unified <bundle>/vault.db --objects <bundle>/vault.objects.zip --yes
```

The command prints the bundle directory under `SKILLVAULT_HOME/exports`. Use
both files from the same bundle. The commands verify each object's
stored SHA-256 and size; missing files abort creation, and restore refuses to
overwrite a conflicting local file. Stop other vault writers while restoring.
The archive is **not encrypted** and the command requires `--no-push`; it
leaves the Git checkout untouched. Store the bundle in protected storage and
do not manually commit it to a shared remote. This mode requires the normal
`SKILLVAULT_HOME/vault.db` layout. Later snapshots produce separate bundles.

## q-secrets integration (optional)

SkillVault can run [q-secrets](https://github.com/QuantumEdu/q-secrets) as a subprogram for local encrypted secret management.

### What is q-secrets?

q-secrets is a local encrypted secret manager that stores secrets in a SQLite database with keyring-backed master key encryption. It supports `init`, `add`, `get`, `run` (inject secrets into a child process), `list`, `delete`, `rotate`, `export`, and `import` commands.

### Installation

q-secrets is included as a **git submodule** in the q-skillvault repository. After cloning q-skillvault, initialize the submodule:

```bash
# Clone q-skillvault with submodules
git clone --recurse-submodules https://github.com/QuantumEdu/q-skillvault.git

# Or, if you already cloned without --recurse-submodules:
git submodule update --init --recursive

# Install both skillvault and q-secrets
make install-all

# Or install via q-skillvault (recommended)
skillvault init --with-secrets

# Or install q-secrets separately
make install-q-secrets
# OR
skillvault secrets install
```

### Usage

```bash
# Initialize q-secrets (creates ~/.q-secrets/secrets.db and generates keys)
skillvault secrets init

# Add secrets to a profile
skillvault secrets add pi KEY
# Or pipe a value from a secure source without placing it in argv
secret-source | skillvault secrets add pi GITHUB_TOKEN --stdin

# Run with a minimal inherited environment
skillvault secrets run pi --clean-env -- opencode

# List profiles (names only)
skillvault secrets list

# Retrieve a secret
skillvault secrets get pi KEY

# Run a command with secrets as environment variables
skillvault secrets run pi -- opencode

# All q-secrets commands are available
skillvault secrets version
skillvault secrets rotate pi
skillvault secrets export pi
```

On Unix, `skillvault secrets` replaces the wrapper process so q-secrets receives
signals directly and preserves the child exit status. On Windows it retains the
subprocess wrapper.

### Binary resolution order

The `secrets` command resolves the q-secrets binary by checking, in order:

1. `Q_SECRETS_BIN` environment variable (full path override)
2. Same directory as the `skillvault` executable
3. `q-secrets/q-secrets` relative to the q-skillvault repository root (dev mode)
4. `q-secrets` in `PATH`

If the binary is not found, run `make install-q-secrets` or set `Q_SECRETS_BIN`.

### Updates

`skillvault update` will automatically rebuild and reinstall q-secrets if the
`q-secrets/` directory exists in the q-skillvault repository. Set `SKIP_Q_SECRETS=1` to
skip the q-secrets rebuild.

---

## Agent Telemetry System

Local-first observability for CLI LLM coding agents. Collects, redacts, and persists
tool calls, token usage, quality signals, and agent lifecycle events to SQLite.

### Components

- **`telemetryd`** — Unix socket daemon that validates, redacts, hashes, and stores events
- **`telemetryctl`** — CLI to query runs, events, and daemon status
- **`telemetrywrap`** — CLI wrapper that infers telemetry events from any command
- **OpenCode plugin** — Native `EventEmitter` emitting 9 canonical event types

### Quick Start

```bash
# Build the binaries
go build -o ~/tools/telemetryd ./cmd/telemetryd/
go build -o ~/tools/telemetryctl ./cmd/telemetryctl/

# Start the daemon
telemetryd &

# Check daemon status
telemetryctl status

# List runs
telemetryctl run list
telemetryctl run recent
```

### Security

- SHA-256 arg hashing with 32-byte random salt (`~/.telemetry/salt`, 0600 perms)
- Built-in regex redaction: OpenAI keys, Bearer tokens, auth headers, `--api-key` flags
- Base64 entropy scanning → `scanned-warning` flag
- Zero plaintext secrets in logs, DB, or CLI output

For full documentation, see [`docs/telemetry.md`](docs/telemetry.md).

---

## MCP Tools (42 default, 47 engram-compat)

For AI agents (Claude Code, OpenCode, Antigravity, Pi, Codex):

| Tool | Description |
|------|-------------|
| `save_entry` | Save a prompt, skill, decision, feedback, session — anything reusable |
| `search_entries` | FTS5 search with filters by type, project, tags, status, purpose |
| `get_entry` | Retrieve entry by ID with artifact reference |
| `save_artifact` | Save long AI output as file-backed artifact with metadata |
| `save_result` | Save an AI prompt result as a vault entry |
| `get_context` | Compile agent-ready context pack (7 modes) |
| `save_series` | Create a series from ordered entry IDs or slugs |
| `compose_series` | Get ordered entries in a series |
| `render_workflow` | Get workflow steps as ordered checklist |
| `session_wrap` | Create session entry with decisions, pending items, learnings |
| `archive_entry` | Set entry status to archived |
| `list_projects` | List all projects with status |
| `save_entry_ref` | Create/update a graph edge between two entries (with cycle detection) |
| `list_entry_refs` | List graph edges with filters |
| `get_entry_graph` | Traverse entry graph from a starting entry |
| `compare_entries` | Compare semantic/vector similarity between entries |
| `search_by_tags` | Search entries by tag intersection (all) or union (any) |
| `get_context_bundle` | Get structured project context bundle with entries grouped by type |
| `run_workflow` | Run a workflow with structured step inputs and JSON results |
| `route_scenario` | Resolve a scenario to a workflow or skill route |
| `get_stats` | Return vault statistics including workflow run analytics |
| `list_workflow_runs` | List workflow runs with optional workflow filter and step progress |
| `get_run` | Get a single workflow run with step details |
| `list_entry_versions` | List version history for an entry (descending by version number) |
| `restore_entry_version` | Restore an entry to a previous version by version number |
| `save_handoff` | Save a structured agent-to-agent task handoff / checkpoint |
| `get_handoff` | Retrieve the latest agent-to-agent task handoff for a project or task_id |
| `add_link` | Store a URL bookmark with an alias keyword for quick retrieval |
| `get_link` | Resolve an alias keyword to its stored URL |
| `search_links` | Search stored URL bookmarks with FTS5 across title, summary, tags, and URL |
| `list_links` | List all stored URL bookmarks, optionally filtered by project |
| `add_instruction` | Store a command snippet or instruction recipe with placeholders (e.g. `{{input}}`) |
| `get_instruction` | Resolve an instruction recipe by alias with optional variable interpolation |
| `search_instructions` | Search instruction recipes and command snippets with FTS5 |
| `list_instructions` | List all stored instruction recipes, optionally filtered by project |
| `vault_mem_save` | Save typed observation with normalized hash deduplication and topic tags |
| `vault_mem_search` | Search observations with FTS5, topic/project filters, and 300-char preview |
| `vault_mem_get` | Retrieve full observation details by ID or slug |
| `vault_mem_timeline` | Retrieve chronological sibling observations before and after target ID |
| `vault_mem_context` | Compile agent-ready project context pack from active memories |
| `vault_session_checkpoint` | Save an explicit project/session/producer-agent checkpoint atomically; `operation_id` required |
| `vault_session_resume` | Read a bounded checkpoint for an explicit project/session/producer-agent; no global fallback |

### Engram Drop-in Compatibility Mode (`--compat-engram`)

To run SkillVault as a 100% drop-in replacement for Engram (exposing `mem_save`, `mem_search`, `mem_context`, `mem_get_observation`, `mem_timeline` aliases with zero prompt changes):

```bash
skillvault mcp --compat-engram
```

Or set the environment variable `SKILLVAULT_COMPAT_ENGRAM=1`.

### Sovereign Episodic Memory CLI (`skillvault mem`)

Manage episodic project memories, architectural decisions, and agent context directly from the terminal without requiring an external MCP server:

```bash
# Save an observation with automatic normalized hash deduplication
skillvault mem save "Chose SQLite WAL" --content "Enables concurrent readers without blocking writes." --type decision --project myapp --topic architecture/db

# Save from piped stdin or positional text
echo "Learned that Go flag.FlagSet stops on the first positional arg." | skillvault mem save "Go flag parsing caveat" --type discovery --project myapp

# Search observations using FTS5 (sanitized against hyphens and operators)
skillvault mem search "SQLite WAL" --project myapp

# Retrieve full observation details by ID
skillvault mem get obs-1234567890ab

# View chronological context surrounding an observation
skillvault mem timeline obs-1234567890ab --before 2 --after 2

# Compile an agent-ready context pack of recent active memories
skillvault mem context --project myapp
```

### MCP Setup (Claude Code / OpenCode / Antigravity)

Add to your MCP configuration:

```json
{
  "mcpServers": {
    "skillvault": {
      "command": "/path/to/skillvault",
      "args": ["mcp"]
    }
  }
}
```

Create a symlink for agent-only access:

```bash
ln -sf ~/tools/skillvault ~/tools/mcp
# Now agents can call "mcp" directly
```

---

## Entity Model

### Entry Types (15)

| Type | Purpose |
|------|---------|
| `prompt` | Reusable prompt template |
| `skill` | Structured skill/pattern |
| `workflow_note` | Note about a workflow |
| `reference` | Reference document |
| `user` | User preference |
| `feedback` | User feedback/decision |
| `project_state` | Project snapshot |
| `session` | Session summary |
| `decision` | Architectual decision |
| `artifact_summary` | Summary of a stored artifact |
| `handoff` | Session handoff document |
| `pending` | Actionable task or todo item |
| `routing` | Scenario → workflow/skill routing rules |
| `link` | URL bookmark with alias and tags |
| `instruction` | Command snippet / recipe with variable placeholders |

### Purpose Taxonomy

Purpose is orthogonal to entry type. Use it to organize memory by why it exists, not just what shape it has.

| Purpose | Use for |
|---------|---------|
| `WORK` | Active projects, workflows, tasks, deliverables |
| `KNOWLEDGE` | Concepts, references, reusable technical facts |
| `LEARNING` | Lessons, skill development, retrospectives |
| `RELATIONSHIP` | People, organizations, stakeholder context |
| `STATE` | Current state snapshots, project status, handoffs |
| `OBSERVABILITY` | Logs, metrics, monitoring dashboards, workflow analytics |

Examples:

```bash
skillvault add-entry --title "ISO checklist" --type reference --purpose KNOWLEDGE --summary "..."
skillvault search "ISO" --purpose KNOWLEDGE
```

### Status Model

| Status | Meaning |
|--------|---------|
| `draft` | Not ready for agent use |
| `active` | Available for normal retrieval |
| `archived` | Searchable but excluded from context packs |
| `deprecated` | Kept for history, not recommended |
| `canonical` | Preferred version |

### Relations (EntryLink — 11 types)

Entries can be explicitly related via a directed graph with cycle detection:

```
references   → links to supporting content
supersedes   → newer version replaces older (cycle-prone)
related_to   → loosely connected
part_of      → compositional relationship (cycle-prone)
derived_from → source → derived relationship
implements   → implements a spec/decision
uses         → source invokes target (agent uses workflow)
extends      → source specializes target
handoff_of   → handoff entry refers to session work
generated_from → entry derives from another
depends_on   → source depends on target (cycle-prone)
```

**Cycle detection**: `depends_on`, `part_of`, and `supersedes` validate against
transitive cycles using `WITH RECURSIVE` CTE before insertion. Max depth: 10.

**Traversal**: `GetEntryGraph` supports multi-direction (`outgoing|incoming|both`)
traversal with configurable depth. CLI: `skillvault graph --entry <id>`.

**Memory index**: Shadow entries from pi-memory-md are automatically linked via
`external_ref`. Wikilinks (`[[target]]`) in markdown bodies become `related_to` edges.

---

## Security

SkillVault rejects content that matches known credential patterns before saving or importing it:

| Pattern | Example |
|---------|---------|
| OpenAI keys | `sk-...` (20+ chars) |
| Private keys | `-----BEGIN PRIVATE KEY-----` |
| GitHub tokens | `ghp_...` |
| Slack tokens | `xoxb-...`, `xoxa-...` |
| AWS access key IDs | `AKIA...`, `ASIA...` |
| Hardcoded bearer tokens | `Bearer ...` (25+ token chars) |

The import and export checks cover detected credential patterns, including historical records in snapshots. Run `skillvault audit` to inspect entries already present in a vault.

---

## User Flows

### 1. Save a PDF analysis from an AI agent

```
User → "Guarda este análisis en SkillVault como artefacto del proyecto Forense Digital"
Agent → calls save_artifact(title, type=pdf_analysis, content, project)
SkillVault → stores file in objects/2026/06/forense-analisis.md
           → creates artifact metadata + entry in DB
           → indexes summary + tags in FTS5
```

### 2. Agent retrieves planning context

```
Agent → calls get_context(project="MyApp", mode="planning", max_chars=8000)
SkillVault → compiles: user preferences + project state + decisions + workflows
           → truncates lowest-priority sections to fit 8000 chars
           → returns structured text for agent injection
```

### 3. Session wrap for project continuity

```
User → "Cierra sesión, guarda lo que decidimos"
Agent → calls session_wrap(project, summary, decisions[...], pending[...], learnings[...])
SkillVault → creates session entry + optional artifact
           → links to project
           → available for next get_context call
```

---

## Comparison

| Feature | File system | GitHub Gists | Obsidian | SkillVault |
|---------|-------------|-------------|----------|------------|
| Agent-facing MCP | ❌ | ❌ | ❌ | ✅ |
| FTS5 search | ❌ | ❌ | ❌ | ✅ |
| Context compilation | ❌ | ❌ | ❌ | ✅ (Qu@ntum) |
| Hybrid DB+disk | ❌ | ❌ | ❌ | ✅ |
| Secret detection | ❌ | ❌ | ❌ | ✅ |
| Workflow checklists | ❌ | ❌ | ❌ | ✅ |
| Workflow pipelines | ❌ | ❌ | ❌ | ✅ (v3) |
| Single executable | ❌ | ❌ | ❌ | ✅ |
| Zero cloud dependency | ✅ | ❌ | ❌ | ✅ |
| Portable (any OS) | ✅ | ❌ | ❌ | ✅ |
| Entry relations | ❌ | ❌ | ❌ | ✅ |

---

## Testing

```bash
# Run all 750+ tests
go test ./...

# With coverage
go test -cover ./...

# Integration tests use in-memory SQLite (no filesystem needed)
```

Test pyramid:
- **Unit tests**: domain validation, security patterns, variable detection
- **Integration tests**: SQLite stores, artifact filesystem, MCP tools
- **Acceptance tests**: full end-to-end flows (AC1-AC10)

---

## Dependencies

- **Go 1.26.11+** — standard library for CLI, HTTP, JSON, file I/O, crypto, embed
- **`modernc.org/sqlite`** — pure Go SQLite driver (no CGO)
- **`telemetryd`** — Unix socket daemon for agent observability (included in repo)
- **`telemetryctl`** — CLI for run queries and daemon status (included in repo)

**Zero frameworks.** No Cobra, no Fiber, no ORM, no Gin, no Echo.

---

## Project Status

| Phase | Status |
|-------|--------|
| v1-alpha (SQLite vault) | ✅ Archived |
| v2 Qu@ntum (Hybrid + Context) | ✅ Archived |
| v3 Qu@ntum (Workflow Pipelines) | ✅ Active |
| v3 Service hardening (auth, shutdown, MCP tools) | ✅ Active |
| Cloud sync (S3 + GitHub transports) | ✅ Active |
| TUI (Bubble Tea, build-tag gated) | ✅ Active |
| Vector search (GloVe, pure Go) | ✅ Active |
| Entry diff / compare-entries | ✅ Active |
| Entry versioning (history, restore, diff API) | ✅ Active |
| Entry skill pack export | ✅ Active |
| HTTP auth layer | ✅ Active |
| Graceful shutdown | ✅ Active |
| save_result MCP tool | ✅ Active |
| Workflow-builder YAML import | ✅ Active |
| Scenario routing (`route`, `route_scenario`) | ✅ Active |
| LifeOS purpose taxonomy | ✅ Active |
| Structured MCP workflow runs (`run_workflow`) | ✅ Active |
| Workflow run analytics (`get_stats`, `list_workflow_runs`, `get_run`) | ✅ Active |
| Agent telemetry daemon (`telemetryd`) | ✅ Active |
| Agent telemetry CLI (`telemetryctl`) | ✅ Active |
| Agent telemetry plugins + wrapper | ✅ Active |
| Quality signal detectors (loop, stall, streak, token) | ✅ Active |
| Link bookmarks & quick paste (`skillvault link`) | ✅ Active |
| Instruction recipes & vars interpolation (`skillvault cmd`) | ✅ Active |
| Bidirectional sync & merge, native Go Git backups (`skillvault sync git`) | ✅ Active |
| Standalone episodic memory (`skillvault mem save/search/get/timeline/context`) | ✅ Active |
| Session continuity (`skillvault mem checkpoint` / `mem resume`, MCP `vault_session_checkpoint` / `vault_session_resume`) | ✅ Active |

---

## Author & License

**Author:** Gabriel Magallon Sanchez - Qu@ntum  
**Organization:** [QuantumEdu](https://github.com/QuantumEdu)  
**License:** [MIT](LICENSE) — Copyright (c) 2026 Gabriel Magallon Sanchez - Qu@ntum. All rights reserved.
