---
title: "The Situation Selects the Document Type on Every Write Path"
status: accepted
tags:
  - "component:cli"
  - "component:plugin"
  - "document-types"
  - "mcp"
  - "skills"
---

## Context

On 2026-12-31 a measurement over three field corpora (695 documents; 186 `create_document` calls in 30 days of Claude Code sessions and 20 days of Codex threads) showed that 104 of the 186 calls ran with no skill loaded, so the description in `@cli/internal/mcp/tools/create_document.go` selected the type there. That description listed `prd`, `rnd`, `evidence`, `scenario`, and `journey` under "create only when the user or a skill asks", and the conductor in `@plugin/plugins/archcore/skills/_shared/delta-routing.md`, the one text that selects them, was opened in 7 of 45 pipeline planning sessions. The corpora held 7 `rfc`, 6 `rnd`, 2 `evidence`, and 4 `journey` documents, while 19 of 57 draft `adr` documents carried open-choice wording and 71 `adr`, `spec`, and `rule` documents cited an external URL with a supporting `research` or `evidence` relation on 21 of them (word-search estimates, not a reading of each document).

## Decision

Adopted situation-selected types on every write path (owner choice, 2026-12-31): the `create_document` description lists `rfc`, `rnd`, `evidence`, `journey`, `scenario`, and `prd` among the types an agent writes unasked, each with the situation that selects it, and step 6 of the managed block in `@cli/internal/agents/instructions.go`, added in block v5, names the situations for `rfc`, `rnd`, `evidence`, and `journey`.

Block v6 narrows the `rfc` situation to a choice the user named as open; a question of the agent's own goes into the document it writes or its reply (owner choice, 2026-12-31). In isolated runs of v0.20.0 on Claude Haiku 5.5, 5 of 20 runs added an `rfc` nobody asked for, and 0 of 20 did with the narrower text.

## Alternatives Considered

1. Keep the five types on the on-request list (the description text of 2026-12-26) — rejected because the direct write path then never produces them, and the agent substitutes a draft `adr`, an inline URL, or a task inside a `plan`.
2. Keep the situations only in the plugin conductor and raise the share of sessions that open the conductor — rejected because 104 of 186 writes ran with no skill loaded, and a pipeline stage opened a track file in 3 of 45 planning sessions.
3. Remove the under-used types — rejected because the owner named `journey`, `rnd`, and `evidence` under-used on 2026-12-31, not unneeded.
4. Write an `evidence` for every cited external source — rejected because a corpus holds only what the code cannot say; the condition is a material whose error overturns the claim.
5. Move `idea`, `research`, `task-type`, and `cpat` off the on-request list as well — deferred because 78% of `idea` and 60% of `research` documents in the corpora were opened in no session, and the owner questions `cpat`. The owner chose on 2026-12-31 to move away from `task-type`: a repeated procedure is written as a `guide`, and the type stays in the engine until its removal is decided.

## Consequences

Positive:

- [expected] An open choice is recorded as an `rfc` instead of a draft `adr`; the baseline is 19 of 57 draft `adr` documents with open-choice wording on 2026-12-31.
- [expected] A choice that waits for a missing fact is recorded as an `rnd` instead of a task inside a `plan`; the baseline is 2 of 46 `plan` documents related to an `rnd` or a `research`.
- [expected] A `journey` no longer waits for a `prd`; the baseline is 4 `journey` documents against 132 `spec` documents.
- Every situation line sits inside the first 2,048 UTF-16 units of the description (the last one ends at unit 1,232), per `tool-descriptions-fit-the-host-cap.adr`.

Negative:

- [expected] More documents per task on the direct write path; no measurement exists yet.
- The description lost the core-section lines of `doc`, `idea`, `research`, `task-type`, and `cpat` to stay inside the 24,000-byte `tools/list` budget (24,277 bytes before the cut); the template returned for an omitted `content` still carries them.
- Every project that carries a block older than v6 receives the outdated-block advisory until `archcore instructions install` runs.
- A conflict the agent finds between the request and an accepted `adr` is written in the `spec` or the reply, not in a separate `rfc`.
- A `scenario` is described as flows and examples of one linked `spec`, written when a user sees the behavior; it needs the `spec` and no code, at planning or at review. The description adds that the `spec` itself holds no examples, because an agent told to record examples "for the spec" added an Examples section to the `spec`.

## Superseded when

- A repeat of the 2026-12-31 measurement, 21 days after the release, shows no rise in `rfc`, `rnd`, `evidence`, or `journey` documents created with no skill loaded.
- Reviews reject or remove more than 1 in 3 of the documents of these six types that an agent created unasked.
