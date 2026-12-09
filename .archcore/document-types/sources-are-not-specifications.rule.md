---
title: "Source Documents (MRD/BRD/URD) Must Not Be Used as Specifications"
status: accepted
tags:
  - "component:cli"
  - "document-types"
---

## Rule

1. The author MUST NOT use an `mrd`, `brd`, or `urd` document as a specification.
2. WHEN the author formalizes a source requirement, the author MUST write outcomes into a `prd` and behavior into a `spec`.
3. The author MUST keep the formalization direction one-way: source to specification, never specification to source.
4. WHEN the author links a specification to its source, the author MUST create an `implements` relation from the specification to the source.
5. Unless the user explicitly requests the legacy type, the author MUST NOT create a new `brs`, `strs`, `syrs`, or `srs` document.
6. The author MUST follow the two-layer model, the informality of sources, and the PRD hybrid exception as defined in the `archcore` global source `concepts/requirements-layers`. This rule does not restate them.

## Rationale

Sources and specifications answer different questions. A source records what the market, the business, or a user asked for, and it stays informal on purpose. A specification states verifiable behavior that an implementation and a test can be checked against. Treating a source as a specification pushes unverifiable wording into the layer that engineering builds from.

Relation direction carries meaning: `implements` reads as "this document fulfills that one". Pointing it the other way inverts traceability, so a reader walking from a source cannot tell which specification answers it.

Rules 2 and 5 follow `requirement-types-leave-generation.adr`: the seven requirement types stay readable as legacy types, and new requirements go to `prd` (Stakeholders, Operational Concept, Constraints and Compliance) and `spec` (`surface` profiles).

The conceptual model lives in one place — the global source — so the CLI repository carries the obligations and the enforcement points, not a second copy of the model that can drift.

## Enforcement (CLI)

- The `add_relation` tool description in `@cli/internal/mcp/tools/add_relation.go` carries the requirements-layer conventions and the direction hints: `prd` and `spec` as the current path, and the ISO cascade relations as history of legacy corpora.
- `create_document` in `@cli/internal/mcp/tools/create_document.go` enforces the section requirements that differ between source types and specification types.
- Templates in `@cli/templates/templates.go` are structurally distinct: sources carry discovery sections (TAM/SAM/SOM, Personas, ROI); specifications carry ISO sections (Mission, ConOps, Verification).

## References

- `@cli/internal/mcp/tools/add_relation.go` — layer hints in the tool description
- `@cli/internal/mcp/tools/create_document.go` — type entries with distinct required sections
- `@cli/templates/templates.go` — structurally distinct template generators
