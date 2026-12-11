---
title: "Pin Git settings that affect machine-read output"
status: draft
---

## What Changed

When a caller parses Git output, pin settings that can change the data on every invocation that produces it.

## Why

User configuration can change a commit selection, a path, or the fields returned to a parser.

## Before

Relative paths, displayed signatures, rename limits and follow behavior could change the path-history answer.

## After

Pass explicit settings on each relevant Git call. Validate returned object names. In fixtures, set a conflicting user preference and check that the lookup still returns the expected commit or move.

## Scope

Use this for machine-read output. Choose settings supported by the minimum Git version. A finite rename limit can still leave a target unknown. See @cli/internal/git/git.go and @cli/internal/git/path_history_test.go.