---
title: "Acme prd example"
status: draft
---

## Vision

One to three sentences: the product or feature, and the result it produces.

## Problem Statement

The situation today, what it costs, and who carries that cost. Name the
beneficiary — a role, a team, or a segment, not "users" in general.

- [What happens today]: [its cost, with a number, or marked [assumption]]
- [What happens today]: [its cost, with a number, or marked [assumption]]

## Goals and Success Metrics

Each metric carries units and a value; where no measurement exists yet, mark
the figure [assumption].

| Goal | Metric | Today | Target |
|------|--------|-------|--------|
| [outcome] | [what is measured, with units] | [value] | [value] |
| [outcome] | [what is measured, with units] | [value] | [value] |

## Requirements

Numbered outcomes this product owes: what it must achieve, for whom, at what
threshold. One outcome per line. State the result, not the mechanism.

1. [Who] [reaches what result].
2. [Who] [reaches what result].
3. [Who] [reaches what result].

## Falsification

State what would prove this prd wrong. Threshold is a number with units, for
example "fewer than 30% of exports finish by email". Segment is a named role,
team, or segment. Behavior is the observable action of that segment. Timeframe
is a period with a number, for example "6 weeks after release".

Threshold: [THRESHOLD REQUIRED]
Segment: [SEGMENT REQUIRED]
Behavior: [BEHAVIOR REQUIRED]
Timeframe: [TIMEFRAME REQUIRED]

Keep out of a prd — each belongs to a linked document:

- EARS clauses and BCP 14 modals (MUST / SHOULD / MAY) -> spec, Normative Behavior
- Interfaces, signatures, states, field-driven rules -> spec, Surface
- Error, edge, and degradation handling -> spec, Failure Behavior
- Phases, tasks, milestones, delivery dates -> plan, Tasks
- Rejected alternatives and why -> adr, Alternatives Considered

Optional sections, when they carry content: `## Out of Scope`,
`## Dependencies`, `## Clarifications`.

Scope rule: one prd covers one unit of product decision — a whole product or a
single feature. A feature-scoped prd uses these same five sections at a target
of 40 lines or fewer. A product-level prd links each feature-scoped prd it
covers through an `implements` relation.
