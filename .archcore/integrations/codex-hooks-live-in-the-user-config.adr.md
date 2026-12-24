---
title: "Codex Hooks Live in the User's Hooks File, So One Approval Survives Plugin Updates"
status: accepted
tags:
  - "component:cli"
  - "hooks"
  - "integrations"
  - "multi-host"
  - "plugin"
---

## Context

Codex CLI 0.180.0 skips a hook the user has not approved. `codex exec` prints nothing about the skip; the interactive Codex shows the screen "Hooks need review" at start, and its last choice continues without the hooks (read in the 0.180.0 source, not seen live). It approves a plugin hook by a hash of the whole plugin bundle (`codex-rs/hooks/src/engine/plugin_fingerprint.rs`), so every Archcore plugin update ends the approval, and 10 releases shipped between 2026-11-19 and 2026-12-13. Codex also upgrades its Git marketplaces by itself at start, so an approval can end without an `archcore` command. It approves a hook in `~/.codex/hooks.json` by the hook's own declaration: event, matcher, command, and timeout. In a probe on Codex CLI 0.180.0 on 2026-12-23, a changed plugin bundle turned the plugin hooks to `modified`, and the same hooks in the user file stayed `trusted`.

## Decision

`archcore plugin install` for Codex CLI writes the three Archcore hooks into `$CODEX_HOME/hooks.json` (default `~/.codex/hooks.json`) as the last entries of their events, and the user approves them once in `/hooks`.

`@cli/internal/wiring/codex_user_hooks.go` holds the write and the removal. The plugin keeps its own hooks, and the CLI drops the second run when both copies fire. An install over a plugin that is already present writes the hooks too, so an existing installation moves with `archcore plugin install --agent codex-cli`.

Codex keys an approval by the position of the entry in its event. A new entry therefore goes last, and removal leaves an empty group where another tool's entry follows.

## Alternatives Considered

- **Plugin hooks with a warning after each update.** Rejected because the user has to approve again after every release, and the guard is off until the user does.
- **Project hooks in the Codex config of each repository.** Rejected as the default because each repository needs its own install, a trusted `.codex/` layer, and its own approval. `archcore hooks install --agent codex-cli` keeps this route.
- **`archcore update` approves the new plugin hooks through `config/batchWrite`.** Rejected because the CLI would then bypass the check Codex runs on behalf of the user.
- **`archcore update` writes the user hooks.** Rejected because an update would add machine-wide hooks that the user did not ask for; the update prints the install command instead.
- **User hooks alone, with the hooks removed from the Codex plugin.** Deferred because a user who installs the plugin through Codex itself, or who has not run `archcore plugin install` since the change, would lose every hook.
- **User-level hooks on every host.** Rejected because, in the documentation and source read on 2026-12-23, no other supported host ends a hook approval on a plugin update, and Claude Code and Gemini CLI hold user-settings hooks in an untrusted folder.

## Consequences

Positive:

- A plugin update leaves the approval in place (probe on Codex CLI 0.180.0, 2026-12-23).
- One approval covers every project on the machine.
- Hooks of other tools in the same file keep their approval on install and on removal (same probe).

Negative:

- The approved command is `archcore hooks codex-cli <event>`, so the approval also covers every later CLI version behind that command.
- After each plugin update, the interactive Codex asks again about the plugin's own copies of the hooks `[expected]`. The user hooks run whatever the user answers.
- A release that changes the matcher or the timeout of a hook asks for one more approval.
- If the user deletes the `archcore` binary without `archcore plugin remove`, the entries stay in the file and fail on each event `[expected]`.
- An existing installation keeps the plugin-only hooks until the user runs the install command once.
- Outside an Archcore project, `session-start` still adds about 1 KB of text to a Codex session, as the plugin hook already does.

## Superseded when

- Codex approves a plugin hook by its declaration, or carries the approval over a plugin update.
- Codex stops reading `hooks.json` from its config directory.
- Codex changes the approval key from the position of an entry to its content, which removes the reason for the empty group.
