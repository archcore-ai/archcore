---
title: "A prd States What Would Prove It Wrong in a Fifth Section, ## Falsification"
status: accepted
tags:
  - "component:cli"
  - "component:plugin"
  - "document-types"
  - "precision"
---

## Context

A `prd` records a target in Goals and Success Metrics — a Today and a Target column in the template that `generatePRDTemplate` in @cli/templates/templates.go returns — but no condition under which the team concludes that the outcome is not happening. On 2026-11-25, 0 of the 3 local `prd` documents state such a condition: a case-insensitive search for "falsif", "wrong if", and "disprove" over their bodies returns no line.

Decision item 1 of `document-types/prd-spec-plan-content-ownership.adr` fixes the `prd` at four sections, and @plugin/plugins/archcore/skills/_shared/prd-contract.md states that a `prd` "carries no other section". A refutation condition therefore has no owning section. The post-write precision check in @cli/internal/advisory/precision.go already reads sections by heading and can read labelled lines in the same way as the `evidence` Locator lines `Address:` and `Access date:`.

## Decision

The `prd` template gains a fifth mandatory section, `## Falsification`, with four labelled lines — `Threshold:`, `Segment:`, `Behavior:`, `Timeframe:` — and the CLI precision advisory reports a missing section, a missing or empty label, a `[… REQUIRED]` placeholder value, and a `Threshold:` or `Timeframe:` value without a digit, without blocking the write.

1. This decision replaces only the section count in Decision item 1 of `document-types/prd-spec-plan-content-ownership.adr`. Every other item of that decision stays in force.
2. The content-kind ownership table in `prd-contract.md` gains one row: the condition that would prove the outcome wrong → `prd`, Falsification.
3. The four labels are English structure tokens per `language-neutral-structure-tokens.adr`. The values are written in the document's language.
4. An `idea` carries the section optionally. When an `idea` carries it, the same check reads it.
5. An `rfc` does not carry the section. A technical proposal often has no user segment, and its Drawbacks and Alternatives sections already hold its counter-case.
6. Whether `Segment:` names a real segment and whether `Behavior:` names an observable action is judged by the composing skill against `prd-contract.md`, not by the CLI.
7. A `prd` written before this decision receives one finding, `missing section: ## Falsification`, on its next write. No write is rejected.

## Alternatives Considered

1. **A `Wrong if` column in the Goals and Success Metrics table.** Rejected: one table cell would hold four facts, and no line-anchored check can split a cell into a number, a segment, a behavior, and a timeframe.
2. **Keep four sections and state the rule in the skill prompt only.** Rejected: `precision-over-coverage.adr` places the mechanical half of a contract in the CLI check, because a prompt-only rule is never verified after the write.
3. **Reject the write when the section is missing.** Rejected: `precision-over-coverage.adr` records that the precision check is advisory and never blocks a write, and a rejection would stop every existing `prd` at its next edit.
4. **Make the section mandatory for `idea` and `rfc` too.** Rejected: the `sdd.frame` gate runs before any metric exists, so a mandatory section would force questions the user cannot answer yet; the `rfc` reason is item 5 of the Decision.

## Consequences

Positive:

- Each `prd` written after the CLI release names a number, a segment, an observable behavior, and a timeframe that would refute it, and the post-write hook names each missing part.
- The check reads four English labels and one digit test, so it gives the same result on a document in any language.

Negative and trade-offs:

- "Mandatory" means a post-write finding. A `prd` without the section is still written.
- The 3 local `prd` documents receive one finding on their next write until an author adds the section. The count in user repositories is unknown. [assumption]
- A plugin newer than the CLI states the section in `prd-contract.md` without the check. Until the CLI release ships, the `sdd.require` exit check, which reads the contract, carries the rule alone.
- The digit test accepts any number. A `Threshold:` of "1 thing" passes the check; its meaning stays with the composing skill.
- The global rule `store-not-method-engine` admits checks on stored content. This decision adds a check and no method. No field corpus has yet shown a `prd` later proved wrong for lack of a stated condition. [assumption]

## Superseded when

- A check that judges the meaning of `Segment:` and `Behavior:` ships, and the label check becomes one part of it.
- Of the first 20 `prd` documents written after the CLI release, fewer than 5 fill all four lines [assumption], which shows that the finding does not change authoring and the section returns to optional.
