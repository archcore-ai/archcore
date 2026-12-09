---
title: "Mask code examples before checking Markdown claims"
status: draft
---

## What Changed

When adding a check that treats Markdown headings, checkboxes, or mappings as claims, use parser source spans to exclude code examples before matching claims.

## Why

A nested example can contain a checked task. Counting that task as a claim can produce a false blocking plan finding.

## Before

Line patterns matched apparent claims without enough context to identify nested code blocks.

## After

Parse the full document before slicing sections. Exclude example content using the parser's source spans. For a regression test, put a real claim immediately after a nested example. Exercise the check through both inputs without an early return. Verify that the check ignores the example and recognizes the real claim.

## Scope

Apply the pattern to plan tasks and declared targets in @cli/internal/advisory/corpus_check.go and to journal and profile checks in @cli/internal/advisory/precision.go. Preserve promised legacy output. Empty fenced blocks have no content spans. Slicing a section before parsing can discard its enclosing Markdown context.