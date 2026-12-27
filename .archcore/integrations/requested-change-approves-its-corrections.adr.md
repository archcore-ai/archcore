---
title: "The User's Order Covers the Correction of Every Document It Makes Wrong"
status: accepted
tags:
  - "component:cli"
  - "component:plugin"
  - "integrations"
  - "mcp"
  - "skills"
---

## Context

Agents noticed a stale document and then asked for permission to correct it. In a field corpus of agent sessions from December 2026, 57 of 85 questions about documents were unneeded: the user answered yes to 26, left 22 without an answer, ignored 9, and refused none. In 39 of the 57 the agent's own ordered change had made the document wrong. The texts that Archcore shipped asked for this: `update_document` said "Confirm the intended changes with the user if possible", the managed block said "offer to capture it", and the actualize, closeout, and describe tracks in `@plugin/plugins/archcore/skills/_shared/tracks/` waited for a confirmation before every update.

## Decision

A change that the user orders covers the correction of every `.archcore/` document it makes wrong, accepted or not: the agent corrects only the false statement in the same task, keeps the status, asks nothing, and names the document in one line of its reply.

The same order covers a record of what the user settles in the task, preferably inside the document that owns the subject. A reversed decision gets a new document that supersedes the old one, so the reason for the old choice survives. The old document keeps its status: the `supersedes` relation marks it, and a part of it can still stand.

The side test limits the permission. The user's words or a plan the user approved must order the new behavior; a lookup settles only a reference, such as a moved path or a renamed identifier, and never an obligation. Without such an order, the agent fixes the code, or reports an authority conflict and waits (`@plugin/plugins/archcore/skills/_shared/verdict-contract.md`). Code, a passing test, and a commit message prove no order.

The agent still asks before it removes a document, goes against an accepted rule or decision outside the request, or accepts a document that the user did not settle. The permission covers local documents only: a write to a global source still needs the user's own request.

## Alternatives Considered

1. Keep one confirmation per correction — rejected because the user refused none of 57 such questions, so the question added a turn and no control. An unanswered question left the document wrong.
2. A Stop hook that blocks the end of a turn until the documents are current — rejected because the agents in 23 field sessions with a stale document all noticed it. The missing part was permission, not detection, and a blocking hook breaks the advisory contract of the hooks.
3. Correct every document that disagrees with the code — rejected because the code then becomes its own proof. One field session weakened an accepted rule on an order that the agent had invented.
4. A project setting that switches the questions off — rejected because each project would have to find it, and a project that wants an approval step can already write that line in its instruction file.
5. Edit a reversed decision in place — rejected because the old reason disappears. The first wording of the tool description caused this in 1 of 3 record-bench runs, and one sentence about a superseding `adr` stopped it in 10 of 10.

## Consequences

Positive:

- Runs that left a wrong document fell from 27 of 55 to 0 of 55 on Haiku 5.5, and from 2 of 22 to 0 of 22 on Opus 5.6 (upkeep bench, 2026-12-28; `delta-routing-bench.doc` holds the table).
- A closeout asks at most one question about contradictions, a list of every authority conflict, instead of one question per document.

Negative:

- A wrong correction reaches the working tree without a prior question. The remaining checks are the line in the reply, the diff, and `/archcore:review`.
- A line in a project's own instruction file wins over this policy. With a line in `CLAUDE.md` that asks for the owner's approval of each change to an accepted document, Opus 5.6 corrected 0 of 4 documents. With a line that names the requested change as the approval, it corrected 4 of 4 (upkeep bench, 2026-12-28).
- The managed block moves to v4, the third body change since 2026-10-09, so each project sees one refresh notice until `archcore instructions install` runs. Three changes in one quarter meet a revisit condition of `managed-block-version-and-staleness-advisory.adr`. This decision keeps the version scheme and leaves that question open.

## Superseded when

- A field corpus shows 2 or more corrections that a user reverted because no order existed for them.
- The upkeep bench case `unordered-break` or `code-wrong` fails in 2 of 3 repetitions on a supported model.
