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

An agent that edits one file loads only the contract text it needs, a session pays less for tool schemas, and `archcore check` reports the corpus-level faults that today stay invisible, faster and with less noise. Evidence comes from a read-only audit of four field corpora (A–D) on v0.16.0, 2026-12-09 to 2026-12-11, re-measured on 2026-12-11:

- `search_documents for_path` for one server file in corpus B returns 10 documents of about 305k characters. One `doc` holds 138k characters, most of it closed registry items. `get_document` returns whole bodies only.
- The size cap and the journal detector run only on write (`size_cap` warning, `journalHits` in @cli/internal/advisory/precision.go). `archcore check` has no corpus-level kind for either, so one rule with 12 dated revision paragraphs and one spec with 20 stay unreported.
- `tools/list` returns 11 tools and 35,441 bytes per session; `create_document` alone is 9,411 bytes.
- `archcore check` takes 8.6–9.4 s on corpus A (299 documents, about 14k scanned files) and 5.1–9.3 s on corpus B (75 documents, 194 `unresolved_path` findings), against 1.4 s on corpus C (218 documents). On A, `os.Stat` in `scanCode` takes 2.35 s of 4.9 s CPU; on B, wall time is two git processes per `unresolved_path`.
- `unresolved_path`: A 115, B 194. `missing_identifier`: A 203, B 157, C 113. `duplicate_text`: A 153, C 242. Identifiers inside fenced examples count as claims.
- `finished_plan` follows the plan contract: a proven phase followed by an unexpanded phase is not finished. The replica that disagreed counted checked boxes only; the gate needs a pin test, not a fix.
- `archcore status` on corpus B prints 33 lines "tag is used only once (possible typo)".

Every change is additive: released plugins read `findings`, tool names, parameters and file formats unchanged; a new check kind is never blocking; a reply without a new parameter is byte-identical to v0.16.0. Failure rule F13 of `corpus-check.spec` (no remote) stays unchanged.

## Tasks

### Phase 1: Read cost and corpus-level findings

1. [x] T1 Report an oversize finding for a document past its type's write size cap

   - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md @.archcore/document-types/spec-surface-and-legacy-types.spec.md
   - covers: corpus-check#35
   - done when: `cd cli && go test ./internal/advisory -run TestCheckOversize -v` reports PASS
   - proof: `cd cli && go test ./internal/advisory -run TestCheckOversize -v` @ 700d4a1b

2. [x] T2 Report a journal finding from journalHits, skipping plans

   - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/precision.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md
   - covers: corpus-check#36
   - done when: `cd cli && go test ./internal/advisory -run TestCheckJournal -v` reports PASS
   - proof: `cd cli && go test ./internal/advisory -run TestCheckJournal -v` @ 299a699c

3. [x] T3 Keep the exit code 0 when oversize and journal are the only new findings

   - files: @cli/internal/advisory/corpus_delta_test.go @.archcore/integrations/corpus-check.spec.md
   - covers: corpus-check#37
   - done when: `cd cli && go test ./internal/advisory -run TestCheckNewAdvisoryKindsDoNotBlock -v` reports PASS
   - proof: `cd cli && go test ./internal/advisory -run TestCheckNewAdvisoryKindsDoNotBlock -v` @ d56df171

4. [x] T4 Return only the named H2 sections from get_document when sections is given

   - files: @cli/internal/mcp/tools/get_document.go @cli/internal/mcp/tools/get_document_test.go @cli/internal/docs/sections.go @cli/internal/docs/sections_test.go @.archcore/mcp/get-document.spec.md
   - covers: get-document#1-4
   - done when: `cd cli && go test ./internal/mcp/tools -run 'TestGetDocumentSections|TestHandleGetDocument_NoSectionsIsByteIdentical' -v` reports PASS for both
   - proof: `cd cli && go test ./internal/mcp/tools -run 'TestGetDocumentSections|TestHandleGetDocument_NoSectionsIsByteIdentical' -v` @ 36553e29

5. [x] T5 Add body size and the H2 outline to each for_path result row

   - files: @cli/internal/mcp/tools/search_file_context.go @cli/internal/mcp/tools/search_file_context_test.go @cli/internal/mcp/tools/search_envelope_spec_test.go @.archcore/integrations/file-context-resolution.spec.md @.archcore/mcp/search-documents.spec.md
   - covers: file-context-resolution#23
   - done when: `cd cli && go test ./internal/mcp/tools -run 'TestFileContextRowsCarrySizeAndOutline|TestSearchForPath_StaysInsideTheByteBudget' -v` reports PASS for both
   - proof: `cd cli && go test ./internal/mcp/tools -run 'TestFileContextRowsCarrySizeAndOutline|TestSearchForPath_StaysInsideTheByteBudget' -v` @ a62231d9

6. [x] T6 Close out read-tool-cost: move its Waiting on bullets here and discharge it

   - files: @.archcore/mcp/read-tool-cost.plan.md @.archcore/integrations/field-audit-quality-economy-performance.plan.md
   - covers: none
   - done when: `test ! -e .archcore/mcp/read-tool-cost.plan.md` exits 0
   - proof: `test ! -e .archcore/mcp/read-tool-cost.plan.md` @ 85506579

### Phase 2: Review consumers, gate pins, and status output

7. [x] T7 Name oversize and journal in the verdict table, auditor kind lists, check help, and README

   - files: @plugin/plugins/archcore/skills/_shared/tracks/actualize.md @plugin/plugins/archcore/agents/archcore-auditor.md @plugin/plugins/archcore/agents/archcore-auditor.toml @plugin/plugins/archcore/copilot-agents/archcore-auditor.agent.md @cli/cmd/check.go @cli/README.md @plugin/test/structure/agent-contracts.bats
   - covers: none
   - done when: `cd plugin && bats test/structure/agent-contracts.bats -f 'actualize and auditors name every check kind'` reports ok
   - proof: `cd plugin && bats test/structure/agent-contracts.bats -f 'actualize and auditors name every check kind'` @ 6ed98e12

8. [x] T8 Pin that a proven phase before an unexpanded phase is not a finished plan

   - files: @cli/internal/advisory/corpus_delta_test.go
   - covers: corpus-check#24
   - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus_UnexpandedPhaseIsNotFinished -v` reports PASS
   - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus_UnexpandedPhaseIsNotFinished -v` @ 8586dc15

9. [x] T9 Summarize the single-use tags of archcore status in one sorted, capped line

   - files: @cli/cmd/status.go @cli/cmd/status_test.go
   - covers: none
   - done when: `cd cli && go test ./cmd -run TestStatus_SingletonTagsSummarizeInOneLine -v` reports PASS
   - proof: `cd cli && go test ./cmd -run TestStatus_SingletonTagsSummarizeInOneLine -v` @ c80049bc

10. [x] T10 Rank a draft that code cites first in the review promotion batch

    - files: @plugin/plugins/archcore/skills/_shared/tracks/actualize.md @plugin/test/structure/loop-integrity.bats
    - covers: none
    - done when: `cd plugin && bats test/structure/loop-integrity.bats -f 'a draft that code cites ranks first'` reports ok
    - proof: `cd plugin && bats test/structure/loop-integrity.bats -f 'a draft that code cites ranks first'` @ 6ed98e12

11. [x] T11 Offer journal cleanup as one strikable line per finding behind cli-gte 0.16.1

    - files: @plugin/plugins/archcore/skills/_shared/tracks/actualize.md @plugin/test/structure/loop-integrity.bats
    - covers: none
    - done when: `cd plugin && bats test/structure/loop-integrity.bats -f 'journal cleanup is one strikable line'` reports ok
    - proof: `cd plugin && bats test/structure/loop-integrity.bats -f 'journal cleanup is one strikable line'` @ c0f6a3aa

12. [x] T12 Move each open Waiting on bullet to a successor before closeout discharges a plan

    - files: @plugin/plugins/archcore/skills/_shared/tracks/closeout.md @plugin/test/structure/plan-contract.bats
    - covers: none
    - done when: `cd plugin && bats test/structure/plan-contract.bats -f 'closeout moves open Waiting on bullets'` reports ok
    - proof: `cd plugin && bats test/structure/plan-contract.bats -f 'closeout moves open Waiting on bullets'` @ 10762e73

### Phase 3: Tool-schema cost and for_path reach

13. [x] T13 Cut tools/list to at most 24,000 bytes and keep the type catalog and every parameter

    - files: @cli/internal/mcp/integration/tool_meta_test.go @cli/internal/mcp/tools/add_relation.go @cli/internal/mcp/tools/common.go @cli/internal/mcp/tools/create_document.go @cli/internal/mcp/tools/get_document.go @cli/internal/mcp/tools/init_project.go @cli/internal/mcp/tools/install_host_config.go @cli/internal/mcp/tools/list_documents.go @cli/internal/mcp/tools/list_relations.go @cli/internal/mcp/tools/project.go @cli/internal/mcp/tools/remove_document.go @cli/internal/mcp/tools/remove_relation.go @cli/internal/mcp/tools/search_documents.go @cli/internal/mcp/tools/update_document.go
    - covers: none
    - done when: `cd cli && go test ./internal/mcp/integration -run TestToolsList_FitsTheSchemaBudget -v` reports PASS
    - proof: `cd cli && go test ./internal/mcp/integration -run TestToolsList_FitsTheSchemaBudget -v` @ 3370d10f

14. [x] T14 Surface accepted ADRs without a code reference as general rows after every rule

    - files: @cli/internal/advisory/code_alignment.go @cli/internal/advisory/code_alignment_test.go @cli/internal/mcp/tools/search_file_context.go @.archcore/integrations/file-context-resolution.spec.md @.archcore/integrations/pathless-rules-are-general.adr.md
    - covers: file-context-resolution#7
    - done when: `cd cli && go test ./internal/advisory -run 'TestResolveFileContext_PathlessADRsAreSurfaced|TestResolveFileContext_PathlessADRsDoNotDisplaceRules' -v` reports PASS for both
    - proof: `cd cli && go test ./internal/advisory -run 'TestResolveFileContext_PathlessADRsAreSurfaced|TestResolveFileContext_PathlessADRsDoNotDisplaceRules' -v` @ 39351f40

### Phase 4: Check runtime and dead paths

15. [x] T15 Read the evidence of every unresolved path from one git log -1 per path and one git diff-tree per commit on a bounded pool

    - files: @cli/internal/git/git.go @cli/internal/git/path_history_test.go @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md
    - covers: corpus-check#2, corpus-check#38
    - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus_PathEvidenceCallsGitOncePerPathAndCommit -v` reports PASS
    - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus_PathEvidenceCallsGitOncePerPathAndCommit -v` @ bfb99124

16. [x] T16 Name the target of a cited directory that moved as a whole with moved to

    - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md
    - covers: corpus-check#3-4
    - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus_MovedDirectoryNamesItsTarget -v` reports PASS
    - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus_MovedDirectoryNamesItsTarget -v` @ 0472d45a

17. [x] T17 Size each scanned file on its open descriptor instead of a stat by path

    - files: @cli/internal/advisory/code_scan.go @cli/internal/advisory/bench_test.go @cli/internal/advisory/corpus_check_test.go
    - covers: none
    - done when: `cd cli && go test ./internal/advisory -run TestReadScanned_SkipsFilesPastTheCap -v` reports PASS
    - proof: `cd cli && go test ./internal/advisory -run TestReadScanned_SkipsFilesPastTheCap -v` @ 37413b9c

18. [x] T18 Scan code files on a bounded worker pool with a schedule-independent merge

    - files: @cli/internal/advisory/code_scan.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md
    - covers: none
    - done when: `cd cli && go test ./internal/advisory -run TestScanCode_OrderIsDeterministic -v` reports PASS
    - proof: `cd cli && go test ./internal/advisory -run TestScanCode_OrderIsDeterministic -v` @ 3ec9286f

### Phase 5: Finding precision

19. [x] T19 Stop taking identifiers and quoted strings inside code blocks as claims

    - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md
    - covers: corpus-check#7, corpus-check#9-12, corpus-check#39
    - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus_IdentifierInFenceIsNotACitation -v` reports PASS
    - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus_IdentifierInFenceIsNotACitation -v` @ 9ea54c07

20. [x] T20 Stop reporting a quoted string that a prohibition line forbids as missing

    - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md
    - covers: corpus-check#8, corpus-check#40
    - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus_ProhibitedStringIsNotMissing -v` reports PASS
    - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus_ProhibitedStringIsNotMissing -v` @ 42a435ef

21. [x] T21 Ignore code blocks in duplicate_text and count distinct shared passages

    - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md
    - covers: corpus-check#19-20, corpus-check#41-42
    - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus_DuplicateInFenceIsIgnored -v` reports PASS
    - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus_DuplicateInFenceIsIgnored -v` @ 80cd8391

22. [x] T22 Name the document that keeps a duplicated passage by type in an owner field

    - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md
    - covers: corpus-check#43
    - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus_DuplicateTextSuggestsOwner -v` reports PASS
    - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus_DuplicateTextSuggestsOwner -v` @ 19114756

23. [x] T24 Report two or more dated entries as a journal, specs without a surface included

    - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_check_test.go @.archcore/integrations/corpus-check.spec.md
    - covers: corpus-check#36, corpus-check#44
    - done when: `cd cli && go test ./internal/advisory -run TestCheckJournal_DatedEntries -v` reports PASS
    - proof: `cd cli && go test ./internal/advisory -run TestCheckJournal_DatedEntries -v` @ c0f6a3aa

### Phase 6: Instruction-file drift

24. [x] T23 Report an instruction-file line that restates or contradicts an accepted document, report-only

    - files: @plugin/plugins/archcore/skills/_shared/tracks/actualize.md @plugin/test/structure/loop-integrity.bats
    - covers: none
    - done when: `cd plugin && bats test/structure/loop-integrity.bats -f 'instruction-file drift is a report-only'` reports ok
    - proof: `cd plugin && bats test/structure/loop-integrity.bats -f 'instruction-file drift is a report-only'` @ 6ed98e12

## Waiting on

- Fresh blind labelling of 40–50 specs not used before, two raters, κ ≥ 0.8 on `surface` (owner: repository owner).
- Cleanup of the field corpora — hung plans, drafts already implemented, specs without `surface` — through the review batch in each corpus; out of scope for this plan (owner: repository owner).
- Acceptance of the amended constraint in `spec-surface-and-legacy-types.spec`: no blocking `archcore check` kind is added; the spec keeps its status until then (owner: repository owner).
- A bench run of sessions that never call archcore, to price the always-loaded schemas of about 6.1 KB (owner: bench maintainer).
- Human review of the paraphrased task set that carries the candidates evidence (owner: user).
- Acceptance of the two draft ADRs `read-tools-load-upfront-in-claude-code.adr` and `full-mode-names-the-next-ranked-rows.adr` (owner: repository owner).
- Confirmation that release 0.16.1 ships the `journal` kind; the review journal cleanup is gated on `cli-gte 0.16.1` (owner: repository owner).

## Acceptance Criteria

- `archcore check` reports `oversize` and `journal` findings on corpus B for the two journal documents named in the Goal, and exits 0 when they are the only new findings.
- `get_document` with `sections` returns the frontmatter and only those sections; without `sections` the reply is byte-identical to v0.16.0.
- A `for_path` row names the body size and the H2 outline, and the `for_path` response stays at or under 8,000 characters.
- `tools/list` is at most 24,000 bytes, and the writer bench after the cut creates every package document with no more precision findings and no more fix rounds than before it.
- `archcore check` on corpus A takes at most 3 s warm, median of 3 runs, and its findings equal the v0.16.0 report except the kinds this plan adds or narrows.
- `archcore status` on corpus B prints one line for all single-use tags.
- `scripts/old-plugin-integration.sh v0.16.0 <new binary> v0.15.13` passes: the v0.16.0 plugin integration suite runs against the branch CLI, and the v0.16.0 session-start hook prints `CORPUS` over the legacy-v0.15.13 corpus and changes no fixture file. No legacy-v0.16.0 corpus exists, so the third argument selects the older one.
- The session-start goldens have no edited line.
- `cd cli && go test ./...` and `make -C plugin test` pass.

## Dependencies

- T3 depends on T1 and T2.
- T5 depends on T6: the read-tool-cost Acceptance "for_path responses carry no new key" ends at its closeout.
- T5 serves T4: the outline names the sections that `get_document` returns. T4 and T5 share the H2 parser in @cli/internal/docs/sections.go.
- T1, T2 and T3 add Normative Behavior clauses 35, 36 and 37 to `corpus-check.spec`; T4 creates the clauses of `get-document.spec`; T5 adds clause 23 to `file-context-resolution.spec`.
- The Phase 2 journal cleanup depends on the first CLI release that ships `journal`, through its `cli-gte` gate.
- Phase 4 and Phase 5 measure on field corpora A, B and C read-only; their paths stay outside the repository.

## Declared Delta

- amend spec corpus-check — Normative Behavior: the `oversize` and `journal` kinds, `journal` skips plans, and a spec without `surface` reports dated entries only (T24 reverses the earlier exemption of such specs); neither kind joins the blocking set; rename map and directory moves for `unresolved_path`; fenced text is not a claim; `duplicate_text` counting and the owner suggestion.
- amend spec spec-surface-and-legacy-types — Constraints: "No `archcore check` kind is added" becomes "No blocking `archcore check` kind is added".
- amend spec search-documents — the file-context row carries the body size and the H2 outline.
- amend spec file-context-resolution — Surface row fields; behavior 7 admits accepted ADRs without a code reference after every rule and cpat.
- amend adr pathless-rules-are-general — accepted ADRs without a code reference reach the general rows after rules and cpats.
- adds: spec get-document — the `sections` parameter of `get_document`, created as draft.
- amend review contracts — `_shared/tracks/actualize.md` verdict rows, promotion ranking, journal cleanup and instruction-file drift; `_shared/tracks/closeout.md` Waiting on move; the auditor kind lists.
- retire: `.archcore/mcp/read-tool-cost.plan.md` at T6.
- retire: this plan at closeout, when every task is proven.
