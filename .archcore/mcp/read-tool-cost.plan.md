---
title: "Read-Tool Cost: alwaysLoad on search_documents and get_document, and Byte-Capped Full-Mode Candidates"
status: draft
tags:
  - "component:cli"
  - "mcp"
---

## Goal

The `archcore mcp` server gets two additive read-tool changes:

1. `search_documents` and `get_document` carry `_meta {"anthropic/alwaysLoad": true}`. Claude Code then keeps their schemas out of tool search, and the first read needs one turn less.
2. `search_documents` with `mode="full"` returns `candidates` and `candidates_more`. `candidates` names up to 20 ranked rows after the page. A candidate never removes a `results` row or shortens a body below its floor.

Plugin code does not change. Two decisions and three amendments to accepted documents record the change.

## Tasks

### Phase 1: Canon

1. [ ] T1 Record the per-tool alwaysLoad decision as a draft ADR

   - files: @.archcore/mcp/read-tools-load-upfront-in-claude-code.adr.md
   - covers: none
   - done when: `get_document` on the new path returns status `draft` with Context, Decision, Alternatives, Consequences
   - proof: —

2. [ ] T2 Record the full-mode candidates decision as a draft ADR

   - files: @.archcore/mcp/full-mode-names-the-next-ranked-rows.adr.md
   - covers: none
   - done when: `get_document` on the new path returns status `draft` and names the cap 20 and the ceiling 4,096 bytes
   - proof: —

3. [ ] T3 Add candidates to the search contract Outputs, a new §14, Constraints, and Conformance

   - files: @.archcore/mcp/search-documents.spec.md
   - covers: none
   - done when: `get_document` shows the key order with `candidates, candidates_more` after `index` and §14.1–§14.9
   - proof: —

4. [ ] T4 Add the candidates bullet and the budget consequence to the two accepted ADRs

   - files: @.archcore/mcp/search-documents-matching-not-presentation.adr.md @.archcore/mcp/read-tool-responses-survive-host-truncation.adr.md
   - covers: none
   - done when: `search_documents` content `candidates` returns both ADRs
   - proof: —

5. [ ] T5 Link the new ADRs, the spec, and this plan

   - files: @.archcore/.sync-state.json
   - covers: none
   - done when: `list_relations` on this plan shows `implements` to the spec and `depends_on` to both ADRs
   - proof: —

### Phase 2: CLI code and tests

Covers: search-documents#14.1-14.9; expand when Phase 1 is proven. Files: @cli/internal/mcp/tools/common.go @cli/internal/mcp/tools/get_document.go @cli/internal/mcp/tools/search_documents.go @cli/internal/mcp/tools/response_budget.go @cli/internal/mcp/tools/search_candidates_test.go @cli/internal/mcp/tools/search_envelope_spec_test.go @cli/internal/mcp/tools/response_budget_test.go @cli/internal/mcp/tool_description_spec_test.go @cli/internal/mcp/integration/lifecycle_test.go

### Phase 3: Plugin shape test, gates, and mutation probes

Covers: none; expand when Phase 2 is proven. Files: @plugin/test/integration/search-response-shape.bats

## Acceptance Criteria

- `cd cli && go test ./... -count=1` passes.
- `cd cli && golangci-lint run ./...` reports no issue.
- `make verify` and `make test-integration` pass.
- A long-title fixture keeps the same number of `results` rows with and without candidates, and the response stays at or under 40,000 bytes.
- `ListTools` shows `_meta["anthropic/alwaysLoad"]` on `search_documents` and `get_document` only.
- Each mutation probe listed for Phase 3 makes at least one test fail.
- Snippets and `for_path` responses carry no new key.

## Dependencies

- @.archcore/mcp/search-documents.spec.md
- @.archcore/mcp/read-tool-responses-survive-host-truncation.adr.md
- @.archcore/mcp/tool-descriptions-fit-the-host-cap.adr.md
- Claude Code documents per-tool `_meta["anthropic/alwaysLoad"]` (code.claude.com/docs/en/mcp, section "Mark a tool to load upfront or stay deferred").

## Waiting on

- A bench run of sessions that never call archcore, to price the always-loaded schemas of about 6.1 KB (owner: bench maintainer).
- Human review of the paraphrased task set that carries the candidates evidence (owner: user).

## Declared Delta

- add: `.archcore/mcp/read-tools-load-upfront-in-claude-code.adr.md`
- add: `.archcore/mcp/full-mode-names-the-next-ranked-rows.adr.md`
- amend: `.archcore/mcp/search-documents.spec.md` — Outputs key order, §14, Constraints, Conformance
- amend: `.archcore/mcp/search-documents-matching-not-presentation.adr.md` — one bullet under "What stays on the matching side"
- amend: `.archcore/mcp/read-tool-responses-survive-host-truncation.adr.md` — one Consequences line
- retire: this plan at closeout, when every task is proven
