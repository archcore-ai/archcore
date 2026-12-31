---
title: "Skill File Structure Standard"
status: accepted
tags:
  - "component:plugin"
  - "plugin"
  - "rule"
  - "skills"
---

## Rule

1. Each skill MUST live at `skills/<name>/SKILL.md`.
2. `<name>` MUST be one of the three canonical command names: `init`, `plan`, `review`, per `plan-opens-review-closes.adr`.
3. Each `SKILL.md` MUST carry a `name` field in its frontmatter.
4. Each `SKILL.md` MUST carry a `description` field in its frontmatter.
5. A `SKILL.md` MUST NOT carry `disable-model-invocation`.
6. Each `description` MUST enumerate its trigger phrases in the form `Activate when X.`
7. Each `description` MUST enumerate its anti-triggers in the form `Do NOT activate for Y (use /archcore:other).`
8. Each `SKILL.md` MUST contain these five sections: a title with a one-line summary, `When to Use`, a routing table or a numbered step sequence with deterministic branches, `Execution`, and `Result`.
9. A creation-oriented skill MUST inline its per-type elicitation — question, sections, `create_document`, `add_relation` — inside the `Execution` section.
10. A flow-style skill MAY load a per-flow reference from `skills/<name>/references/<flow>.md` or `skills/<name>/lib/<mode>.md` on demand.
11. A creation flow MUST call `create_document`.
12. A creation flow MUST NOT call Write or Edit.
13. A `SKILL.md` MUST NOT embed a full document template.
14. A `SKILL.md` MUST reference the MCP server template system in place of an embedded template.
15. A `SKILL.md` MUST NOT exceed 300 lines.
16. A per-flow reference file under `references/` or `lib/` MUST NOT exceed 200 lines.
17. The `plan` skill MUST hold its per-flow logic in `skills/plan/references/<flow>.md`.
18. WHEN a new flow is added to the `plan` skill, the author MUST add a reference file instead of a top-level skill.
19. The `argument-hint` of `plan` and `review` MUST hold one optional free-text placeholder in brackets.
20. An `argument-hint` MUST NOT list a document type slug or a retired mode word.
20a. An `argument-hint` MAY show example phrases of the free text, each a plain-language request such as `'close out the feature'`.
20b. An example phrase in an `argument-hint` MUST NOT be a bare route name or a bare track name.
21. An `argument-hint` flag MUST name a setting, never an entry.

## Rationale

A fixed file location and a fixed section set let a contributor find each kind of guidance without reading the whole skill, and let a batch update touch every skill the same way. `plan-opens-review-closes.adr` fixes the three-command surface, and `four-command-palette.adr` fixes the auto-invocation invariant, so a `disable-model-invocation` flag or a fourth top-level skill breaks routing instead of extending it. `four-command-palette.adr` removed the per-type skill layer, which is why item 9 places per-type elicitation inside `Execution`. Items 13 and 14 exist because an embedded template drifts as soon as the CLI templates change. The trigger and anti-trigger forms in items 6 and 7 are what make model routing between neighboring intents deterministic. Items 19–21 carry `context-driven-routing-beneath-command-grammar.adr`: no first word is a mode, context resolution selects the track, and a gate inside the track selects the document type.

## Enforcement

- Code review during skill development.
- `command-surface-v2.spec` defines the normative contract for skill behavior.
- `plugin-architecture.spec` defines the cross-component invariants.
- `plan-opens-review-closes.adr` fixes the three-command surface, and `four-command-palette.adr` fixes the auto-invocation invariant that item 5 depends on.
- `@plugin/test/structure/command-grammar.bats` checks items 19–21.
- No lint script checks items 1–18 today. A `bin/` lint script is the intended verifier. [assumption] No implementation date is set.
