---
title: "Use Goldmark to identify Markdown code blocks in new CLI checks"
status: draft
---

## Context

Nested Markdown examples caused false blocking plan findings. A checkbox inside a code block could be mistaken for a completed task.

## Decision

Use CommonMark source spans from `github.com/yuin/goldmark` to identify code blocks in new CLI checks that exclude examples. The CLI introduced v1.8.7 when the release was 40 days old.

## Alternatives Considered

The first implementation used independent line patterns. A later implementation shared a scanner that tracked fence character, length, and indentation. Neither approach reliably distinguished nested examples from document claims.

## Consequences

The checks that call `CodeMask` in @cli/internal/docs/code_mask.go share the parser's interpretation of code blocks; the plan progress parser in @cli/internal/docs/plan_progress.go is one of them. The `machine_path` check and the precision checks of v0.15.13 keep line-based fence scans. Existing specs without `surface` retain the findings defined by the prior release. Commit `842a4277` contains both uses in @cli/internal/advisory/corpus_check.go and @cli/internal/advisory/precision.go.