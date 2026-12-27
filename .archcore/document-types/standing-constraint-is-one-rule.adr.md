---
title: "A Settled Statement Becomes One Rule, and an ADR Needs a Rejected Alternative"
status: accepted
tags:
  - "component:cli"
  - "component:plugin"
  - "document-types"
  - "skills"
---

## Context

Field corpora on 2026-12-26 held 272 `adr` documents against 112 `rule` documents, although file context delivers a pathless `rule` ahead of an `adr`. Three texts produced the gap: `decision.classify` sent a standard with no `adr` to `decision.adr` first, the `adr` contract asked for at least two alternatives, and the CLI reported an `adr` with one. A headless agent asked to record "from now on every handler returns a typed error" wrote an `adr` with invented alternatives in 3 of 3 runs. In the same field sessions 96 of 175 `create_document` calls ran without a skill, so the tool description decided the type there.

## Decision

Adopted one document per settled statement (user choice, 2026-12-26). When the user or the evidence names a rejected alternative, the document is an `adr`. Otherwise the document is a `rule` that carries its reason, for a constraint and for a bare choice ("we decided to use X") alike. An accepted `rfc` always becomes an `adr`, because its Motivation names the current state the team rejected. The gate `decision.rule` in `@plugin/plugins/archcore/skills/_shared/tracks/decision.md` creates the `rule` with no `adr` beside it. The `create_document` description in `@cli/internal/mcp/tools/create_document.go` states the same choice and separates the types an agent creates only when the user or a skill asks.

## Alternatives Considered

1. Keep the `adr` first and offer the `rule` as its cascade — rejected because the pair costs a confirmation and two documents for one statement, and the obligation reached the reader only through the second one.
2. Remove the rarely created types — rejected because a type in a separate list costs a description line, while removal breaks the documents that exist.
3. Ask for the alternative when a stated choice names none — rejected because the question costs an exchange for a fact the user left out, and a headless run cannot answer it.
4. A target share for each type — rejected because a share says nothing about whether one document answers a reader's question.

## Consequences

- A standard over an existing local `adr` creates the `rule` that `implements` that `adr`.
- A decision that both rejects an alternative and binds future work stays one `adr`; the standard cascade still offers its `rule` after confirmation.
- The CLI no longer reports an `adr` with one alternative. An alternative without a stated reason is still reported.
- An `adr` the user requests by type with no alternative is created without a question and states that none was named.
- A choice the user states without a reason is still one `rule`, created without a question. Its Rationale states that the user gave none.
- An import records a choice with no recorded reason as a `rule` even over a rejected option, because the `adr` contract needs that reason and an import asks no question.
- The measured effect is in `delta-routing-bench.doc`, section Record bench.
- Existing `adr` documents that hold only a constraint stay as they are.

## Superseded when

- The record bench shows a stated choice with a named alternative recorded as a `rule` in more than 1 of 10 runs.
