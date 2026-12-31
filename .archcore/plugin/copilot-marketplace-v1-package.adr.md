---
title: "Copilot Marketplace Package — A Separate Agent Plugins v1.0.0 Folder Built at Export, Pinned by an Exported-Tree Tag"
status: draft
tags:
  - "architecture"
  - "component:plugin"
  - "copilot"
  - "multi-host"
  - "plugin"
  - "release"
---

## Context

github/awesome-copilot accepts external plugins only through quality gates (`.github/scripts/external-plugins/external-plugin-quality-gates.mjs`, read 2026-12-11). The gates check:

- Agent Plugins v1.0.0 compliance: a root `plugin.json` with the fixed `$schema` and only the fields `$schema`, name, version, description, author, homepage, repository, license, keywords and extensions.
- An Agent Skills lint where each `description` is at most 1024 characters.
- An install smoke test.
- That the manifest version at the pinned ref matches the entry.

The published `plugins/archcore` failed two gates at v0.16.1:

- It has no root v1 manifest; its Copilot manifest is `.plugin/plugin.json` with `agents`, `commands`, `hooks` and `mcpServers` keys.
- The `init` skill description was 1032 characters.

A third problem is the ref. The `vX.Y.Z` tag points at the `dev` source, whose manifests carry `0.0.0`. So a pinned tag can never pass the version check.

Copilot CLI 1.0.94, measured on 2026-12-11 in an isolated `COPILOT_HOME`:

- With a root `plugin.json`, it ignores `.plugin/plugin.json`.
- It loads hooks only from `com.github.copilot/hooks/hooks.json`, agents only from `com.github.copilot/agents/`, and commands only from `com.github.copilot/commands/`.
- It loads skills from `skills/`.
- A root v1 manifest inside `plugins/archcore` would therefore drop the agents, commands and hooks for every existing direct install.

## Decision

- `@scripts/export-plugin.sh` builds a second folder, `plugins/archcore-copilot/`, from the stamped runtime. It holds:
  - `skills/` and `bin/` at the root;
  - no `com.github.copilot/agents/` folder, because `plugin-ships-no-agent.adr` removed `copilot-agents/`;
  - `commands/` as `com.github.copilot/commands/`;
  - `hooks/copilot.hooks.json` as `com.github.copilot/hooks/hooks.json`;
  - a root `plugin.json` with only v1.0.0 fields and the stamped version.
- The package ships no MCP config, per `copilot-mcp-architecture.adr`.
- `plugins/archcore/` and its `.plugin/plugin.json` are unchanged, so existing direct installs keep working.
- `@.github/workflows/release.yml` tags the exported commit on `main` as `plugin-vX.Y.Z`. The awesome-copilot entry pins that tag. The name does not match the `v*` trigger or `check-release-tag.sh`, so it starts no release.
- The `init` skill description is trimmed to 1018 characters. `@plugin/test/structure/skills.bats` caps every description at 1024.
- `@plugin/test/structure/release-blocklist.bats` asserts the package layout, the field set, the stamped version and the absence of MCP config.

Measured on 2026-12-11 with an export at 0.16.2:

- In Copilot CLI 1.0.94, the package installed, the session-start hook fired, and the skills and the `init` command loaded.
- Run locally, the awesome-copilot spec and lint gates passed for the package and failed for `plugins/archcore`.

## Alternatives Considered

1. **A root v1 `plugin.json` inside `plugins/archcore`** — rejected. Copilot would stop reading `.plugin/plugin.json`, so agents, commands and hooks would only load from a namespace directory. That means moving them, or duplicating them inside the one folder that Claude Code, Cursor and Codex also load.
2. **Move the version stamp onto `dev` so `vX.Y.Z` carries real versions** — rejected. It reverses the `0.0.0` placeholder rule that `manifest-version-parity.bats` enforces, and it touches every release.
3. **Pin awesome-copilot to a commit SHA of `main`** — rejected. Every release needs a manual SHA lookup, and the next force-push leaves no named ref.

## Consequences

- One more exported folder. It holds copies made at export, so there is no second source to edit.
- Copilot users who install from awesome-copilot get no MCP server from the plugin, the same as direct installs. Project wiring still applies.
- The `com.github.copilot/` layout rests on one measured CLI version. If a later Copilot CLI reads `.plugin/plugin.json` beside a root v1 manifest, alternative 1 reopens.
- The awesome-copilot entry has to move from `plugins/archcore` at `vX.Y.Z` to `plugins/archcore-copilot` at `plugin-vX.Y.Z`. That move happens after the first release that has this change.

## Superseded when

- Copilot CLI loads agents, commands and hooks from a v1 package without the namespace directory.
- awesome-copilot drops the v1.0.0 field gate, or accepts a manifest under `.plugin/`.