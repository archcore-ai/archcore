---
title: "Multi-Host Plugin Architecture — Single Repo for Multiple AI Coding Tools"
status: accepted
tags:
  - "architecture"
  - "component:plugin"
  - "multi-host"
  - "plugin"
---

## Context

The Archcore plugin must work across several AI coding hosts that converged on common open standards during April 2026 research, and analysis showed that about 95% of the plugin's content is host-agnostic — skills, agents, hook scripts, and the stdin-normalization library — leaving only manifests and hooks configs host-specific. Maintaining a separate repository per host would therefore duplicate every skill, agent, and hook script to serve a 5% difference.

The convergence covers the Agent Skills standard at agentskills.io, adopted by Cursor, GitHub Copilot, Codex CLI, Roo Code, Cline, Gemini CLI, Windsurf, JetBrains Junie, and OpenHands; MCP, adopted by all of those plus Amazon Q, Continue.dev, and Zed AI; and markdown agent definitions, adopted by Cursor, GitHub Copilot, Codex CLI, and Gemini CLI. Users of Cursor, Copilot, and Codex CLI needed Archcore integration, and Codex CLI v0.117.0 in March 2026 added a plugin system with a near one-to-one surface to Claude Code, validating the multi-host bet; GitHub Copilot CLI followed as the fourth host.

## Decision

Support multiple AI coding hosts from a single repository, with a shared host-agnostic core and a thin per-host adapter layer that is pure configuration.

The **shared core** is `skills/`, `agents/` in both `.md` and `.toml` variants, `copilot-agents/` holding byte-identical `*.agent.md` copies, `bin/` with the hook scripts and the stdin normalizer, and `commands/` with the slash-command wrappers. Since `plugin-ships-no-agent.adr` the shared core holds no `agents/` and no `copilot-agents/`. The **per-host adapter files** are a plugin manifest, a hooks config, and — where the host can safely run one — an MCP config, none of which carries logic. The plugin **bundles no CLI**: the user installs `archcore` globally from https://docs.archcore.ai/cli/install/, every MCP config names `archcore` as the command resolved through PATH, and the plugin never bundles, downloads, caches, or pins a binary.

The plugin itself lives in the `plugins/archcore/` subdirectory, while the three marketplace catalogs stay at the repo root and point each host's plugin `source` or `path` at that subdirectory. `component-registry.doc` holds the full file inventory. The subdirectory layout is *required* for Codex marketplace discovery, because a catalog `source.path` of `./` is never scanned and the plugin is therefore never discovered there, and it is the canonical layout for Claude Code and Cursor as well. Copilot CLI has no marketplace concept and installs by subdirectory spec, so it needs no fourth catalog. Issue #2 is the report that surfaced the Codex case, and `subdirectory-plugin-layout.adr` extends this decision with the cross-host documentation matrix and the rejected alternatives.

**MCP wiring.** MCP ships plugin-side on exactly two hosts: Claude Code through `.claude.mcp.json` and Codex CLI through `.codex.mcp.json`, each reached only by an explicit `mcpServers` manifest key. No MCP config sits on a filename any host auto-discovers, and `@plugin/test/structure/plugin-mcp-isolation.bats` pins that property. Cursor and GitHub Copilot CLI launch a plugin's MCP child somewhere other than the user's project, so the plugin ships none there. `cursor-mcp-architecture.adr` and `copilot-mcp-architecture.adr` hold the reasons and the wiring.

**Stdin normalization.** Hook scripts source `bin/lib/normalize-stdin.sh`, which detects the host from the stdin JSON structure and exposes a canonical schema of `ARCHCORE_HOST`, `ARCHCORE_TOOL_NAME`, and `ARCHCORE_FILE_PATH`. Detection keys on each host's distinct fields: `tool_name` for Claude Code, `conversation_id` for Cursor, `hookEventName` on legacy Copilot payloads and `toolName` or `toolArgs` on native ones, and `turn_id` for Codex. Codex shares Claude Code's snake_case schema, so its field extraction mirrors that host. The normalizer also folds all three MCP tool namings into one canonical name, so a guard script matches exactly one string rather than three.

## Alternatives Considered

1. **A separate repository per host**, each holding full copies of the skills, agents, and bin scripts — rejected because duplication scales with host count, every skill update must be synced across all repositories, and only about 5% of the content is genuinely host-specific.
2. **A build system generating per-host packages** from a canonical source — rejected because it introduces build tooling to a project that is pure Markdown and shell, because the per-host differences are purely JSON configuration, and because the Agent Skills standard already makes skills work across hosts without transformation.
3. **Symlinks from host-specific directories to a shared source** — rejected because symlinks do not work reliably on Windows, because marketplace systems distribute files rather than symlinks, and because they break when the tree is cloned or copied.
4. **Bundle the CLI inside the plugin as a download-on-first-use launcher** — tried and reverted. It shipped briefly and was removed in plugin v0.4.0 on 2026-05-12, after eight bug classes — offline CI failures, security-patch lag, uneven host support, cache pollution, first-run latency, enterprise friction, version coupling to plugin releases, and more than 2000 lines of launcher and test code — made the zero-setup framing a net loss.
5. **Ship `mcp.json` at the plugin root with `--project ${workspaceFolder}` in `args`**, the canonical Cursor way to register a plugin MCP — rejected because Cursor's interpolation inside plugin-MCP `args` is undocumented and the open feature request implies plugin MCPs do not receive the interpolation that user-config MCPs do. The same shape was reconsidered for Copilot and rejected harder, because #4234 reports the child receives no project path at all, leaving nothing to interpolate.
6. **Ship skills only, with no command wrappers** — rejected because users sometimes want explicit control, and an explicit mode such as `--deep` or `--drift` reads more clearly as a slash-command argument than as inferred intent. Codex has no other way to surface a skill in its `/` menu.
7. **Ship an MCP config inside the plugin for Cursor** — rejected because Cursor 2.5 and later spawn a plugin MCP from the plugin install directory, leaking bundled state instead of the user's workspace, and Cursor's stdio schema has no `cwd` field. The documented path is the user- or project-level config carrying `--project ${workspaceFolder}`.
8. **Keep the Claude MCP config on the auto-discovered filename** — held implicitly until 2026-08-03 on the belief that Claude Code could reach a plugin's MCP config only by convention, and retired by measurement: the manifest accepts a path string, an array, or an inline object, and a real marketplace install with the key and no `.mcp.json` reports the server connected. Keeping the discovered name cost one host outright and left a latent plugin MCP on a second. The transferable lesson is narrow and worth stating — a constraint attributed to the primary host was never measured on the primary host.

**Component rules.** Every skill is auto-invocable, so the model picks the right one from user phrasing. The user-facing palette is the four commands of `four-command-palette.adr` (three since `plan-opens-review-closes.adr`), with no per-document-type, track, or utility skills. Hosts that do not surface skills in their `/` menu, Codex CLI and Copilot, discover them through `commands/*.md` wrappers. A wrapper carries only `description:` frontmatter and a delegate instruction and MUST NOT duplicate workflow logic, so the skill stays the single behavioral source of truth on every host. Agents are the two of `add-read-only-auditor-agent.adr` (none since `plugin-ships-no-agent.adr`). Hooks guard quality and the MCP-only principle. Document operations come from the Archcore CLI through `archcore mcp`.

## Consequences

- Zero skill and agent duplication: both are maintained in one place, and the per-host format variants are copies held byte-identical by tests rather than forks.
- Low per-host cost: a new host requires a manifest of roughly 10–15 lines and a hooks config of roughly 30–40 lines, plus an MCP config where the host can run one. Codex was the first real test at about one developer-day for scaffolding and tests, and Copilot confirmed the estimate.
- The CLI lifecycle decouples: the CLI ships and patches on its own cadence, so a plugin release never gates a CLI security fix or the reverse, with `archcore update` as the user-facing upgrade path.
- The plugin uses only open standards — Agent Skills, MCP, and markdown agents.
- A bug fix in a skill, an agent, or a bin script propagates to every host automatically, because the plugin lives in exactly one place with no per-host copy or symlink to sync.
- MCP reach is explicit per host: no host can pick up a config the plugin did not point at it, because no config sits on a name any host looks for.
- Tradeoff: CLI installation is the user's responsibility, so the expectation that the plugin should just work surfaces when `archcore` is off PATH. `bin/session-start` prints the install command and a documentation link on every fresh session where the CLI is absent, and `plugin-development.guide` documents the session-start lifecycle gotcha that installing mid-session does not reconnect a Claude Code MCP that failed to register.
- Tradeoff: Claude Code's MCP now rests on a single manifest key, since the conventional filename was an independent second route and is gone. Deleting the key costs the primary host every document tool, silently. `@plugin/test/structure/plugin-mcp-isolation.bats` pins it with mutation coverage.
- Tradeoff: hook scripts must handle several stdin JSON formats, mitigated by the centralized normalizer.
- Tradeoff: hook event mapping is imperfect, because hosts differ in both events and semantics. Cursor has no direct SessionStart equivalent and its PreToolUse matcher is `Write` only; Copilot's `postToolUse` carries no matcher, its `preToolUse` timeout fails open, and its `preToolUse` accepts no context field, so the injection guard is not registered there. The mitigation is to use the closest available event per host, declare each gap by name in the coverage tests, and keep the PreToolUse guards far inside their budget.
- Tradeoff: on Cursor and Copilot the plugin is not self-contained, and those users get MCP only after host wiring runs. This is deliberate, and it is why `host-wiring-parity.adr` treats wiring as part of init rather than an extra.
- Tradeoff: subagent formats diverge — Claude Code and Cursor read MD with YAML frontmatter, Codex requires TOML, and Copilot requires the `*.agent.md` extension and therefore its own directory, since that extension would otherwise be picked up as a duplicate by the MD-globbing hosts. `@plugin/test/structure/agents.bats` enforces parity between the MD and TOML bodies and byte-identity between MD and `*.agent.md`. `plugin-ships-no-agent.adr` removed the agent files and this test, which ended the tradeoff.

## Superseded when

- The per-host adapter cost exceeds a manifest plus a hooks config for a new host, which would mean host divergence has outgrown the thin-adapter premise.
- Every supported host launches a plugin-shipped MCP server in the user's project, which would collapse the two-host MCP exception and let one registration serve all four.
