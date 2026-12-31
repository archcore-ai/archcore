---
title: "An Agreed User Path Stays a Journey Until a Spec Covers It"
status: draft
tags:
  - "component:plugin"
  - "document-types"
  - "skills"
---

## Context

The owner ordered on 2026-12-31 that `journey` be balanced by meaning, layer, track logic, and artifact lifecycle. On v0.20.0, `/archcore:plan` with "the team agreed on a new path, no spec covers it" produced an `accepted` `spec` in 6 of 10 runs on Haiku. The path instrument was named only in the Selection branch of `@plugin/plugins/archcore/skills/_shared/delta-routing.md`. A request that states an agreement took the Present-state entry, and that entry had no row for a user path. A `spec` names what components owe; the agreement named only what the user does.

## Decision

The covering `spec` selects the type of a user path, and the team's agreement selects only its status: `journey` `draft` when wanted, `journey` `accepted` when agreed, and `scenario` once a `spec` covers the path. The Path chain of `@plugin/plugins/archcore/skills/_shared/delta-routing.md` holds the states.

- `sdd.design` reads the `journey` as an upstream document, takes its open questions into the interview, and links the new `spec` to it with `implements`.
- The conductor skips the path instrument when the same invocation designs one `spec` that covers the whole path.
- `closeout.discharge` stays the exit: it offers to remove a `journey` that has a covering `spec` and a `scenario`.
- The `actualize` coverage check reports an `accepted` `journey` that no `spec` implements.

## Alternatives Considered

1. Record an agreed path as an `accepted` `spec`, the measured behavior of v0.20.0 — rejected because the team did not agree on any component obligation, so the `spec` holds invented canon.
2. Write a `journey` for every change of a user path — rejected because a `spec` and its `scenario` written in the same invocation already hold the path, and the `journey` restates it.
3. Bind the `journey` to a `prd` again — rejected because `plan-opens-review-closes.adr` removed that condition: one path needs no product outcome wider than one contract.

## Consequences

Positive:

- A path keeps one document per state, and each state names the event that ends it.
- An agreed path became an `accepted` `journey` in 8 of 8 runs through `/archcore:plan` and 7 of 8 plain runs (Haiku, 2026-12-31).
- An open question about the path reaches `sdd.design` instead of blocking the agreement.

Negative:

- A model can misread a wish as an agreement and create an `accepted` `journey`: 1 of 32 Haiku runs with no word on agreement did so on 2026-12-31. Cases `path-agreed` and `path-wanted` of `@plugin/test/behavioral/fixtures/record-bench.tsv` measure that error.
- A `journey` whose `spec` never arrives stays in the corpus until a review reports it.

## Superseded when

- Reviews reject or remove more than 1 in 3 `journey` documents created through the Path chain.
