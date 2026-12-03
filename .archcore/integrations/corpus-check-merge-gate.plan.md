---
title: "archcore check as a Merge Gate: machine_path and finished_plan Kinds, Automatic Branch Base, Exit 1 on a New Blocking Finding"
status: draft
tags:
  - "component:cli"
  - "precision"
  - "review"
---

## Goal

An orchestrator runs `archcore check`, with no flag, after a stage or before a merge and gets a pass or fail verdict on what the branch added. The command replaces a project-side wrapper script that ran `archcore check` twice in two worktrees and diffed the capped JSON.

The `findings` list stays the full list of today, because released plugins read it (@plugin/plugins/archcore/skills/_shared/tracks/actualize.md check 4). The exit code changes: exit 1 when the branch added a blocking finding. The owner accepted that change at the plan gate.

Contract: `corpus-check.spec` behaviors 23–33 and failure rules 4–8.

## Tasks

### Phase 1: Two new kinds

1. [x] T1 Report machine_path for absolute home, temp, and drive paths outside fenced blocks

   - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_delta_test.go
   - covers: corpus-check#23
   - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus_MachinePath` passes; the test seeds a home path under the user `example` in backticks and as a link target, and look-alikes: a URL, a `~/` path, a fenced path, an elided path, a two-segment temp path, a lowercase `users` route
   - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus_MachinePath` @ b42ad6c0

2. [x] T2 Report finished_plan for a draft proof-tracked plan through docs.ParsePlanProgress

   - files: @cli/internal/advisory/corpus_check.go @cli/internal/advisory/corpus_delta_test.go
   - covers: corpus-check#24-25
   - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus_FinishedPlan` passes; look-alikes: a legacy `- [x]` plan, one open task, a claimed task without proof, an accepted plan, a checkbox in Acceptance Criteria
   - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus_FinishedPlan` @ b42ad6c0

### Phase 2: Branch base and new findings

3. [x] T3 Compare the findings with the closest branch base and mark the new ones before the cap

   - files: @cli/internal/git/base.go @cli/internal/advisory/corpus_delta.go @cli/internal/advisory/corpus_delta_test.go
   - covers: corpus-check#26-31, corpus-check#F4-F8
   - done when: `cd cli && go test ./internal/advisory -run TestCheckCorpus` passes
   - proof: `cd cli && go test ./internal/advisory -run TestCheckCorpus` @ b42ad6c0

### Phase 3: Exit on a new blocking finding

4. [x] T4 Exit 1 on a new blocking finding and name the count and kinds on stderr

   - files: @cli/cmd/check.go @cli/cmd/check_test.go
   - covers: corpus-check#32-33
   - done when: `cd cli && go test ./cmd -run TestCheck_` passes
   - proof: `cd cli && go test ./cmd -run TestCheck_` @ b42ad6c0

## Waiting on

- The field project replaces its wrapper script with `archcore check` and pins the CLI version that ships it (owner: field project maintainer).

## Acceptance Criteria

- `archcore check` prints every key it printed before; `new`, `new_totals`, and `base` are additive.
- `cd cli && go test ./...` passes.
- On `dev` with a clean tree, `archcore check` exits 0 and reports no new finding.
- A branch that adds a backticked home path to a spec exits 1; the finding carries `new: true` and leads `findings`.

## Dependencies

- @cli/internal/docs/plan_progress.go — `ParsePlanProgress` reads the proof-tracked form; `finished_plan` reuses it.
- `plan-contract` recognition rule 3 — `finished_plan` skips legacy plans to keep that rule.
- `plugin-cli-compatibility.rule` (local, `.archcore/integrations/`) rule 1 — the invocation and the output keys stay; only the exit code changes, by owner decision.

## Declared Delta

- adds: `corpus-check.spec` → Surface: exit codes, `new`, `new_totals`, `base`, base candidates and choice, kinds `machine_path` and `finished_plan`, machine path, finding identity, blocking finding.
- adds: `corpus-check.spec` → behaviors 23–33 and failure rules 4–8.
- modifies: `corpus-check.spec` → the "never a verdict" invariant: the exit code reflects only new blocking findings.
- adds: `corpus-check.spec` → invariants on the head side, renamed documents, and the unchanged `findings` list.
- unchanged: flags, output keys, the cap of 40; the plugin runtime and `bin/check-references`.
- modifies: the local `plugin-cli-compatibility.rule` rule 1 → adds `check` (owner decision).
- adds: the actualize track's check 4 → exit 1 with JSON on stdout is a verdict.
