---
title: "Give retained scan tokens their own storage"
status: draft
---

## What Changed

When an index outlives an input buffer, copy or intern the distinct tokens retained by the index.

## Why

A short string slice can keep the complete source buffer reachable after scanning finishes.

## Before

The identifier map retained keys sliced from each input file. Limiting worker count bounded concurrent reads while those keys kept earlier buffers alive.

## After

Give each distinct retained token independent storage. Verify that retained keys no longer point into the input text.

## Scope

Apply this to entries whose lifetime exceeds the scan. Temporary slices used during a scan need no ownership change. See @cli/internal/advisory/code_scan.go and commit bda61b6e.