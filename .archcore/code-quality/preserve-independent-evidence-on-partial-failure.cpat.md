---
title: "Preserve independent evidence when a lookup fails"
status: draft
---

## What Changed

When one lookup establishes a fact and another enriches it, track their outcomes separately.

## Why

A rename lookup can fail after a path lookup has already identified the commit that touched the path.

## Before

Treating the whole lookup as one result could discard a verified commit or assign another path’s evidence to it.

## After

Retain the verified commit when its rename listing fails or is truncated. Limit each failure to its affected key. Test failed, truncated and successful reads independently.

## Scope

A path without a verified commit has no commit to preserve. A neighbouring path cannot supply one. See the failure cases in @cli/internal/git/path_history_test.go.