---
title: "Plugin Delivery: archcore plugin and the init Step"
status: accepted
tags:
  - "cli"
  - "component:cli"
  - "integrations"
  - "update"
---

## Purpose & Scope

This spec defines the plugin-delivery surface: the `archcore plugin` command, the delivery step inside `archcore init`, and the platform installers' call to the command. One engine (`internal/plugin`) performs install, update, removal, and status per host; the plugin-update step of `archcore update` (`updating-the-plugin.spec`) runs the same engine's update action. Dependents: `@cli/install.sh`, `@cli/install.ps1`, `@cli/cmd/init.go`, `@cli/cmd/update.go`, the host registry in `internal/agents/`, the host CLIs, and the `archcore-ai/archcore` repository.

Out of scope: the unattended update policy and the MCP background trigger — neither reaches this surface; the per-host hook and MCP wiring itself, which `archcore init` performs as today. For `archcore init`, this spec decides only which hosts an interactive run selects.

## Surface

- Commands: `archcore plugin install|update|remove|status [--agent <id>] [--project <path>]`.
- Platform installer: after installing the CLI, `install.sh` and `install.ps1` call `archcore plugin install --agent <id>` for each Claude Code, Codex CLI, GitHub Copilot CLI, and OpenCode executable already on `PATH`. They use the newly installed binary and user scope. They skip plugin setup in CI, with `ARCHCORE_SKIP_PLUGIN_INSTALL`, or when the binary has no installer mode. A binary has installer mode when `archcore plugin install --help` names `ARCHCORE_PLUGIN_INSTALLER`; v0.10.10 has `plugin install` without installer mode. A binary covers OpenCode in installer mode when the same help contains `Installer mode covers OpenCode`; v0.14.3 and older do not.
- Engine shape: one pure planning function (host evidence → per-host actions) and one executor. Entry points differ only in which actions they select and how they word output.
- Selection screen: init's agent multi-select, opened on every interactive run without `--agent`; a host `agents.Detect` finds in the project arrives pre-checked (`resolveAgents` in `@cli/cmd/init.go`). The five plugin-capable hosts are marked inside that same list; no separate screen and no second prompt exist.
- Init integration: selecting a host in that multi-select is the consent for that host — hooks, MCP config, and the plugin arrive together.
- Frozen identifiers: repository `archcore-ai/archcore`, marketplace `archcore-plugins`, plugin id `archcore@archcore-plugins` (`plugin-cli-compatibility.rule`, requirement 11).
- Host evidence: the host CLI on `PATH` (`exec.LookPath`), the host's read-only plugin listing, and the on-disk registries named in the update-step spec. A listing shows the plugin under the definition in the Surface of `updating-the-plugin.spec`, which requirements 9 and 25 below read: a registered marketplace with nothing installed under it is not a plugin.
- OpenCode evidence: OpenCode 1.x has no listing command, and on 2.x only the update step reads `opencode plugin list` (`updating-the-plugin.spec`), because that listing can start an OpenCode service. For every verb the `plugin` array of `.opencode/opencode.json`, `.opencode/opencode.jsonc`, `opencode.json`, or `opencode.jsonc` stands as its listing (`@cli/internal/plugin/project_config.go`). The CLI reads these files in the project root and in each parent directory up to the root of the git working tree, because OpenCode loads config from those directories and `opencode plugin` writes into `.opencode/` at that root (`packages/opencode/src/plugin/install.ts`, OpenCode 1.18.34). Outside git, the CLI reads the project root alone. An entry `@archcore/opencode-plugin`, `@archcore/opencode-plugin@<version>`, or a `[spec, options]` pair with either spec shows the plugin. A config file that exists but cannot be read leaves the listing unanswered. The CLI also reads the global config (`$OPENCODE_CONFIG_DIR`, else `$XDG_CONFIG_HOME/opencode`, else `~/.config/opencode`), and reads both the 1.x `plugin` key and the 2.x `plugins` key with its `{package}` entries. The CLI reads the major version from `opencode --version`; an unknown version counts as 1.x. The CLI reads these JSONC files and never writes them.
- Timeouts: 30 s per host command, 120 s for the whole delivery step [assumption] — the same pairing as the update step. The seam is `@cli/internal/git/git.go` with stderr captured.
- Claude Code auto-update key: `extraKnownMarketplaces["archcore-plugins"]` with `"autoUpdate": true` in `~/.claude/settings.json` — documented Claude Code behavior; the host then refreshes the plugin in the background after session start.

Per-host install actions:

| Host | Install action | Verified |
|---|---|---|
| Claude Code | `claude plugin marketplace add archcore-ai/archcore`, then `claude plugin install archcore@archcore-plugins` (user scope by default); then merge the `autoUpdate: true` marketplace entry into `~/.claude/settings.json` | Commands verified 2026-08-12/15; already-registered marketplace tolerance [assumption] |
| GitHub Copilot | `copilot plugin install archcore-ai/archcore:plugins/archcore` | Command form verified; the `plugins/archcore` subpath matches the repository layout [assumption until first run] |
| Codex CLI | `codex plugin marketplace add archcore-ai/archcore --sparse .agents/plugins --sparse plugins/archcore`, then `codex plugin add archcore@archcore-plugins`; then write the Archcore hooks into the Codex user hooks file, `$CODEX_HOME/hooks.json` or `~/.codex/hooks.json` (`@cli/internal/wiring/codex_user_hooks.go`; nothing on Windows, where Codex runs no hooks) | Hooks file: run live on Codex CLI 0.180.0 on 2026-12-23. Commands: verified 2026-08-12; `--sparse` added 2026-10-26. Without sparse paths, Codex clones the whole repository with `dev` and every tag (17 MB), and its 30 s clone timeout fails on a slow link. With them it clones without file contents and checks out the two paths (1.1 MB, `codex-rs/core-plugins/src/marketplace_upgrade/git.rs`). `--sparse` exists since the first `codex plugin marketplace` command (openai/codex `f9a8d1870`, 2026-04-11). |
| Cursor | none — print the UI instruction (Marketplace or `/add-plugin`) | UI-only per cursor.com/docs/plugins |
| OpenCode | The entry goes into the global config (`~/.config/opencode/opencode.json`), as OpenCode npm plugins usually install. 1.x: `opencode plugin -g @archcore/opencode-plugin`; removal is a printed note. 2.x: `opencode plugin add @archcore/opencode-plugin`; removal runs `opencode plugin remove @archcore/opencode-plugin`. No command needs a project, and none runs with a working directory of its own | 1.x: read from the OpenCode 1.18.34 source (`packages/opencode/src/cli/cmd/plug.ts`); not run live [assumption]. 2.x: `opencode plugin add` run live on 2.1.4 on 2026-10-27 outside a project, without a terminal: exit 0, entry written under `plugins` in the global config |

Roo Code, Cline, and Gemini CLI have no plugin. Removal runs the host's own uninstall (`copilot plugin uninstall archcore`, `codex plugin remove archcore@archcore-plugins`; Claude Code equivalents [assumption]) and removes the `autoUpdate` entry and the Codex user hooks this surface wrote. OpenCode 1.x has no uninstall command, so its removal is a printed note to delete `@archcore/opencode-plugin` from the `plugin` array. OpenCode 2.x removal runs `opencode plugin remove @archcore/opencode-plugin`.

## Normative Behavior

1. WHEN `archcore init` builds its host selection, the CLI MUST mark every plugin-capable host and state on the selection screen that selecting it also installs the Archcore plugin.
2. WHEN the selection marks Codex CLI, GitHub Copilot, or OpenCode, the marking MUST name the install as machine-level, not project-level.
3. WHEN the user selects a plugin-capable host in an interactive init, the CLI MUST run that host's install action after wiring, with no second prompt.
4. IF a host was not selected, THEN init MUST NOT install its plugin.
5. WHEN a selected host is Cursor, the CLI MUST NOT run a host command.
6. WHEN init runs non-interactively with `--agent <id>`, the flag carries the consent, the same way it carries init's wiring consent today (`@cli/cmd/init.go`).
7. WHILE init runs non-interactively without `--agent`, the CLI MUST NOT run any plugin install; it MUST print the per-host commands instead.
8. WHILE a CI variable is set, init MUST NOT run any plugin install; it MUST print the per-host commands instead.
9. WHEN a host's listing already shows the Archcore plugin, the install action MUST report it as already installed and leave the plugin unchanged.
10. WHEN a user types `archcore plugin install`, `update`, or `remove`, the CLI MUST treat the typed command as consent for every host it targets.
11. WHILE a direct `archcore plugin` invocation is non-interactive, the CLI MUST run it exactly as in an interactive session.
12. WHEN `archcore plugin install` runs for Claude Code, the CLI MUST use user scope unless `--scope project` was passed.
13. WHEN `--scope project` writes into `.claude/settings.json`, the CLI MUST print that the committed file delivers the declaration to every teammate.
14. WHEN a Claude Code install succeeds, the CLI MUST merge the `autoUpdate: true` marketplace entry into `~/.claude/settings.json`, preserving unknown fields.
14a. WHEN a Codex CLI install succeeds or finds the plugin present, the CLI MUST add each missing Archcore hook as the last entry of its event in the Codex user hooks file.
14b. WHEN `archcore plugin remove` targets Codex CLI and the plugin's own removal did not fail, the CLI MUST delete only the entries whose every command is an Archcore hook.
14c. IF another entry follows a deleted Codex hook, THEN the CLI MUST leave an empty group in its position.
14d. The update action MUST NOT write the Codex user hooks file.
15. WHEN this surface installed or updated a plugin, the duplicate-hook notice of `plugin-cli-compatibility.rule` requirement 4 MUST carry wording adjusted for a self-caused install.
16. `archcore plugin status` MUST report per host: the evidence found, the plugin's presence per the host's listing when the CLI is on `PATH` and per the on-disk registry otherwise, and the version when the host reports one.
17. `archcore plugin remove` MUST undo what this surface wrote and MUST run the host's own uninstall when the host CLI is present.
18. IF an attempted host action fails on a direct `archcore plugin` invocation, THEN the command MUST exit nonzero.
19. A host skipped for missing evidence MUST NOT fail a direct invocation.
20. WHEN `archcore plugin status` prints its report, the command MUST exit zero.
21. The plugin-delivery surface MUST NOT send a telemetry event in this release.
22. The plugin-delivery surface MUST NOT attempt privilege elevation.
23. WHEN a host's CLI is absent and that host's registry names the plugin, the CLI MUST report it as installed.
24. WHEN Cursor's registry names the plugin, the CLI MUST report it as installed rather than print the UI instruction.
25. WHEN a listing ran and does not name the plugin, `archcore plugin remove` MUST skip that host silently.
26. WHEN a mutating action succeeded, the CLI MUST print the self-caused notice exactly once per invocation.
27. IF the step bound elapses before a host is reached, THEN an install-carrying entry point MUST print that host's commands.
28. IF the step bound elapses before a host is reached, THEN an update-carrying entry point MUST print nothing for that host.
29. WHEN `archcore init` runs interactively without `--agent`, the CLI MUST open the selection screen before wiring any host.
30. WHEN detection finds a host in the project, the CLI MUST pre-check that host on the selection screen.
31. IF the user unchecks a pre-checked host, THEN init MUST NOT wire that host in that run.
32. WHILE init runs non-interactively without `--agent`, the CLI MUST wire every detected host without a screen.
33. WHEN a platform installer finds a supported host CLI on `PATH`, it MUST call the new binary's direct plugin install action for that host after installing the binary.
34. WHEN a platform installer calls the plugin install action, it MUST set `ARCHCORE_PLUGIN_INSTALLER=1`.
35. WHILE `ARCHCORE_PLUGIN_INSTALLER=1`, the CLI MUST append each host's non-interactive flag to the host commands.
36. WHILE `ARCHCORE_PLUGIN_INSTALLER=1`, IF the run leaves a host named by `--agent` without the plugin, THEN `archcore plugin install` MUST exit nonzero.
37. WHILE `ARCHCORE_PLUGIN_INSTALLER=1` without `--agent`, IF the run leaves a host with a planned install run without the plugin, THEN `archcore plugin install` MUST exit nonzero.
38. WHILE `ARCHCORE_PLUGIN_INSTALLER=1` without `--agent`, `archcore plugin install` MUST NOT fail for a host whose CLI is absent from `PATH`.
39. WHILE `ARCHCORE_PLUGIN_INSTALLER=1` without `--agent`, `archcore plugin install` MUST NOT fail for a host whose install is UI-only.
40. IF a platform installer's direct plugin action fails, THEN the installer MUST print the host-specific retry command.
41. IF a platform installer's direct plugin action fails, THEN the installer MUST exit nonzero after it has tried the other detected hosts.
42. IF `archcore plugin install --help` does not name `ARCHCORE_PLUGIN_INSTALLER`, THEN the platform installer MUST skip the plugin step with a warning.
43. WHEN the CLI runs or prints an OpenCode command, the CLI MUST NOT address a project directory.
44. IF a run resolves no project root that carries `.archcore/`, THEN the CLI MUST still plan OpenCode from the global config alone.
45. WHEN `archcore plugin remove` finds the OpenCode plugin on 1.x or an unknown version, the CLI MUST print the removal note, not a host command.
46. WHILE `ARCHCORE_PLUGIN_INSTALLER=1`, the CLI MUST read the global OpenCode config alone, not a project config of the directory the installer started in.
47. IF `archcore plugin install --help` lacks `Installer mode covers OpenCode`, THEN the platform installer MUST skip OpenCode with a notice.
48. WHILE OpenCode's CLI is absent, `archcore plugin install` MUST print the OpenCode install command, as for every other host with a CLI.
49. WHEN `archcore plugin remove` finds the OpenCode plugin listed on OpenCode 2.x, the CLI MUST run `opencode plugin remove @archcore/opencode-plugin`.
50. IF the platform installer skips OpenCode under requirement 47, THEN that skip MUST NOT fail the installer.

## Constraints & Invariants

- Constraint: the unattended update policy and the MCP trigger MUST NOT reach this surface.
- Constraint: `archcore plugin` MUST carry the `--project` flag like every project-aware command; only `--scope project` writes and the OpenCode project-config evidence consume the resolved root, and the command MUST NOT join `rootlessCommands` (`@cli/cmd/project_root_flag_test.go`).
- Constraint: WHEN `--agent` names an agent without a shipping plugin, the error MUST name only the five supported hosts — `claude-code`, `cursor`, `codex-cli`, `copilot`, `opencode` — not the full registry.
- Constraint: reads of host plugin state stay inside the plugin surface per `plugin-cli-compatibility.rule` requirement 3; no behavior outside it may change.
- Constraint: a delivery failure MUST NOT fail `archcore init`, and MUST NOT change its exit code. Requirement 18 binds the direct command, not the init step.
- Constraint: the delivery step MUST complete within its 120 s bound; requirement 27 governs the hosts it did not reach.
- Constraint: removal treats an unparseable settings file as nothing to remove. Requirements 6 and 7 of Failure Behavior follow from that: rewriting the file fresh would discard content the CLI never wrote.
- Constraint: the engine MUST use the three frozen identifiers exactly; requirement 11 of the compatibility rule binds them.
- Constraint: version pinning is not available — a marketplace install takes the latest plugin; the plugin's own minimum-CLI gate is the only version guard.
- Invariant: consent is carried by an explicit host selection — a checked host in the interactive screen, a host named with `--agent`, a typed `archcore plugin` verb, or a platform installer invocation that states it will install plugins for host CLIs already on `PATH`. No plugin installs on any other path.
- Invariant: a host detected without a screen is not a consent. A non-interactive `archcore init` without `--agent` on a project that carries `.claude/` or `.codex/` wires the detected host, installs nothing, and prints one hint naming `archcore plugin install`; an interactive run reaches the screen instead, where a pre-checked host becomes a consent only when the user confirms the selection with it checked.
- Invariant: install is idempotent — a rerun of `archcore init` over an installed plugin reports it and leaves the plugin unchanged, so repeated inits never re-install. A Codex rerun adds the user hooks only when they are missing.
- Invariant: `archcore update`'s plugin step and `archcore plugin update` produce identical per-host actions — one planner, one executor, two entry points. The plan/execute split makes the invariant a plan-comparison test, not a convention.
- Invariant: for a selected host, the hook and MCP wiring `archcore init` performs is unchanged by this surface; on an interactive run the selection screen decides which hosts are wired.

## Failure Behavior

1. IF a host CLI is absent at install time, THEN the CLI MUST print that host's exact install command and continue.
2. IF a host command exits nonzero or times out, THEN the CLI MUST print the exact command it ran and continue.
3. IF the `autoUpdate` merge into `~/.claude/settings.json` or the write of the Codex user hooks fails, THEN the CLI MUST report it and MUST NOT undo the completed install.
4. IF the settings file is invalid JSON, THEN the CLI MUST back it up as `.bak` before writing (`backup-invalid-configs.adr`).
5. IF `archcore plugin remove` cannot reach a host CLI, THEN the CLI MUST print the exact uninstall command and continue.
6. IF the settings file is invalid JSON, THEN `archcore plugin remove` MUST report it and stop.
7. IF the settings file is invalid JSON, THEN `archcore plugin remove` MUST NOT write a backup.

## Conformance

An implementation is conformant when a plugin installs only behind an explicit host selection — a checked host, an `--agent` flag, or a typed `archcore plugin` verb; the selection screen opens on every interactive run with detected hosts pre-checked, names the plugin install, and marks machine-level hosts; an unchecked host is neither wired nor installed in that run; `--yes` without `--agent` and CI environments print commands and run nothing; a rerun over an installed plugin is a reported no-op; Claude Code defaults to user scope and gains the `autoUpdate: true` entry; Codex CLI gains the user hooks without moving another tool's entry; every failure prints the exact command; the init step never changes init's exit code while the direct command reports its failures with a nonzero exit; and all entry points share one planner and one executor.

Given an interactive `archcore init` on a project that carries `.claude/`, on a machine with `claude` on `PATH`, when the selection screen opens with Claude Code pre-checked and the user confirms it, then the CLI wires the host, installs `archcore@archcore-plugins` at user scope, merges the `autoUpdate: true` entry, and prints the adjusted duplicate-hook notice — with no second prompt.
