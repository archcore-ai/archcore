---
title: "One Agent: the Read-Only Auditor Stays, the Assistant Is Removed"
status: accepted
tags:
  - "agents"
  - "architecture"
  - "component:plugin"
  - "plugin"
---

## Context

The plugin shipped two subagents since `add-read-only-auditor-agent.adr`: the read/write `archcore-assistant` and the read-only `archcore-auditor`. The maintainer's Claude Code session logs through 2026-12-29 hold 8 launches of the two subagents together, against 50 calls of the `plan` skill and 52 calls of the `review` skill. No skill ordered a delegation to the assistant: `@plugin/plugins/archcore/skills/plan/SKILL.md` and `@plugin/plugins/archcore/skills/document/SKILL.md` each carried one conditional paragraph on what to pass if the main agent delegated. The maintainer decided on 2026-12-30 that a write subagent no longer earns its upkeep, because the main agent of every supported host writes documents through the same MCP tools.

## Decision

Removed `archcore-assistant` after plugin 0.18.1 — its Markdown definition, its Codex TOML twin, its Copilot copy, and the delegation paragraph in the `plan` and `document` skills — and kept `archcore-auditor` as the only subagent.

## Alternatives Considered

1. **Keep both agents, as `add-read-only-auditor-agent.adr` decided** — rejected because the assistant cost three definition files of 148, 110, and 148 lines plus 16 tests that pinned their wording, while the logs show 8 launches for both agents together.
2. **Remove both agents in one change** — deferred because `@plugin/plugins/archcore/skills/review/SKILL.md` and the `actualize` and `research` tracks hand read-only collection to `archcore-auditor`, so that removal needs those texts reworded first.

## Consequences

Positive:

- The plugin carries 406 fewer lines of agent prompt and 13 fewer lines of skill text.
- One agent definition per host format stays in parity instead of two.
- `[expected]` Document quality does not change, because the main agent already made the writes; no comparison was run.

Negative:

- A user who names `@archcore-assistant` on a host gets an unknown-agent error after the update.
- A multi-document write now always runs in the main context. `[expected]` It uses more of that context than a delegated run; the difference was not measured.
- The "Large or partial results" paragraph is no longer pinned on an agent surface. `@plugin/plugins/archcore/skills/_shared/globals.md` keeps the rule, and `@plugin/test/structure/partial-results.bats` still pins it there.
- No live test covers a subagent that writes an `evidence` document, because no such subagent exists.

## Superseded when

- A comparison on at least 20 multi-document tasks shows that a delegated write agent breaks at least 10 percentage points fewer content-contract checks than the main agent.
- A supported host stops giving its main agent the archcore MCP write tools, so that a write needs a dedicated agent.
