---
title: "Report Whether a Written Host Config Can Take Effect"
status: accepted
tags:
  - "cli"
  - "component:cli"
  - "integrations"
---

## Rule

Writing a config file and reporting success is honest only when the host will read it.

1. WHEN `hooks install` finishes writing a host config, the CLI MUST report whether that host can run
   the hooks as written.
2. IF a host cannot run the written hooks, THEN the CLI MUST state that the file was written, state
   why the hooks are inert, and name the action that enables them.
3. WHEN `doctor` inspects a wired host, the CLI MUST apply requirements 1 and 2.
4. WHEN the CLI reports on wired Codex CLI hooks, the CLI MUST take the hook state from the
   `hooks/list` answer of `codex app-server`.
4a. IF Codex gives no `hooks/list` answer, THEN the CLI MUST report the state of the hooks feature
   flag, the Windows limitation, and the `.codex/` trust requirement.
4b. The CLI MUST NOT approve a Codex hook on behalf of the user.
4c. WHILE an approved Archcore hook of the plugin or of the user's hooks file runs for an event, the
   CLI MUST count that event as working, even if another hook for it waits for approval.
5. WHEN the CLI wires Copilot, the CLI MUST report that pre-write context injection is unavailable on
   that host.
6. WHEN the CLI wires Gemini CLI, the CLI MUST report that its tool events come from the published
   reference and are not confirmed against a running host.
7. IF the CLI cannot read a host's configuration to determine the answer, THEN the CLI MUST treat the
   host as unable to run the hooks.
8. The CLI MUST print nothing for a host whose wiring works as installed.
9. A host counts as wired only when its config file holds a hook command archcore wrote. `doctor`
   MUST skip every other host, and MUST NOT claim the wired hosts are healthy when it examined none.
   Requirement 10 is the one exception.
10. IF Codex lists Archcore hooks of the plugin or of the user's hooks file and runs none for an event archcore registers, THEN
   `doctor` MUST report that in a project without archcore-written Codex hooks.
10a. IF the Archcore plugin or its user hooks are installed on Codex and the user config disables the
   hooks feature, THEN `doctor` MUST report the disabled feature in that project.
10b. IF Codex gives no `hooks/list` answer about an installed plugin or its user hooks, THEN the CLI
   MUST name `/hooks` as the place to check.
11. WHEN `archcore update` or `archcore plugin update` updates the plugin on Codex, the CLI MUST
   report each event for which Codex runs no Archcore hook in the current directory.
11a. WHEN `archcore plugin install` leaves an Archcore hook in the Codex user hooks file unapproved,
   the CLI MUST name `/hooks`, even while an approved plugin hook runs for the same event.

## Rationale

Three hosts accept a config file and then do nothing with it, each for a different reason. Codex
keeps hooks behind an experimental flag that is off by default. Copilot's `preToolUse` event carries
only a permission decision, so context emitted there is discarded. Gemini's event names come from a
document rather than a probe.

Reporting "installed" in any of these cases is a claim the user discovers is false weeks later, while
wondering why nothing ever fires. The failure is silent by construction: no error appears anywhere,
because nothing ran.

Requirement 4 asks Codex because Codex skips an unapproved hook, and `codex exec` prints nothing
about it; only the interactive Codex asks for a review at start. The answer took
0.1 to 0.3 seconds on Codex CLI 0.180.0; `codexQueryTimeout` bounds it at 3 seconds. Codex 0.180.0
approves a plugin hook by a hash of the whole plugin, so each plugin update ends the approval, which
is why requirement 11 exists. It approves a hook of the user's hooks file or of a project by the
hook's own declaration, so that approval survives an update. The report on plugin hooks therefore
names `archcore plugin install --agent codex-cli`, which writes the user hooks, as the durable route. Requirement 11a departs from 4c because the
approved plugin hook stops at the next plugin update.

Requirement 7 follows from what the question means. "Can this run?" answered from an unreadable
config is not "yes" — it is "unknown", and the useful default for a diagnostic is the answer that
sends the reader to look.

Requirement 8 keeps the notes readable. A message printed for every host on every install becomes
scenery, and the one host with a real problem stops standing out.

Requirement 9 exists because agent detection answers a different question. `agents.Detect` reports
which hosts the repository uses, from the presence of a `.claude/` or `.codex/` directory — which
says nothing about whether archcore ever wrote hooks into them. Reporting from that list warned about
Codex configuration in a project that had never installed a Codex hook, and printed the green
summary line in a project with no wiring at all. Both describe wiring that does not exist.

## Examples

Good: `Codex CLI: hooks are written but will not run — the hooks feature is experimental and off by default. Enable it with codex --enable hooks ...`. Bad: `✓ Codex CLI hooks installed`, because the file exists and nothing will read it. Also bad: `✓ Wired hosts can act on their hook configs` in a project with no host wired, a claim about an empty set.

## Enforcement

- `@cli/internal/wiring/hooks_effective.go` — `DescribeEffectiveHooks` returns the notes for one agent; an empty result means the wiring works.
- `@cli/internal/wiring/codex_hooks.go` — the `hooks/list` exchange and the Codex notes;
  `@cli/internal/wiring/codex_hooks_test.go` pins each state, the fallback, and the timeout.
- `@cli/internal/wiring/codex_user_hooks.go` — the hooks in the user's Codex hooks file.
- `@cli/internal/wiring/hooks_agents.go` — "is this host wired?" reads the same path map the installers write through, so the two cannot drift.
- `@cli/cmd/hooks.go` and `@cli/cmd/doctor.go` — the callers; `doctor` applies requirement 9 before reporting.
- A host added to `hooksInstallers` without a matching entry in `hookConfigPaths` is never reported
  as wired, and one added without a review of `DescribeEffectiveHooks` reports nothing — which
  requirement 1 permits only when the wiring works as installed.
