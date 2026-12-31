---
title: "Track Layer — Gated Flows Beneath the Command Surface"
status: accepted
tags:
  - "architecture"
  - "component:plugin"
  - "plugin"
  - "skills"
---

## Purpose & Scope

This spec defines the track layer: gated flows that layer-1 commands route into without a user-visible track menu. Normative for track files under @plugin/plugins/archcore/skills/_shared/tracks/ and for the skills that execute them (`plan`, `review`). Out of scope: interview mechanics and per-type content contracts.

## Surface

- Track files: `skills/_shared/tracks/<track-id>.md`; gates as `### gate: <track>.<stage>` sections. A track identifier and a gate address are internal names; the user names only a free-text subject or scope.
- Catalog: `sdd` (frame → require → design → illustrate → decompose; the path instrument of the conductor produces a `journey` outside this track, with or without a `prd`), `decision` (classify → rule | adr | rfc, an adr → cascade; resolution entry `decision.resolve` on an existing rfc draft), `describe` (read code and feature files → draft spec/doc/guide/task-type/scenario → clarify gaps), `actualize` (scope diff → findings, migration candidates, and open choices → corrections, then a confirmed batch), `research` (frame → gather → coverage synthesis or recommendation; standalone evidence exits at gather), `closeout` (verify plan against branch diff, with scenario readiness and spec coverage reported → canon merge, with a question only about an authority conflict → confirmed draft → accepted status transitions → durable-context capture → removal of a completed plan, with a question only when git does not hold its text or a Waiting on item is open → confirmed removal of a journey covered by a spec and an implementing scenario).
- Primary executors: `plan` → sdd, research, decision, describe; `review` → actualize, closeout, with the durable-context selection (`@plugin/plugins/archcore/skills/_shared/durable-context-selection.md`) as the one capture procedure for every type, experience types included; `decision`, `describe`, and `research` are callable from `review`. The Present-state entry of @plugin/plugins/archcore/skills/_shared/delta-routing.md is the common entry into the decision, describe, and research tracks and the path instrument. Context resolution, not a mode word, selects the track.
- Gate record fields and the `<!-- archcore:track -->` state block are defined in @plugin/plugins/archcore/skills/_shared/gate-contract.md. A legacy block may carry `route` and `delta`, which the plan conductor reads as the claim ledger on resume.

## Normative Behavior

1. WHEN routing resolves, the executing skill MUST read signals in this order: type request, open drafts, canon, code, branch state, wording.
2. The executing skill MUST NOT ask the user to choose a track.
3. The executing skill MUST derive questions from unresolved material information needs without changing the track choice.
4. WHEN a gate opens, the executing skill MUST evaluate `skip_when` before any other gate step.
5. WHEN documents or the request satisfy a gate's entry conditions, the executing skill MUST NOT skip the gate's elicitation checks on that ground alone.
6. WHEN a gate produces a document, the executing skill MUST create it with `status: draft` via `create_document`, except under behaviors 6a and 6b.
6a. WHEN the user stated the choice or constraint of an `adr`, `rule`, or `cpat` as settled, the executing skill MUST create it with `status: accepted`.
6b. WHEN the user said the team agreed on the path of a `journey` or the outcome of a `prd`, the executing skill MUST create it with `status: accepted`, except under behavior 6c.
6c. WHILE a blocking exit check of a `prd` is open, the executing skill MUST keep that `prd` at `status: draft`.
7. WHEN all `blocking` exit checks pass, the executing skill MUST advance the state block's `gate` field to the next stage.
8. IF an `advisory` exit check fails, THEN the executing skill MUST proceed to the next gate and report the finding.
9. WHEN a track exits outside the plan conductor, the executing skill MUST remove the state block from the artifact.
10. WHEN a skill opens a draft carrying a state block, the skill MUST resume at the earliest gate whose exit checks have not passed.
11. WHILE resuming, the executing skill MUST NOT re-ask questions recorded in `asked` or answered under `## Clarifications`.
12. The review skill MAY run a gate in the reverse direction (code → document) with entry evidence pre-filled from git.
13. WHEN a gate closes, the executing skill MUST persist answers and the state block in one `update_document` call.
14. WHEN the user confirms a status transition, the executing skill MAY apply that transition through the owning gate or `update_document`.
14a. WHEN a lookup, the user's own words, or a plan the user approved settle a finding as `spec-wrong`, the executing skill MUST correct the document without a confirmation question.
15. A hook or subagent MUST NOT change a document status.

16. WHEN the request text names the type `research`, the research instrument MUST fix its product to `research`, subject to the engine gate.
17. WHEN the request text names the type `rnd`, the research instrument MUST fix its product to `rnd`.
18. WHEN no type is fixed, the research instrument MUST choose the product by its closing test.
19. The research instrument MUST close `research` on declared scope coverage.
20. The research instrument MUST close `rnd` on an evidenced recommendation.
21. WHEN resuming an artifact, the research instrument MUST preserve its filename type.
22. WHEN a request supplies one external material and no investigation, the research instrument MUST enter gather without a parent investigation.
23. WHEN standalone evidence has no identified consumer, the research instrument MAY create its draft without a relation.
24. WHEN gather creates dependent evidence, the research instrument MUST persist pending paths and edges before the evidence write.
25. WHEN gather creates dependent evidence, the research instrument MUST add its first evidential edge before gate close.
26. WHEN an evidence operation fails, the research instrument MUST retain successful writes for retry.
27. WHEN an evidence operation fails, the research instrument MUST leave gather open.
28. WHEN resuming a pending evidence operation, the research instrument MUST reconcile existing documents and edges before retrying.
29. WHEN using new vocabulary, the executing skill MUST apply @plugin/plugins/archcore/skills/_shared/research-compatibility.md before the first affected MCP call.
30. WHEN standalone evidence completes gather, the research instrument MUST exit the track.
31. WHEN a research state field contradicts the filename type, the research instrument MUST report a blocking state error.
32. WHEN using the actor-subject vocabulary, the executing skill MUST apply @plugin/plugins/archcore/skills/_shared/actor-subject-compatibility.md before the first affected MCP call.
33. WHEN a request states a settled constraint or choice, and neither the request nor the evidence names `adr` or a rejected alternative, `decision.classify` MUST route to `decision.rule`, except under behaviors 43b, 44, 44a, 44d, and 45.
34. The `decision.rule` gate MUST NOT create an `adr`.
35. The describe track MUST NOT produce a `journey`.
36. WHILE the conductor's selection has instruments left, the executing skill MUST keep the state block on the newest draft.
37. IF an earlier gate of a resumed track fails a blocking exit check, THEN the executing skill MUST resume there despite its `skip_when`.
38. IF a state block names a track that the executing command does not run, THEN the executing skill MUST NOT write to that draft.
39. IF a state block names a track that the executing command does not run, THEN the executing skill MUST name the command that resumes it.
40. WHEN a resume finds several drafts with a state block and the request names none, the executing skill MUST ask one question listing them.
41. The closeout track MUST NOT transition the status of a document that carries a state block.
42. The closeout track MUST NOT transition the status of an `rfc`.
43. WHEN a decision request would replace a local `adr`, `decision.classify` MUST record that `adr` as the replaced decision.
43a. WHEN a request would replace a local `rule`, `decision.classify` MUST record that `rule` as the replaced document.
43b. WHEN a request would replace a local `adr` and the subject names no type, `decision.classify` MUST route to `decision.adr`.
44. WHEN a local `adr` already records the requested choice, `decision.classify` MUST exit without a write, except under behaviors 44b and 44d.
44a. WHEN a local `rule` already states the requested constraint, `decision.classify` MUST exit without a write, except under behavior 44d.
44b. WHEN a request binds future work and only a local `adr` records the choice, `decision.classify` MUST route to `decision.rule`.
44c. WHEN the subject names `rule`, `adr`, or `rfc`, `decision.classify` MUST still check for an existing document on the topic.
44d. WHEN the subject names a type and no local document of that type records the choice, `decision.classify` MUST route to the gate of that type.
45. WHEN an open `rfc` draft covers the topic and a verdict is stated, `decision.classify` MUST route to `decision.resolve`.
46. WHEN the selection's last instrument closes, the executing skill MUST remove the state block from the artifact.
47. WHEN context resolution completes, the executing skill MUST report the inferred scope in one line before the first write.
48. WHEN a decision request names no chosen option, `decision.classify` MUST offer three exits in one question: record now, `rfc`, or investigation first.
49. WHEN a decision request has no recorded facts and no named reviewer, `decision.classify` MUST recommend investigation first.
50. WHEN the user answers "you decide" at `decision.classify`, the executing skill MUST take the recommended exit.

## Constraints & Invariants

- Constraint: a track MUST NOT appear as a palette command.
- Constraint: every gate MUST declare `skip_when`.
- Constraint: every exit check MUST carry the tag `blocking` or `advisory`.
- Constraint: a gate MUST reference shared contracts by path.
- Constraint: a gate MUST NOT restate a shared contract's rules.
- Invariant: adding a track changes one new track file plus one routing-table row per calling skill, and no other file.
- Exception: research gather may checkpoint pending evidence operations before its single gate-close update; the shared gate contract owns the exception.
- Constraint: research and rnd belong to vision; evidence belongs to knowledge.
- Constraint: scenario belongs to knowledge; journey belongs to vision; `sdd.require` produces only a `prd`, and the path instrument of the conductor produces a `journey`.
- Constraint: explicit standalone evidence satisfies frame through the request; no upstream investigation is required.
- Constraint: required research and evidence sections follow the CLI templates; the track records method without prescribing one.
- Invariant: the draft artifact is the only carrier of persisted track state; no side file holds it. A document created `accepted` carries no state block, so clauses 7, 9, and 13 bind drafts only and its next gate runs in the same invocation.
- Exception: import preview rows and tier `S` row results stay in the current session without a state block. The shared gate contract owns this exception.

## Failure Behavior

1. IF a `blocking` exit check fails, THEN the executing skill MUST stop at the current gate and report the failed check.
2. IF an upstream document required by an entry condition is missing, THEN the executing skill MUST route to the earliest gate that produces it.
3. IF a recorded stage is absent, THEN the executing skill MUST resume at the first gate with unmet entry conditions.
4. WHEN recovering from an absent stage, the executing skill MUST preserve recorded clarifications.
5. IF a `blocking` exit check stops the gate, THEN the executing skill MUST persist the state block with the current `gate` value.
6. IF a `blocking` exit check stops the gate, THEN the executing skill MUST persist accepted answers in that same `update_document` call.
7. IF an interruption left a recorded question unanswered and undelegated, THEN the executing skill MAY re-ask it within the budget, despite behavior 11.

## Conformance

A track file and its executing skills are conformant when they satisfy behaviors 1–51, hold all invariants, and degrade per the failure rules.
