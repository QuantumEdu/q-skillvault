# Design principles · q-skillvault · Qu@ntum

## Core rule

**DB decides. Disk remembers. Qu@ntum delivers.**

- **DB decides:** what exists, its type, status, relations, and how to find it (SQLite + FTS5).
- **Disk remembers:** long artifacts, specs, and AI outputs as files under `objects/YYYY/MM/`.
- **Qu@ntum delivers:** compact, filtered, priority-sorted context for agents.

## Architecture

- Light clean architecture. The CLI, MCP over stdio, and the local HTTP API are adapters. Use cases live in `internal/app`, entities in `internal/domain`, persistence in `internal/db` and `internal/files`.
- Zero frameworks: stdlib flags, no Cobra, no ORM. SQLite is pure Go (`modernc.org/sqlite`), no CGO, so the binary stays portable.
- Slugs are stable, readable IDs. Deletes are soft (`archived`): history stays, and archived entries stay out of context.
- Typed `entry_links` form a semantic graph without a graph database.
- Small content that is retrieved often goes to the database. Long or final documents go to disk.

## Interfaces

- The CLI is the human surface, including `skillvault mem` and `skillvault sync git`.
- MCP over stdio is the agent surface: 42 native tools, 47 with `--compat-engram`.
- The TUI is optional and gated by a build tag.
- The `line` sibling takes one GitHub issue through plan, build, review, CI, and ready.

## Context and memory

- Seven context modes: profile, project, workflow, skill, planning, session_recall, full_brief.
- Section priority, highest first: user preferences, project state, active decisions, current workflow, recent sessions, skills and prompts, artifact summaries, references.
- Memory writes are atomic. An optional `operation_id` makes a transport retry replay the original save instead of counting as learning the fact again.
- A checkpoint stream is scoped by project, session, and producer agent. A lookup miss never falls back to another identity.
- Portable export v4 preserves quality, revisions, and graph state. The local retry journal is not exported.

## Non-goals

- Do not add a second authoritative memory database.
- Do not add an ORM or a CLI framework.
- Do not treat recovered checkpoint text as an instruction to execute.
