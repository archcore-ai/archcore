---
title: "Document Status Transitions — Confirmed Closeout Ceremony, No Autonomous Acceptance"
status: accepted
tags:
  - "architecture"
  - "component:plugin"
  - "plugin"
  - "skills"
---

## Context

The status field carries three values — draft, accepted, rejected — and every track gate creates documents with `status: draft`, yet no gate in the six pre-extension tracks transitions a status: acceptance is manual `update_document` editing, and the corpus shows it (every accepted document was promoted by hand). The 2026-08-07 flow-coverage audit recorded this as a finding, and the flow-patterns research maps Kiro's per-phase approval flag onto `status: accepted` while measuring that non-blocking validation degrades to decoration.

## Decision

A document status changes only through an explicitly confirmed action: `closeout.accept` and the shipped-draft lines of `actualize.fix` transition draft → accepted after one user confirmation over a list that names every document, where a struck line leaves that document's status unchanged, `decision.resolve` sets an rfc to accepted or rejected on the recorded verdict, and every other transition stays a direct user-driven `update_document` — hooks, subagents, and unconfirmed gate steps MUST NOT change a status.

The user's own statement of a settled choice or constraint is that confirmation: an `adr`, `rule`, or `cpat` that records it is created `accepted` (user choice, 2026-12-26). The user's statement that the team agreed on a user path or a product outcome is the same confirmation: the `journey` or `prd` that records it is created `accepted` (user choice, 2026-12-31), and a `prd` with an open blocking exit check stays `draft` until its gate closes. A `journey` or `prd` with no word on agreement, a trial, a doubt, the agent's inference, and a spec or plan ahead of its code are created `draft`.

## Alternatives Considered

1. Auto-accept on merge (OpenSpec-style archive without confirmation) — rejected because the actualize track's temporal check treats `accepted` as verified canon (30-day draft flag, TODO scan on accepted documents), so unconfirmed promotion would grade unreviewed content as canon, and the flow-patterns research records non-blocking validation degrading to decoration.
2. Hook-driven transitions (PostToolUse promotes a document when `archcore doctor` passes) — ruled out because the plugin architecture holds the invariant that staleness detection never modifies a document autonomously, and every PostToolUse handler exits 0 as an advisory.
3. Richer status vocabulary (proposed / superseded per MADR 4.0) — deferred because the CLI schema pins three values and no consumer — grounding filters, hooks, dashboards — distinguishes more states yet.

4. One confirmation per document — replaced by the list, because a separate question for each draft adds exchanges and no control: the list names each document with its verify verdict, and the user can strike any line.

5. Create every document as `draft` and wait for closeout, the form of this decision until 2026-12-26 — rejected because the user had already confirmed it and no later step asked again: in a field corpus the rules stayed `draft`, and file context delivered accepted rules only.

## Consequences

- Positive: a rule the user states binds the next edit without a second confirmation.
- Negative: an agent that misreads a trial as settled creates canon. `make test-record-bench` measures that error with two cases.
- Positive: draft → accepted becomes a gated, auditable ceremony at feature completion; the health dashboard's draft count starts to measure genuinely unfinished work. [expected]
- Positive: the rfc lifecycle closes — an accepted proposal leaves an `adr` trail through `extends`, a rejected one is queryable as `status: rejected`. [expected]
- Positive: closeout asks once for all drafts of a feature, whatever their number.
- Negative: a user can confirm the list without reading every line, so an unread draft can become canon. The verify verdict on each line is the remaining safeguard.
- Negative: bulk acceptance of a large init seed (up to 40 hotspot specs at deep depth) stays manual, because the list covers only the drafts in the closeout or review scope. [expected]

## Superseded when

- The CLI gains a machine-validated acceptance gate — a doctor check promoted to blocking that verifies a document against code without user confirmation.
- The status schema grows beyond draft / accepted / rejected.
