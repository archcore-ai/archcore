---
title: "The Plugin Ships No Subagent: the Read-Only Auditor Is Removed"
status: accepted
tags:
  - "agents"
  - "architecture"
  - "component:plugin"
  - "plugin"
---

## Context

In 30 days of Claude Code sessions measured on 2026-12-30, the `review` skill ran in 60 sessions and started the `archcore-auditor` subagent in 4 of them. The agent existed in three hand-kept copies — a Markdown definition, a Codex TOML twin, and a Copilot copy — plus an agent registration in the OpenCode bridge, and the `actualize` track already required the main thread to check every label the agent returned. On 2026-12-31 the owner chose to remove the agent.

## Decision

Removed `archcore-auditor` after plugin 0.19.2 — its Markdown definition, its Codex TOML twin, its Copilot copy, the `agents` pointers in the Cursor and Copilot manifests, and the agent registration in `@plugin/plugins/opencode/src/bridge.ts` and `@plugin/plugins/opencode/src/v2.ts` — so the plugin ships no subagent, and the `review` skill runs every check itself.

## Alternatives Considered

1. Keep `archcore-auditor` as the only subagent, as `remove-the-assistant-agent.adr` decided — rejected because 4 starts in 60 review sessions do not pay for three copies of one definition and a per-host registration path.

## Consequences

Positive:

- `plugin/plugins/archcore/agents/` and `plugin/plugins/archcore/copilot-agents/` no longer exist, and no host manifest carries an `agents` field.
- The OpenCode package registers skills and the MCP server only; `src/agents.ts` was renamed `src/skills.ts` and keeps the frontmatter reader the skills use.
- The Coverage dimension of the agent is Deep check 6 of `@plugin/plugins/archcore/skills/_shared/tracks/actualize.md`, inside the budget of 20 documents and 3 claims per document.

Negative:

- A full audit reads its documents in the context of the main thread, not in a separate context. [expected]
- The `research.gather` gate collects codebase and `.archcore/` material in the main thread.
- A checkout that holds `plugin/plugins/opencode/agents/` from an earlier `pack.sh` run shows that directory as untracked, because its ignore line and its cleanup step were removed.

## Superseded when

- A comparison on at least 20 full audits shows that a delegated read-only agent finds at least 10 percentage points more confirmed drift findings than the `review` skill alone.
- A supported host caps the main thread's context below what a 20-document audit needs.
