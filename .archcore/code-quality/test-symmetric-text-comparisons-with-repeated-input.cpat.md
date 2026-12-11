---
title: "Test symmetric text comparisons with repeated input"
status: draft
---

## What Changed

When a comparison counts shared passages, test operand order and repeated input separately.

## Why

Swapping the inputs can expose an asymmetric count. Repetition can also multiply the work even when the count is correct.

## Before

Examples with one excerpt in each document missed errors with repeated or overlapping passages. Enumerating matching occurrence pairs amplified work on repeated prose.

## After

Check both operand orders for repeated passages, gaps and overlapping excerpts. Use high-repetition input to exercise cost separately from the expected count.

## Scope

The linear-work claim applies to one qualifying pair. An elapsed-time assertion also measures scheduling delay. See @cli/internal/advisory/corpus_check_test.go and commit 4397da43.