---
title: "Acme spec created with a surface argument"
status: draft
---

## Purpose & Scope

This specification is normative for [subject] — [one-line statement of what it is].

Depended on by: [external code, teams, UI surfaces, or sibling modules].

Out of scope: [adjacent concerns covered elsewhere, with a pointer].

## Surface

What dependents see of the subject. Reference source definitions with @-notation
(@path/to/file) — do NOT copy interface, type, or struct bodies; copies go stale.

- [Interface / entry point]: @path/to/file — [what it represents, who consumes it]
- [Part / state / field-driver — for feature subjects]: [field] drives [behavior]
- States: [state1 → state2 → ...] (include only if the subject is stateful)

Use a code block ONLY where the exact textual format is itself normative
(HTTP endpoint shape, CLI flag grammar, wire format).

## Normative Behavior

Numbered EARS-shaped requirements with BCP 14 keywords (MUST / SHOULD / MAY,
uppercase only — RFC 2119 + RFC 8174). Keep MUST sparing: interoperation or
harm prevention only. Strict EARS:

- Active voice with an obligated subject — never a subjectless passive
  ("tokens MUST be rotated" obligates no component).
- One numbered line = one requirement = one modal keyword (MUST NOT counts
  as one); split "MUST X and MUST NOT Y" into two numbered lines.
- Event responses (command invoked, request received, state change) open
  with "WHEN [trigger]," — the event is the trigger, never the subject.

1. The [subject] MUST [response].
2. WHEN [trigger], the [subject] MUST [response].
3. WHILE [state], the [subject] SHOULD [response].

## Constraints & Invariants

Plain BCP 14 statements (no EARS clauses needed here).

- Constraint: [hard limit] — [rationale]
- Invariant: [condition that MUST always hold]

## Failure Behavior

Error and edge conditions with the observable outcome of each: response and
recovery semantics (retriable? idempotent? timeout?) and degradation on bad,
empty, or missing input or on dependency failure. Same notation and rules.

1. IF [undesired condition], THEN the [subject] MUST [observable outcome].
2. WHEN [dependency] fails, the [subject] MUST [degradation behavior].

## Conformance

An implementation conforms when it satisfies all MUST requirements, all
invariants, and all failure rules above.

Optionally close with ONE non-normative example (<= 5 lines, Given/When/Then)
anchoring the most load-bearing behavior:

```txt
Given [initial state]
When [action]
Then [expected outcome]
```
