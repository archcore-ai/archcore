---
title: "Spec Surface, Legacy Requirement Types, and Write Warnings"
status: accepted
tags:
  - "component:cli"
  - "document-types"
  - "mcp"
  - "precision"
---

## Purpose & Scope

Normative for how the CLI serves the document-type vocabulary after the type rework: the `surface` key of `spec`, the seven legacy requirement types, the `warnings` key of the write tools, the post-write journal finding, and the type lines of `archcore status`. Dependents: the plugin skills (contract, describe, review), plugins released before this change, and every host that calls the MCP tools. Out of scope: routing in the skills, the balance table, and `archcore check` kinds (`corpus-check.spec`).

## Surface

- Frontmatter key `surface` on `spec`, one of `behavior`, `interface`, `schema`, `protocol`, `runtime`. Tie order for the skills: protocol > schema > interface > runtime > behavior.
- Optional string parameter `surface` on `create_document` (@cli/internal/mcp/tools/create_document.go) and `update_document` (@cli/internal/mcp/tools/update_document.go).
- Response key `warnings`: array of `{code, message}` in the shape of @cli/internal/mcp/tools/add_relation.go. Codes: `missing_surface`, `legacy_type`, `surface_ignored`, `invalid_surface`, `size_cap`, `finished_plan`.
- Legacy types: `mrd`, `brd`, `urd`, `brs`, `strs`, `syrs`, `srs`. Predicate `IsLegacyType` in @cli/templates/templates.go. `ValidTypes` and `IsValidType` keep 23 values.
- Template profiles: the six `##` spec sections stay. Each value adds `###` subsections under Surface:

| `surface` | `###` subsections under Surface |
|---|---|
| `behavior` | Entry Points · Conditions and Variants |
| `interface` | Operations · Errors · Compatibility and Versioning |
| `schema` | Entities and Fields · Evolution and Migration |
| `protocol` | Parties · Modes and States · Failure Windows |
| `runtime` | Configuration · Limits and Health · Modes and States |

- Journal patterns: a heading or paragraph that opens with `Revision`, `Редакция`, `Decision of <date>`, or `Решение от <date>`; a heading that is a bare ISO date; a struck-through list item (`~~…~~`); two items with one number in one numbered list whose items do not all share that number.
- `archcore status` type lines: @cli/cmd/status.go.

## Normative Behavior

1. WHEN `create_document` receives `type: spec` and a valid `surface`, the server MUST write the `surface` key into the frontmatter.
2. WHEN `create_document` receives `type: spec`, a `surface`, and no `content`, the server MUST write the template profile of that value.
3. WHEN a spec create supplies neither `surface` nor `content`, the server MUST write the v0.15.13 spec template.
4. WHEN `create_document` receives `type: spec` and no `surface`, the server MUST add a `missing_surface` warning.
5. WHEN creating a legacy type, the server MUST use the v0.15.13 path.
5a. WHEN a legacy create supplies no `content`, the server MUST use the v0.15.13 template.
6. WHEN `create_document` receives a legacy type, the server MUST add a `legacy_type` warning that names `prd` or `spec`.
7. WHEN an update supplies a valid `surface` for a spec, the server MUST replace that key in place or append it after retained extension keys.
8. WHEN a create or update leaves a document over its size cap, the server MUST add one `size_cap` warning with the measured value and the cap.
8a. WHEN an update leaves a `plan` that is not `rejected` with every task done, the server MUST add one `finished_plan` warning that tells the agent to close the plan in the same task.
8b. WHEN that plan is proof-tracked and has an open Waiting on item, the warning MUST tell the agent to ask the user where each item goes.
9. WHEN no warning applies, the server MUST omit the `warnings` key.
10. WHEN a `spec` with `surface: runtime` or `surface: protocol` lacks a `Modes and States` heading, the precision check MUST report a finding.
11. WHEN a `spec` with a `surface` has a Conformance check map that omits a clause, the precision check MUST report the clause number.
12. WHEN a `spec` with a `surface` has a Constraints line with a quality word and no digit, the precision check MUST report the line.
13. WHEN a written document other than a `spec` without `surface` contains a journal pattern, the precision check MUST report a `journal` finding with the line.
14. The `status` command MUST print the document count of each type that has at least one document.
15. WHEN a valid type has no local documents, `status` MUST name it in the zero-document group.
16. WHEN a local `plan` that is not `rejected` has every task done, `status` MUST name it in one warning line that lists at most 10 paths and counts the rest.

## Constraints & Invariants

- Other retained extension keys keep their relative order.
- The enum of `create_document` holds 23 values; legacy-type search ranks in @cli/internal/mcp/tools/search_documents.go do not change.
- File names, paths, `.sync-state.json`, relation records, and `settings.json` keep the v0.15.13 format.
- The session-start output, including the CORPUS line, does not change.
- No blocking `archcore check` kind is added.
- Findings of behaviors 10–13 are advice; no tool call fails because of them.
- A `spec` without `surface` receives exactly the precision findings that v0.15.13 reports for it.
- Quality words: latency, throughput, availability, response time, memory, CPU, error rate, uptime.
- The tool schema of `surface` lists the five values as an enum. The server does not validate arguments against the schema (@cli/internal/mcp/server.go does not enable the input-schema validation option of mcp-go), so a value outside the five reaches the handler.

## Failure Behavior

1. IF `surface` holds a value outside the five, THEN the server MUST write the document as if `surface` were absent.
2. IF `surface` holds a value outside the five, THEN the server MUST add an `invalid_surface` warning that lists the five values.
3. IF a valid `surface` value is given for a type other than `spec`, THEN the server MUST ignore it and add a `surface_ignored` warning.
4. IF a `spec` on disk carries an unknown `surface` value, THEN every read tool, `status`, and `check` MUST serve it without an error.
5. IF a document of a legacy type is read, THEN every read tool MUST return it as v0.15.13 returns it.

## Conformance

An implementation is conformant when it satisfies behaviors 1–16, every invariant, and failure rules 1–5. Check map:

- 1–4, 7, 9: `TestCreateDocument_Surface*` and `TestUpdateDocument_Surface` in @cli/internal/mcp/integration/spec_surface_test.go
- 5, 5a, 6: `TestCreateDocument_LegacyTypeWarns` in the same file, against the v0.15.13 fixture bodies
- 8: `TestWriteWarnings_SizeCap` in the same file
- 8a–8b: `TestUpdateDocument_FinishedPlanWarns` in the same file
- 10–12: `TestPrecisionFindings_SpecSurface*` in @cli/internal/advisory/precision_findings_test.go
- 13: `TestPrecisionFindings_Journal*` in the same file
- 14–15: `TestStatus_TypeCounts` in @cli/cmd/status_test.go
- 16: `TestStatus_FinishedPlans` in @cli/cmd/status_test.go
- F1–F2: `TestSurfaceArgument_SuppliedNonMembersAreInvalid`
- F1–F3: `TestCreateDocument_SurfaceInvalidWarns`, `TestCreateDocument_SurfaceIgnored`
- F4: the unknown stored surface copy `acme-spec-unknown-surface.spec.md` in `TestLegacyCorpus_ReadCallsServeEveryType` (@cli/internal/mcp/integration/legacy_corpus_test.go) and `TestLegacyCorpus_StatusAndCheckReadWithoutWriting` (@cli/cmd/legacy_corpus_test.go)
- F5: `TestLegacyCorpus_ReadCallsServeEveryType` over the v0.15.13 fixture corpus
