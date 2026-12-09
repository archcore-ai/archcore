---
title: "A spec Carries a surface Field That Selects One of Five Template Profiles"
status: draft
tags:
  - "component:cli"
  - "component:plugin"
  - "document-types"
---

## Context

One spec template serves every subject (`generateSpecTemplate` in @cli/templates/templates.go), and @plugin/plugins/archcore/skills/_shared/spec-contract.md states "one form, not profiles". A blind labelling of field specs by main surface split them into five kinds (behavior, interface, schema, protocol, runtime) whose mandatory content differs: compatibility rules for an interface, evolution rules for a schema, modes and states with failure windows for a protocol. The owner decided on 2026-12-09 to keep one `spec` type and to add a required `surface` field with one template profile per value, instead of five new types.

## Decision

Adopted an optional `surface` frontmatter key on `spec` with the five values `behavior`, `interface`, `schema`, `protocol`, and `runtime`, set through a new `surface` parameter of `create_document` and `update_document`, required by the skills for new specs, and selecting a per-value set of `###` subsections inside the unchanged six `##` sections, with the tie order protocol > schema > interface > runtime > behavior.

A `surface` value outside the five does not fail the call. The owner decided on 2026-12-09 that `create_document` and `update_document` write the document as if `surface` were absent and return an `invalid_surface` warning that names the five values, as they do for `legacy_type`. The reason is backward compatibility: v0.15.13 accepted any `surface` argument and ignored it, so a call that succeeded before still succeeds.

This decision replaces the "one form" clause and alternative 1 of `spec-single-narrative-ears-bcp14.adr`. The six sections, the EARS clause order, and the BCP 14 modals of that decision stay in force.

## Alternatives Considered

1. **Five separate types** (`behavior`, `interface`, `schema`, `protocol`, `runtime`) — rejected because the owner decided against enum growth, and because renaming `*.spec.md` files would break every existing corpus.
2. **Profiles as different `##` section sets** — rejected because it creates two narratives in one type, the defect that `spec-single-narrative-ears-bcp14.adr` names, and because `RequiredSections[TypeSpec]` in @cli/templates/precision.go would need five rows.
3. **No field, surface named only in the body** — rejected because no tool can select a template or a check from free prose.

## Consequences

Positive:

- A new spec carries the mandatory content of its kind: modes and states for runtime and protocol, a compatibility rule for an interface, an evolution rule for a schema. [expected]
- Every existing `*.spec.md` stays valid: a spec without `surface` keeps the v0.15.13 template and checks.

Negative:

- The `types` filter of `search_documents` does not separate the five kinds; a reader filters by reading the frontmatter. [expected]
- A CLI before the release that adds the parameter cannot write the key; the plugin gates the parameter through `bin/cli-gte` and composes the profile in `content` on an older CLI.
- The section canon lives in two places, the CLI template and the plugin spec contract; one integration test pins their parity.

## Superseded when

- A second blind labelling of 40 to 50 new specs gives inter-rater agreement on `surface` below κ = 0.8.
- More than 1 of 10 specs created by the skills needs two `surface` values to pass review.
