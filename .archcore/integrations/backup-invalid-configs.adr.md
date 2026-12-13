---
title: "Backup Invalid Config Files Before Overwriting"
status: accepted
tags:
  - "component:cli"
  - "integrations"
---

## Context

When `archcore hooks install` or `archcore mcp install` runs, it reads and modifies config files belonging to AI agents (e.g., `.claude/settings.json`, `.cursor/hooks.json`, `.gemini/settings.json`, `.codex/hooks.json`, MCP JSON files). These files may already exist with content that is not valid JSON — due to manual edits, editor crashes, merge conflicts, or other tools writing malformed data.

If archcore fails on invalid JSON, the user is blocked from installing. If archcore silently overwrites, the user loses whatever was in the file.

## Decision

Archcore checks each file against the format its host accepts. Before replacing a malformed configuration, Archcore saves its original bytes in `{path}.bak`. The backup can contain credentials. Only the owner receives access to a new or replacement backup.

### Behavior

1. Read the existing file
2. Parse `opencode.json` as JSONC. Parse other JSON targets as strict JSON.
3. **If parsing fails:**
   - Write the original bytes atomically to `{path}.bak`. Create the temporary file with mode `0600` subject to the process umask. Never inherit broader permissions from an old backup.
   - **If the backup write itself fails: abort the install with an error.** The original file is never overwritten without a confirmed backup — proceeding would destroy the only (possibly hand-recoverable) copy of the user's data.
   - Log a warning: `"Corrupted {path} backed up, starting fresh"`
   - Continue with an empty config structure
4. If parsing succeeds, merge the Archcore entry into the existing configuration. Preserve unknown fields, foreign entries, and key order. Skip the write when nothing changed.
5. **If file doesn't exist:** start with an empty config (no backup needed)

All writes are atomic (temp file + rename), so a crash mid-write can never truncate a live user config.

### Ownership is per field, not per entry

An entry archcore wrote is not archcore's to rewrite wholesale. The hook installer classifies an entry as stale whenever it differs from what archcore would write now, and "differs" includes a field archcore never writes — a `timeout` the user raised on our hook, a key a newer archcore added. Replacing the entry then deleted that field, silently, on every `init`, `hooks install`, and `doctor --fix`.

A stale entry is therefore updated by **overlay**: the fields archcore owns (`matcher`, the inner `type` and `command`, and any field a given host's entry shape declares) take the value archcore would write, and every other key keeps its value and its position. `overlayEntry` (@cli/internal/wiring/hooks_install.go) merges objects by key and arrays element-wise; a shorter desired array truncates, which is how a duplicated inner hook is still dropped. When the overlay changes nothing, the file is not written at all.

The trade this accepts: a field archcore used to write and no longer does is preserved rather than cleaned up. Keeping a stray key is the cheaper mistake.

The same principle governs MCP entries; the converge-ownership decision records it for that surface.

### Scope

The hook installer in @cli/internal/wiring/hooks_install.go and strict JSON MCP writers in @cli/internal/agents/mcp_helpers.go use `jsonfile.ReadOrBackup`. The OpenCode writer in @cli/internal/agents/opencode.go uses `jsonfile.EnsureJSONCEntry`. Both paths use the same atomic backup writer in @cli/internal/jsonfile/jsonfile.go.

For `opencode.json`, @cli/internal/jsonfile/jsonc.go preserves comments and trailing commas by inserting only the missing entry into the original bytes. If the MCP section is ambiguous, the installer reports an error and leaves the file intact.

The backup policy excludes `.codex/config.toml`. The Codex writer in @cli/internal/agents/codex_cli.go uses `github.com/pelletier/go-toml/v2` to identify existing server keys and validate the proposed file before writing. A parse failure leaves the file intact.

## Alternatives Considered

### Fail with error
Reject: Blocks the user from installing until they manually fix the file. Poor UX, especially in CI. (Exception: failing IS correct when the backup itself cannot be written — see Behavior 3.)

### Silent overwrite
Reject: Data loss. The user may have had valid (non-archcore) configuration in the file that gets destroyed.

### Replace a stale archcore entry wholesale
Reject: it is the silent-overwrite failure at entry scope. The entry carries the user's fields as well as ours, and no version of "this entry is ours" makes their `timeout` ours to delete.

### Interactive prompt ("File is invalid, overwrite?")
Reject: Doesn't work in non-interactive contexts (CI, hooks, scripts). Adds complexity for a rare edge case.

### Versioned backups (`.bak.1`, `.bak.2`, ...)
Reject: Over-engineered. The scenario (invalid JSON) should be rare. A single `.bak` is sufficient to recover.

### Tolerating JSONC everywhere
Other JSON targets require strict JSON. Accepting comments there could leave a configuration that its host cannot load.

## Consequences

### Positive

- No data loss — the original content is always preserved in `.bak`, and the install aborts if the backup cannot be written
- Unknown fields, foreign entries, and key order in user configs survive every install (RawMessage round-trip) — including unknown fields **inside** archcore's own entries, which the field-level overlay preserves
- An install that only needs to preserve, not change, writes nothing: the file keeps its bytes and its mtime
- Works in CI and non-interactive environments without prompts
- Installation proceeds automatically — no manual intervention needed
- All JSON and JSONC targets use the same private backup policy.

### Negative

- `.bak` files may accumulate if the issue recurs (mitigated: single overwrite, not versioned)
- Users must know to check `.bak` files to recover original content
- `.bak` files should be added to `.gitignore` to avoid accidental commits
- A field archcore wrote in an earlier version and no longer writes stays in the config until the user removes it
- A configuration with duplicate `mcp` sections requires manual correction before OpenCode installation can proceed.
