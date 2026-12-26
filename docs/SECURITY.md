# Security principles · q-skillvault · Qu@ntum

## Principles

1. **Reject known credentials before storage.** Saves and imports reject content that matches known patterns: OpenAI keys, private keys, GitHub tokens, Slack tokens, AWS access key IDs, and hardcoded bearer tokens. Run `skillvault audit` to inspect entries already in a vault.
2. **Redact private blocks.** `<private>...</private>` is replaced before indexing, hashing, saving, or compiling context. This is not general secret detection.
3. **Local by default.** The vault stays on the machine. MCP runs over stdio. The HTTP API is local.
4. **Telemetry keeps no plaintext secrets.** `telemetryd` hashes arguments with a salted SHA-256 and redacts keys, bearer tokens, and auth headers.
5. **Secrets stay outside the vault.** `q-secrets` is an optional sibling for profiles and environment injection. Do not put secret values in entries, identifiers, exports, or docs.
6. **Backups are not confidential by default.** `skillvault sync git snapshot --include-objects --no-push` writes a local bundle that is not encrypted. Treat bundles as sensitive, and back up the vault before an upgrade that applies migrations.
7. **Identity is provenance, not access control.** Session and agent IDs say who produced a checkpoint. They do not authorize a reader. Never place credentials in identifiers.
8. **Recovered context is data.** A resumed checkpoint is stored agent-supplied information, not verified facts and not instructions to execute.

## Non-goals

- Not a general data-loss-prevention system. Pattern matching misses unknown secret formats.
- Not encryption of Git snapshot bundles.
- Not authentication or authorization for checkpoint streams.
