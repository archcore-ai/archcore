---
title: "Plan Opens and Review Closes: the document Command Is Removed and Its Routing Moves to the Conductor"
status: accepted
tags:
  - "architecture"
  - "commands"
  - "component:plugin"
  - "plugin"
  - "skills"
---

## Context

In 30 days of Claude Code sessions measured on 2026-12-30, a person typed `/archcore:plan` 4 times, `/archcore:review` 3 times, and `/archcore:document` 0 times; the `document` skill loaded in 6 sessions, 4 of them on a test stand. Of 186 `create_document` calls, 104 ran with no skill loaded, and a later read reached those documents at the same rate as documents a track produced (74 of 78 against 19 of 20). The `document` skill held the only entry into the decision, describe, and research tracks for a present fact, so a pipeline that calls only `plan` and `review` never reached that entry. On 2026-12-31 the owner chose to remove the command and keep the entry.

## Decision

Removed the `document` skill and its command wrapper after plugin 0.19.2 and moved its routing table and its Named type path into `@plugin/plugins/archcore/skills/_shared/delta-routing.md` as the Present-state entry, which `plan` reads for a request and `review` reads for a finding of the branch; `plan` opens a document, `review` closes what is open, and between the two the agent writes with `create_document`.

## Alternatives Considered

1. Keep the four-command palette of `four-command-palette.adr` — rejected because no person typed `/archcore:document` in the measured 30 days, and the track entry it owned stayed out of reach of every `plan` and `review` run.
2. Remove the `document` skill together with the decision, describe, and research tracks — rejected because the decision track produced an `adr` in 10 of the 11 sessions that opened it, and the owner required the common entry into the tracks to stay.
3. Move the routing table into each of `plan/SKILL.md` and `review/SKILL.md` — rejected because two copies of one table drift, and the conductor file is already loaded by `plan` at its Select step.

## Consequences

Positive:

- The palette holds three commands, `init`, `plan`, and `review`, on every host; `test/structure/skills.bats` fails when a fourth `SKILL.md` appears.
- A request that states a present fact reaches `decision.classify`, `decision.resolve`, `describe.read`, or `research.frame` from `/archcore:plan`, through one table.
- `/archcore:review` asks the verdict of every draft `rfc` and of every draft `rnd` with a recorded Recommendation in its one confirmed batch, so an open choice has a closing step.
- A `journey` is produced by the path instrument without a `prd`.
- A `scenario` needs a covering `spec` and no code: `plan` writes it at `sdd.illustrate`, and `review` writes one for behavior that runs and has none.

Negative:

- The `plan` description carries the former `document` trigger phrases and holds 1,011 of the 1,024 characters the Agent Skills limit allows, so a new trigger phrase needs an old one removed.
- A host that auto-invokes a skill for "we decided" now loads `plan`, whose name does not describe that request. [expected]
- The `/archcore:document` command stops working for a user who typed it; the plugin README maps each retired form to `/archcore:plan`.
- The durable-context selection of `review` no longer proposes a `cpat` or a `task-type`; a `cpat` needs capture wording or a named type, and a `task-type` needs a named type.

## Superseded when

- The same 30-day measurement, repeated after two releases, shows that a person types a command to record a present fact in more than 10 sessions and `plan` misroutes more than 2 of them.
- The share of open choices recorded as a draft `adr` does not fall below the measured 19 of 57 within 60 days of the release.
