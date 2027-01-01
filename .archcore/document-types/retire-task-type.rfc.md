---
title: "How to Retire the task-type Document Type"
status: draft
tags:
  - "component:cli"
  - "component:plugin"
  - "document-types"
---

## Summary

The owner stated on 2026-12-31 that Archcore moves away from `task-type`. The direction is settled; how the type leaves is open. Until the owner chooses, no change steers an agent toward `task-type`, and a `guide` is an accepted result for a repeatable procedure.

## Motivation

`task-type` and `guide` both hold the steps of a repeatable procedure. `situation-selects-the-document-type.adr` kept `task-type` on the on-request list and recorded that the owner questions it. This repository holds two `task-type` documents, both `draft`.

## Detailed Design

Proposed behavior: treat `task-type` as the seven requirement types were treated in `requirement-types-leave-generation.adr`.

1. The type stays valid and readable, and existing files need no migration.
2. `create_document` accepts it with a `legacy_type` warning that names `guide`.
3. The plugin skills stop offering it. Done on 2027-01-01: they route a repeatable procedure to `guide`, whoever performs it, and write a `task-type` only when the user names the type.
4. Pitfalls found in past runs move to a section of the `guide`, so the merged type loses no content kind.

## Drawbacks

- The plugin still names `task-type` in 11 skill files, so the change reaches the conductor, review, and closeout.
- `guide` then holds both human procedures and agent procedures. [assumption] Its triggers need one sentence that covers both.

## Alternatives

1. Keep the type on request only and change nothing — leaves two types for one content kind.
2. Remove the type from the CLI — files of that type become invalid in every project that holds one.

## Open Questions

- Does the owner choose the legacy treatment, or removal?
- Does `cpat`, which the owner also questioned, leave in the same change?
