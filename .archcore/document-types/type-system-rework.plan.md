---
title: "Type System Rework: Compatibility Floor, spec surface, Legacy Requirement Types, Balance Table, Write Checks"
status: draft
tags:
  - "component:cli"
  - "component:plugin"
  - "document-types"
---

## Goal

Ship the owner's type decisions of 2026-12-09 in five deliveries without breaking a v0.15.13 corpus, a v0.15.13 plugin, or a v0.15.13 CLI: first a compatibility floor that pins today's behavior, then `spec` `surface`, then the seven legacy requirement types, then the balance table, then the write checks.

## Tasks

### Phase 1: Compatibility floor

1. [x] T1 Add a script that builds a 23-type fixture corpus through a given CLI's MCP server

   - files: @scripts/build-legacy-corpus.sh @cli/internal/mcp/integration/testdata/legacy-v0.15.13/
   - covers: none
   - done when: `scripts/build-legacy-corpus.sh <v0.15.13 binary> /tmp/lc` then `diff -r` against the testdata directory exits 0
   - proof: build-legacy-corpus.sh with v0.15.13 then diff -r exits 0 @ 986fb494

2. [x] T2 Add a read-only compatibility test over the fixture corpus for every read and write tool

   - files: @cli/internal/mcp/integration/legacy_corpus_test.go
   - covers: spec-surface-and-legacy-types#F3-F4
   - done when: `cd cli && go test ./internal/mcp/integration -run TestLegacyCorpus` passes, and fails with `srs` removed from `categoryMap`
   - proof: go test ./internal/mcp/integration -run TestLegacyCorpus passes over the unknown-surface copy, fails when get_document refuses it @ bcc0facc

3. [x] T3 Add `status` and `check` runs over the fixture corpus that assert zero errors and no file change

   - files: @cli/cmd/legacy_corpus_test.go
   - covers: spec-surface-and-legacy-types#F3-F4
   - done when: `cd cli && go test ./cmd -run TestLegacyCorpus` passes, and fails with `srs` removed from `categoryMap`
   - proof: go test ./cmd -run TestLegacyCorpus passes over the unknown-surface copy, fails when the scan drops it @ bcc0facc

4. [x] T4 Add a script that runs the v0.15.13 plugin integration tests against a given CLI

   - files: @scripts/old-plugin-integration.sh
   - covers: none
   - done when: `scripts/old-plugin-integration.sh v0.15.13 <source-built binary>` exits 0
   - proof: scripts/old-plugin-integration.sh v0.15.13 <source build> exits 0 @ 986fb494

5. [x] T5 Add CI rows: new plugin with CLI v0.15.13, old plugin with the source CLI

   - files: @.github/workflows/test.yml
   - covers: none
   - done when: `make -C plugin test-integration ARCHCORE_BIN=<v0.15.13 binary>` passes locally with the workflow steps copied verbatim
   - proof: make -C plugin test-integration ARCHCORE_BIN=<v0.15.13> exits 0 @ 986fb494

### Phase 2: spec surface and write warnings

6. [x] T6 Add the surface profiles, the surface parameter, and the write warnings to the CLI

   - files: @cli/templates/templates.go @cli/internal/mcp/tools/create_document.go @cli/internal/mcp/tools/update_document.go @cli/internal/mcp/tools/common.go
   - covers: spec-surface-and-legacy-types#1-4, spec-surface-and-legacy-types#7, spec-surface-and-legacy-types#9, spec-surface-and-legacy-types#F1-F2
   - done when: `cd cli && go test ./internal/mcp/integration -run 'Surface|TestLegacyCorpus'` passes
   - proof: go test ./internal/mcp/integration -run 'Surface|TestLegacyCorpus' passes with the invalid_surface warning; an empty, padded, null or long supplied surface writes as absent and the message does not echo it (TestSurfaceArgument_SuppliedNonMembersAreInvalid fails on the trimming, null-as-omitted and echoing code) @ e2a27739

7. [x] T7 Add the profile findings to the post-write precision check

   - files: @cli/internal/advisory/precision.go @cli/templates/precision.go
   - covers: spec-surface-and-legacy-types#10-12
   - done when: `cd cli && go test ./internal/advisory -run 'SpecSurface|GeneratedTemplatesAreClean|GeneratedSurface|SectionTables'` passes
   - proof: go test ./internal/advisory -run 'SpecSurface|Generated|SectionTables|LongClauseNumberIsBounded|NoSurfaceKeepsLegacyFences' passes, fails on fenced (backtick, tilde, mixed, longer-run, unclosed) or out-of-Surface examples, an empty check-map entry, an uncapped list or clause number, and a changed finding for a no-surface spec @ e2a27739

8. [x] T8 Add the surface profile table and the version gate to the plugin spec contract and gates

   - files: @plugin/plugins/archcore/skills/_shared/spec-contract.md @plugin/test/integration/spec-surface.bats
   - covers: none
   - done when: `make -C plugin test-integration` passes with the source CLI and with CLI v0.15.13
   - proof: bats plugin/test/integration/spec-surface.bats passes with source 0.16.0 and v0.15.13 CLIs, fails with the unconditional surface-key exit check @ 5957373c

### Phase 3: Legacy requirement types and prd sections

9. [x] T9 Add the legacy predicate and the legacy_type warning to create_document

   - files: @cli/templates/templates.go @cli/internal/mcp/tools/create_document.go
   - covers: spec-surface-and-legacy-types#5-6
   - done when: `cd cli && go test ./templates ./internal/mcp/integration -run 'LegacyType|TestLegacyCorpus'` passes
   - proof: go test ./templates ./internal/mcp/integration -run 'LegacyType|TestLegacyCorpus' passes against the v0.15.13 fixture bodies, fails on an edited srs template @ bcc0facc

10. [x] T10 Route market and traced requirements to research, prd, and spec, and retire the requirements-cascade track

   - files: @plugin/plugins/archcore/skills/_shared/delta-routing.md @plugin/plugins/archcore/skills/_shared/prd-contract.md
   - covers: none
   - done when: `bats plugin/test/structure/` passes and no fixture routes to `requirements-cascade`
   - proof: bats plugin/test/unit/ plugin/test/structure/ passes, python-benches and the former-wording routing test included @ 5957373c

### Phase 4: Balance table and type exits

11. [x] T11 Add the balance table and its test against the CLI type list

   - files: @plugin/plugins/archcore/skills/_shared/delta-routing.md @plugin/test/structure/type-balance.bats
   - covers: none
   - done when: `bats plugin/test/structure/type-balance.bats` passes, and fails with one row deleted
   - proof: bats plugin/test/structure/type-balance.bats passes, fails with one row deleted @ 846d0979

12. [x] T12 Add the journey, idea, legacy, and pattern exits and the zero-document default

   - files: @plugin/plugins/archcore/skills/_shared/tracks/closeout.md @plugin/plugins/archcore/skills/_shared/tracks/actualize.md @plugin/plugins/archcore/skills/review/SKILL.md
   - covers: none
   - done when: `bats plugin/test/structure/` passes with the regenerated `closeout.golden`
   - proof: bats plugin/test/structure/ passes with the migration and journey discharge routes @ 5957373c

### Phase 5: Write checks

13. [x] T13 Add the size_cap warning to create_document and update_document

   - files: @cli/internal/mcp/tools/common.go
   - covers: spec-surface-and-legacy-types#8
   - done when: `cd cli && go test ./internal/mcp/integration -run TestWriteWarnings_SizeCap` passes
   - proof: go test ./internal/mcp/integration -run TestWriteWarnings_SizeCap passes @ 73477fb7

14. [x] T14 Add the journal finding to the post-write precision check

   - files: @cli/internal/advisory/precision.go
   - covers: spec-surface-and-legacy-types#13
   - done when: `cd cli && go test ./internal/advisory -run Journal` passes, look-alikes included
   - proof: go test ./internal/advisory -run 'Journal|PlanUpdate' passes, fails when a plan update skips the journal check @ ba9c9766

15. [x] T15 Print the document count per type in archcore status

   - files: @cli/cmd/status.go
   - covers: spec-surface-and-legacy-types#14-15
   - done when: `cd cli && go test ./cmd -run TestStatus_TypeCounts` passes
   - proof: go test ./cmd -run TestStatus_TypeCounts passes @ 08580888

16. [x] T16 Report finished_plan for a landed legacy plan

   - files: @cli/internal/advisory/corpus_delta.go
   - covers: none
   - done when: `cd cli && go test ./internal/advisory -run FinishedPlan` passes
   - proof: go test ./internal/advisory -run 'FinishedPlan|NoBase' passes, fails on a revised plan, a frontmatter-only revision, two plans with one basename, a bare, comma-listed or backtick-listed delta target, a fenced example, and a missing base @ d2f0260b

## Waiting on

- Field corpus A, B, C, and D paths for the read-only field check, never written to the repository (owner: repository owner).
- Answers to the five owner decisions recorded in the task plan (owner: repository owner).
- A fresh blind labelling of 40 to 50 new specs by two raters for κ on `surface` (owner: repository owner).

## Acceptance Criteria

- The balance-table test passes: 16 generated types, each with an instrument, a trigger, a consumer, and an exit.
- Every v0.15.13 fixture document reads, searches, updates, and relates without an error, and read calls change no file.
- The v0.15.13 plugin integration suite passes against the new CLI, and the new plugin suite passes against CLI v0.15.13.
- The session-start goldens and the CLI hook test expectations have no edited or removed line.
- On field corpora A–D the new binary reports no new finding kind and no higher count than the 2026-12-09 baseline, except `finished_plan`, and `git status` stays clean.

## Dependencies

- Phase 2 depends on Phase 1: the fixture test must pass before the `surface` change.
- Phase 3 reuses the `warnings` key from Phase 2.
- Phase 4 reads the legacy predicate from Phase 3.
- The `bin/cli-gte` floor for `surface` is the first release that ships Phase 2.

## Declared Delta

- create: `spec-surface-selects-a-template-profile.adr` → `surface` field and five profiles; extends `spec-single-narrative-ears-bcp14.adr`, replaces its "one form" clause.
- create: `requirement-types-leave-generation.adr` → 16 generated types, 7 legacy types, balance table.
- create: `spec-surface-and-legacy-types.spec` → behaviors 1–15, failure rules 1–4.
- amend: `spec-single-narrative-ears-bcp14.adr` → relation only; body unchanged.
- amend: `sources-are-not-specifications.rule` → rules 2 and 5 name `prd` and `spec` instead of the ISO cascade.
- amend: `track-layer.spec` → the `requirements-cascade` track leaves the track list.
- amend: `corpus-check.spec` → behavior 25: a landed legacy plan reports `finished_plan`.
- amend: `delta-routing-compatibility.doc` → rows for `surface` and `legacy_type` version skew.
- none: `archcore` global source documents → updated only on the owner's request through that project.
