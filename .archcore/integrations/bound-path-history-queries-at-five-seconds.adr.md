---
title: "Bound path-history lookups at five seconds each"
status: draft
---

## Context

A query for a path that never existed can walk the entire history. The previous 500 ms limit could interrupt that walk and leave the path without evidence.

## Decision

The corpus check allows five seconds for each per-path history lookup and each per-commit rename lookup in @cli/internal/git/git.go.

## Alternatives Considered

1. Keeping the 500 ms limit would cut off valid history walks on large repositories.
2. The earlier batch history query coupled independent paths and increased runtime on field corpus A.

## Consequences

An individual history walk can use up to five seconds. The worker pool runs up to eight Git processes concurrently.

When many paths are slow, processing successive groups can take longer than five seconds in total. Other Git queries retain their own deadlines.