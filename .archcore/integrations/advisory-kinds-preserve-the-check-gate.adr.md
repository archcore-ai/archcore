---
title: "Keep size and journal findings advisory"
status: draft
---

## Context

The earlier spec-surface constraint excluded every new corpus check kind. The field audit found oversized documents and revision journals that the corpus report could not identify.

## Decision

The field-audit amendment permits `oversize` and `journal` as advisory findings while preserving the existing set of blocking kinds.

## Alternatives Considered

1. Keeping the previous constraint would leave both findings out of the corpus report.
2. Counting either finding toward the merge gate would change the exit verdict for a branch that added only advisory findings.

## Consequences

The corpus report identifies both conditions. A branch whose only new findings are size or journal findings exits successfully, as tested in @cli/internal/advisory/corpus_delta_test.go.

The gate leaves review and cleanup of those findings to the reviewer.