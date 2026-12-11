---
title: "Full-Mode search_documents Names the Next Ranked Rows as candidates"
status: accepted
tags:
  - "component:cli"
  - "mcp"
---

## Context

`search_documents` in `mode="full"` returns 3 bodies by default. On paraphrased questions, the target document sat at rank 4–20 in 31 of 60 first searches (measured by the bench run; not re-verified in this repository). An agent that saw only the bodies searched again.

## Decision

Under `mode="full"`, the response carries `candidates`: `path`, `title`, and `source_id` of up to `searchCandidateCap` (20) rows in §7 rank order that are not on the page. `candidates_more` counts the remaining ranked rows.

- Candidates fit `searchCandidateByteBudget` (4,096 bytes).
- Inside the 40,000-byte response budget, candidates leave from the tail before any row leaves the page.
- A candidate cut does not set `truncated`.
- Neither field appears under `for_path`, in `mode="snippets"`, or on an empty page.

The contract is `search-documents.spec` §14. The code is @cli/internal/mcp/tools/search_documents.go and @cli/internal/mcp/tools/response_budget.go.

## Alternatives

- A larger full-mode default limit. Rejected: more bodies cost more bytes than titles.
- No change.

## Consequences

- Bench evidence: turns −0.50 (95% CI −0.77 to −0.25); cost −$0.0036 (95% CI −0.0085 to +0.0014), not significant.
- An agent wrote the paraphrase set. [assumption: the set represents real questions]
- The `search_documents` description has 4 of 2,048 units of headroom left. To make room for the candidates sentence, the description drops "path_ref matches @-notation and qualified bare paths. source scopes to \"local\", \"global\", or a declared source id." The `path_ref` and `source` parameter descriptions still carry both facts.
- Candidates may take body bytes above the 1,024-byte floor. A candidate never removes a row and never cuts a body below its floor.
