---
title: "Seven Requirement Types Leave Generation and Stay Readable as Legacy Types; Every Generated Type Has a Trigger, a Consumer, and an Exit"
status: draft
tags:
  - "component:cli"
  - "component:plugin"
  - "document-types"
---

## Context

The skills generate `mrd`, `brd`, and `urd` through the acquisition instrument and `brs`, `strs`, `syrs`, and `srs` through the iso links instrument (@plugin/plugins/archcore/skills/_shared/tracks/requirements-cascade.md), but no review, closeout, or verdict step reads them, and four field corpora hold 0 documents of these seven types. Other generated types lack an exit: `closeout.discharge` deletes only `plan` (@plugin/plugins/archcore/skills/_shared/tracks/closeout.md), and no gate retires an `idea` or a `journey`. The enum of 23 types is pinned by `T/integration/actor-subject-vocabulary.bats` and read by scan, `status`, and filters through `IsValidType` (@cli/templates/templates.go), so removing a type would drop documents from existing corpora.

## Decision

Adopted a generation set of 16 types: the skills stop generating the seven requirement types, `prd` gains the optional sections Stakeholders, Operational Concept, and Constraints and Compliance, `spec` receives system boundary, interface, data, modes and states, and verification content through its `surface` profiles, the CLI keeps all 23 types valid and adds a legacy-type predicate plus a `legacy_type` warning on `create_document`, and one table in @plugin/plugins/archcore/skills/_shared/delta-routing.md names the instrument, trigger, consumer, and exit of every type, pinned by a test against the CLI enum.

## Alternatives Considered

1. **Delete the seven types from the CLI** — rejected because `IsValidType` drives scan and `status`, so documents in existing corpora would disappear from reads and `status` would fail.
2. **Keep the seven types as an optional regulated package** — rejected because a type with no consumer in any skill stays unread whether or not a flag enables it.
3. **Refuse `create_document` for a legacy type** — rejected because an old plugin that names the type would receive an error, which the backward-compatibility condition forbids.

## Consequences

Positive:

- The routing reaches 16 types, and each has a recorded consumer and exit; the table test fails the build when a CLI type has no complete row.
- Existing documents of the seven types keep reading, ranking, and validating as at v0.15.13.

Negative:

- The `create_document` enum still lists 23 values, so a host can still name a legacy type; the warning is the only guard. [expected]
- The accepted rule `sources-are-not-specifications.rule` and the track layer spec name the cascade; both need amendment in the same change.
- The `archcore` global source (`concepts/document-prose-canon`, `concepts/core-concepts`, `concepts/document-types-reference`) still describes 23 generated types until its project is updated.

## Superseded when

- A field corpus records more than 5 documents of one legacy type created after the change, which shows a consumer this decision missed.
- The CLI removes a legacy type from the enum under a major version.
