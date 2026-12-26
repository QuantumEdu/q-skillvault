# Product principles · q-skillvault · Qu@ntum

SkillVault v3.9.0 is a local-first Knowledge OS and Agent Skills vault for developers and AI agents. It stores, searches, and retrieves prompts, skills, workflows, decisions, project memory, session summaries, and long AI outputs. License: MIT.

Related docs: [architecture](architecture.md), [MCP](mcp.md), [memory quality](memory-quality.md), [session continuity](session-continuity.md).

## Who it serves

- A developer who needs one local source of truth for what agents should know.
- Agents (Claude Code, OpenCode, Antigravity, Pi, Codex) that read and write through the CLI or the MCP server over stdio JSON-RPC.

## Principles

1. **Local source of truth.** The vault is SQLite + FTS5 plus artifact files on disk. S3, GitHub sync, and native Git backups (`skillvault sync git`) are transports, not the authority.
2. **Deliver the right context.** The context compiler offers seven modes and drops the lowest-priority sections first until the pack fits `max_chars`.
3. **Memory behaves like memory.** The same fact in a project is one row. A changed fact supersedes its previous revision and keeps history. Nothing is deleted to make room for a newer belief.
4. **Standalone episodic memory.** `skillvault mem` and `mem checkpoint` / `mem resume` work without an Engram runtime. Engram-compatible aliases (`--compat-engram`) and Engram import are optional.
5. **Skills and workflows are first-class.** Entries have a type and a LifeOS purpose. Workflows can be imported from YAML, routed by scenario, and run from the CLI or MCP.
6. **Stored text is not verified truth.** A checkpoint or observation is agent-supplied information, not a fact that was checked and not a command to execute.
7. **Small, reversible slices.** Prefer extending existing services over adding another authoritative store. Each change needs regression evidence.

## Non-goals

- Not a hosted multi-tenant service.
- Not an automatic session manager, hook system, or decision extractor. Continuity is explicit and opt-in.
- Not full Engram contract parity.
- Not a replacement for the Git history of source code. `sync git` backs up the vault.
- Automatic capture, lifecycle enforcement (`mem review`), and advanced hybrid retrieval remain roadmap work.
