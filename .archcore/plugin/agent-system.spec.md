---
title: "Agent Specification — the Read-Only Auditor"
status: accepted
tags:
  - "agents"
  - "component:plugin"
  - "plugin"
---

## Purpose & Scope

Since `plugin-ships-no-agent.adr` (2026-12-31) the plugin ships no agent. This specification binds no shipped file. The text below records the contract of the removed `archcore-auditor`.

This spec defines the contract for the Archcore plugin's one subagent, the read-only `archcore-auditor`, across every host that loads it. Normative for the agent definition, its per-host file formats, its system prompt, tool restrictions, invocation triggers, and domain expertise. Depended on by every host loader and by `@plugin/test/structure/agents.bats`. `remove-the-assistant-agent.adr` records why the read/write `archcore-assistant` no longer ships, and `subagent-knowledge-tree-bootstrap.adr` is authoritative for the mandatory preamble. Out of scope: skills, which `command-surface-v2.spec` governs.

## Surface

**Definitions.** An agent is one definition, shipped in the format each host's loader accepts. Content is identical across formats; only the container differs. Canonical source, removed on 2026-12-31: `@plugin/plugins/archcore/agents/archcore-auditor.md`.

The MD file is canonical. The Codex TOML adds `sandbox_mode` and `disabled_tools[]` and keeps its body in parity. The Copilot `.agent.md` copy is byte-identical, and Copilot derives the agent id from its filename.

Copilot's copies sit in a directory of their own rather than beside the originals. Its loader accepts only the `*.agent.md` extension, and that extension still matches the `*.md` glob Claude Code and Cursor use, so a sibling copy would give both hosts two files declaring the same `name:`. The TOML variants never had this problem, because their extension is foreign to every md-globbing host.

**Runtime knobs.** Declared in the definition's frontmatter, referenced here rather than reproduced.

| Agent | Role | model | maxTurns | background |
|---|---|---|---|---|
| `archcore-auditor` | documentation health checks with no mutation capability | sonnet | 40 | yes |

`maxTurns` counts API round-trips, not documents, and an omitted key removes the ceiling rather than restoring a default. The budget is 40 because an audit reads the whole corpus one document at a time. The TOML variant carries no equivalent key: Codex bounds its own run.

**MCP tool naming.** The same MCP server appears under three names depending on registration: `mcp__archcore__*` (project `.mcp.json`), `mcp__plugin_archcore_archcore__*` (plugin-bundled on Claude Code), and the flat `archcore-<tool>` (Copilot, which joins server and tool with a hyphen). Every allow-list and deny-list in an agent file carries all three. The asymmetry matters: an allow-list missing a name loses a capability, while the auditor's TOML **deny**-list missing a name silently grants the read-only agent the power to mutate.

**Tool access.** The auditor holds only `list_documents`, `search_documents`, `get_document`, and `list_relations` plus Read, Grep, and Glob. It holds no Write, Edit, or Bash.

**Invocation triggers.** The host invokes `archcore-auditor` when the user asks for an audit, health check, or review; when the user asks what is missing or what needs attention; proactively after a batch of documents has been created; before a release or milestone; or to check documentation against current code.

**Domain knowledge.** The agent covers all 23 document types on a supporting engine across the three categories — knowledge (`adr`, `rfc`, `rule`, `guide`, `doc`, `spec`, `evidence`, `scenario`), vision (`prd`, `idea`, `plan`, `rnd`, `research`, `journey`, `mrd`, `brd`, `urd`, `brs`, `strs`, `syrs`, `srs`), and experience (`task-type`, `cpat`) — including each type's purpose, its trigger, its required sections, and its differentiation from similar types. It covers three coexisting requirements tracks: product (idea → prd → plan), sources (mrd + brd + urd → prd), and ISO 29148 (brs → strs → syrs → srs). It covers the engine-supported relation vocabulary. The legacy relations are `implements` (source fulfills target), `extends` (source builds on target), `depends_on` (source requires target), and `related` (general association). The research vocabulary release adds `supports`, `contradicts`, and `supersedes`; @plugin/plugins/archcore/skills/_shared/research-compatibility.md gates those types, filters, and edges. The actor-subject vocabulary release adds `scenario` and `journey` with no new relation value; @plugin/plugins/archcore/skills/_shared/actor-subject-compatibility.md gates those two names.

**Output contract.** `archcore-auditor` returns a structured report with Audit Summary (counts, issue totals), Critical Issues (broken references, misleading content), Warnings (quality gaps), Code-Document Correlation (documents referencing source paths where code changed after the document was last modified), Info (suggestions), and Recommendations (prioritized actions).

## Normative Behavior

1. The agent MUST call `list_documents` and `list_relations` in parallel as the first tool calls of every invocation, before any domain action.
2. WHEN every inventory page and the relation graph return, the agent MUST summarize categories, common tags, recent accepted decisions, and draft plans before proceeding.
3. The agent's system prompt MUST carry a `# First Step — Bootstrap Knowledge Tree` section as the first content section after the YAML frontmatter.
4. That preamble MUST cross-reference `subagent-knowledge-tree-bootstrap.adr` for the rationale.
5. That preamble MUST cross-reference `remove-skill-verify-mcp-preamble.cpat`, so the section is not removed by analogy with the retired MCP-verification preamble.
6. The agent MUST perform every `.archcore/` operation through an MCP tool.
7. The agent MUST list every MCP tool it uses under the three namings defined in Surface.
8. WHEN choosing a document or relation type to recommend, the agent SHOULD explain its reasoning.
9. `archcore-auditor` MUST NOT create, update, or delete a document.
10. `archcore-auditor` MUST perform the full bootstrap with no exception, because an audit without the graph produces incomplete findings.
11. `archcore-auditor` MUST return a structured audit report rather than free-form commentary.
12. `archcore-auditor` SHOULD cross-reference documentation against code through Read, Grep, and Glob.
13. `archcore-auditor` SHOULD compare document path references against the scoped diff and git history supplied by its caller.
14. WHEN correlating documents with code, `archcore-auditor` SHOULD prioritize specs, ADRs, and guides describing specific modules.
15. WHEN `list_documents` returns `truncated: true`, the agent MUST request the next page with `offset` increased by `returned`.
16. IF a truncated page returns zero documents, the agent MUST report the inventory as incomplete before drawing inventory-based conclusions.
17. BEFORE delegating research work, the caller MUST supply the current invocation's vocabulary probe results.
18. BEFORE delegating research, relation, or audit work, the caller MUST supply the absolute plugin root.
19. IF git history is unavailable to the auditor, the auditor MUST label the affected drift check as unverified.
20. The auditor MUST apply the connected engine's type-specific status conventions, including evidence drafts awaiting a second reader and permitted provenance placeholders.
21. The agent definition MUST declare `maxTurns` as a positive integer.
22. The caller MUST NOT present a partial agent result as a finished report.
23. WHEN the agent judges a relation, the agent MUST read `skills/_shared/relation-authoring.md` under the caller-supplied absolute plugin root.
24. IF the caller supplied no plugin root, THEN `archcore-auditor` MUST label every relation finding as unverified.

## Constraints & Invariants

- Constraint: an agent system prompt MUST NOT exceed 2000 lines.
- Constraint: an agent MUST NOT modify a file by any means.
- Constraint: a format variant exists only where a host's loader requires one. Variants are copies, not forks: no host-specific instruction may enter one (`host-adapter-contract.spec`).
- Invariant: `archcore-auditor` holds zero write tools, enforced by the tool allow-list and by the TOML deny-list.
- Invariant: the agent checks for an existing document before suggesting creation.
- Invariant: the first tool calls of every invocation are `list_documents` and `list_relations`, with no exception.
- Invariant: the system prompt carries the bootstrap section with both cross-references and with the synthesis anchor literal `recent accepted decisions` present.
- Invariant: every agent in `agents/*.md` has a byte-identical `copilot-agents/<name>.agent.md` counterpart.
- Invariant: no Copilot-only tool entry exists without its canonical twin.

## Failure Behavior

1. IF the MCP server is unavailable, THEN the agent MUST inform the user and exit without further tool calls.
2. IF a document read fails, THEN the agent MUST report the error and continue with the remaining checks.
3. IF a relation target does not exist, THEN the agent MUST report the unresolved relation to the caller.
4. IF an agent stops at its `maxTurns` ceiling, THEN the caller MUST continue that same agent or narrow the task.

A restart is the wrong recovery from item 4: it repeats the bootstrap and spends the new budget on work already done.

## Conformance

An agent is conformant when:

1. It resides at `agents/<name>.md` with the required frontmatter, and every format variant its hosts require exists: `agents/<name>.toml` for Codex and `copilot-agents/<name>.agent.md` for Copilot.
2. Its tool list matches the tool access rule in Surface exactly, under all three MCP namings.
3. Its system prompt covers the domain knowledge above.
4. It satisfies the normative behavior above.
5. `archcore-auditor` produces no mutation.
6. Its system prompt carries the `# First Step — Bootstrap Knowledge Tree` section with both cross-references and the grep-able anchor literal `recent accepted decisions`.
7. @plugin/test/structure/agent-contracts.bats asserts the required read-tool set, MD/TOML instruction and description parity, pagination, relation-procedure handoff, and auditor evidence constraints.
8. `@plugin/test/structure/agents.bats` asserts the bootstrap preamble, the synthesis anchor, the three-way tool naming, and byte-identity of the Copilot copy.
