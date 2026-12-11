---
title: "Field audit on v0.16.0: read cost, corpus-level size and journal findings, gate correctness, check runtime"
status: draft
tags:
  - "component:cli"
  - "component:plugin"
  - "mcp"
  - "performance"
  - "precision"
---

## Goal

An agent that edits one file loads only the contract text it needs, a session pays less for tool schemas, and `archcore check` reports the corpus-level faults that today stay invisible. Evidence comes from a read-only audit of four field corpora (A–D) on v0.16.0, 2026-12-09 to 2026-12-11:

- `search_documents for_path` for one server file in corpus B returns 10 documents of about 305k characters. One `doc` holds 138k characters, most of it closed registry items. `get_document` returns whole bodies only.
- The size cap and the journal detector run only on write (`size_cap` warning, `journalHits` in @cli/internal/advisory/precision.go). `archcore check` has no corpus-level kind for either, so one rule with 12 dated revision paragraphs and one spec with 20 stay unreported.
- `tools/list` returns 11 tools and about 36k characters per session; `create_document` alone is 9.4k.
- `archcore check` takes 8.2 s on corpus A (about 290 documents) and 1.4 s on corpus B.
- A replica of `ParsePlanProgress` marks 3 draft plans in B and 2 in C finished; `check` reports 1 `finished_plan` in each.
- `archcore status` on corpus B prints 33 lines "tag is used only once (possible typo)".

Order: read cost and corpus quality first, then tool-schema cost, then gate correctness, then runtime. Every change is additive: released plugins read `findings`, tool names and file formats unchanged, and a new check kind is not blocking.

## Tasks

### Phase 1: Read cost and corpus-level findings

1. [ ] T1 Report an oversize finding for a document past its type's write size cap

   - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_check_test.go
   - covers: none
   - done when: `cd cli && go test ./internal/advisory -run TestCheckOversize` passes
   - proof: —

2. [ ] T2 Report a journal finding from journalHits for every live document

   - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/precision.go @cli/internal/advisory/corpus_check_test.go
   - covers: none
   - done when: `cd cli && go test ./internal/advisory -run TestCheckJournal` passes
   - proof: —

3. [ ] T3 Keep the exit code 0 when oversize and journal are the only new findings

   - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_delta_test.go
   - covers: none
   - done when: `cd cli && go test ./internal/advisory -run TestCheckNewAdvisoryKindsDoNotBlock` passes
   - proof: —

4. [ ] T4 Return only the named H2 sections from get_document when sections is given

   - files: @cli/internal/mcp/tools/get_document.go @cli/internal/mcp/tools/get_document_test.go
   - covers: none
   - done when: `cd cli && go test ./internal/mcp/tools -run TestGetDocumentSections` passes
   - proof: —

5. [ ] T5 Add body size and the H2 outline to each for_path result row

   - files: @cli/internal/mcp/tools/search_file_context.go @cli/internal/mcp/tools/search_file_context_test.go
   - covers: none
   - done when: `cd cli && go test ./internal/mcp/tools -run TestFileContextRowsCarrySizeAndOutline` passes
   - proof: —

### Phase 2: Tool-schema cost

Covers: none; expand when Phase 1 is proven. Scope: cut `tools/list` from about 36k to at most 24k characters without a lost obligation, measured by the integration test of the server; continue @.archcore/cli/mcp-token-optimization.idea.md and keep @.archcore/mcp/tool-descriptions-fit-the-host-cap.adr.md.

### Phase 3: Gate correctness

Covers: none; expand when Phase 2 is proven. Scope: a test on the plan shapes where the replica and `finished_plan` disagree, then the fix; the base rule for a repository with no remote after the owner decision under Waiting on.

### Phase 4: Status output and check runtime

Covers: none; expand when Phase 3 is proven. Scope: one summary line for single-use tags in `archcore status`; profile `archcore check` on a corpus the size of A and cache the identifier and string lookups per tree.

### Phase 5: Instruction-file drift

Covers: none; expand when Phase 4 is proven. Scope: review actualize reports an agent instruction file that restates or contradicts an accepted document.

## Waiting on

- Decision on failure rule F13 of `corpus-check.spec`: on the default branch of a repository with no remote, every finding counts as new and the gate exits 1. Keep it, or compare against `HEAD` there (owner: repository owner).
- Decision whether closeout may remove a plan whose Waiting on still holds an item; type-system-rework was removed with a blind-labelling item open (owner: repository owner).
- Fresh blind labelling of 40–50 specs not used before, two raters, κ ≥ 0.8 on `surface` (owner: repository owner).
- Cleanup of the field corpora — hung plans, drafts already implemented, specs without `surface` — through the review batch in each corpus; out of scope for this plan (owner: repository owner).

## Acceptance Criteria

- `archcore check` reports `oversize` and `journal` findings on corpus B for the two journal documents named in the Goal, and exits 0 when they are the only new findings.
- `get_document` with `sections` returns only those sections; without `sections` the reply is byte-identical to v0.16.0.
- A `for_path` row names the body size and the H2 outline, so the agent can request the needed sections. Measured on the corpus B file of the Goal: the text an agent loads drops from about 305k characters.
- The v0.16.0 plugin integration suite passes against the new CLI, and the session-start goldens have no edited line.
- `cd cli && go test ./...` passes.

## Dependencies

- T3 depends on T1 and T2.
- T5 serves T4: the outline names the sections that `get_document` returns.
- Phase 3, the no-remote base rule, depends on the F13 decision under Waiting on.

## Declared Delta

- amend spec corpus-check — Normative Behavior: the oversize and journal kinds; Constraints: neither kind blocks the gate.
- amend spec search-documents — the file-context row carries the body size and the H2 outline.
- amend spec file-context-resolution — the row fields above.
- adds: a get_document contract clause for the sections parameter, in the spec that owns the read tools; create it if no spec owns get_document.
