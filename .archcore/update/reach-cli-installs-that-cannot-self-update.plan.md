---
title: "Reach CLI Installs That Cannot Self-Update After the Repository Move"
status: draft
tags:
  - "component:plugin"
  - "hooks"
  - "update"
---

## Goal

A CLI at v0.8.7 or older asks the archived `archcore-ai/cli` for its latest release and reports "Already up to date (v0.8.7)". A v0.10.1 CLI asks `archcore-ai/plugin`, gets a 301 without `/releases/tag/`, and fails with "unexpected redirect" (`curl -sI https://github.com/archcore-ai/plugin/releases/latest`, 2026-12-04). `unified-release-from-the-monorepo.adr` alternative 4 sends these installs through a fresh installer run, but nothing tells them to do that: the session-start advisory trusts `archcore update --check` (@plugin/plugins/archcore/bin/session-start), and six hint texts name `archcore update`.

After this plan, the plugin names the installer to every CLI older than v0.10.2, through the plugin's own update channel.

## Tasks

### Phase 1: Plugin names the installer to pre-move CLIs

1. [ ] T1 Replace the update advisory with a reinstall notice when `cli-gte 0.10.2` returns no

   - files: @plugin/plugins/archcore/bin/session-start @plugin/test/unit/session-start.bats @plugin/test/helpers/common.bash @plugin/test/unit/session-start-goldens.bats @plugin/test/unit/session-start-copilot-wiring.bats @plugin/test/unit/session-start-codex-stdout.bats @.archcore/plugin/hooks-validation-system.spec.md
   - covers: hooks-validation-system#13, hooks-validation-system#F3
   - done when: `bats plugin/test/unit/session-start.bats -f "pre-move"` passes "pre-move CLI: names the installer, skips update --check"
   - proof: —

2. [ ] T2 Name the installer in the outside-project hint when the CLI predates v0.10.2

   - files: @plugin/plugins/archcore/bin/session-start @plugin/test/unit/session-start-outside-project.bats
   - covers: none
   - done when: `bats plugin/test/unit/session-start-outside-project.bats -f "pre-move"` passes
   - proof: —

3. [ ] T3 Name the installer beside every `archcore update` hint in skills and the plugin README

   - files: @plugin/plugins/archcore/skills/init/lib/host-wiring.md @plugin/plugins/archcore/skills/_shared/globals.md @plugin/plugins/archcore/skills/_shared/target-project.md @plugin/README.md @plugin/test/structure/update-hints.bats
   - covers: none
   - done when: `bats plugin/test/structure/update-hints.bats` passes "every archcore update hint names the installer"
   - proof: —

4. [ ] T4 Name the installer in the OpenCode warning for a CLI below the gate

   - files: @plugin/plugins/opencode/src/bridge.ts @plugin/plugins/opencode/src/bridge.test.ts
   - covers: none
   - done when: `cd plugin/plugins/opencode && bun test src/bridge.test.ts` passes "spawns no launcher when the CLI is older than 0.10.0"
   - proof: —

5. [ ] T5 Run the plugin suites and a mutation probe on the version gate

   - files: none
   - covers: none
   - done when: `make -C plugin test-unit test-structure test-opencode` passes, and fails with the T1 gate removed
   - proof: —

## Waiting on

- Decision to publish one bridge release in `archcore-ai/cli`, which reverses declined alternative 4 of `unified-release-from-the-monorepo.adr` (owner: repository owner).
- Bridge release, if approved: unarchive, publish a release with the current assets, archive again (owner: repository owner).

## Acceptance Criteria

1. A mocked `archcore --version` of v0.8.7 or v0.10.1 produces the reinstall notice with `install.sh` and `install.ps1`, and no `update --check` call.
2. A mocked v0.10.2 or newer CLI produces the existing advisory byte for byte.
3. The notice keeps the 24-hour stamp `last-update-advisory`, and Codex and Copilot still receive exactly one JSON document.
4. No skill or README line names `archcore update` without the installer.

## Dependencies

- `unified-release-from-the-monorepo.adr`: the installer is the accepted path for pre-move installs.
- @plugin/plugins/archcore/bin/cli-gte: the existing version gate.
- The plugin reaches users through the marketplace export of `main`, so the fix reaches them only after a release.

## Declared Delta

- amend: hooks-validation-system.spec #13 — the update advisory names the installer, not `archcore update`, for a CLI below v0.10.2.
- amend: hooks-validation-system.spec #F3 — the recovery channel for a CLI below v0.10.2 is the reinstall notice.
- none: unified-release-from-the-monorepo.adr — changes only if the owner approves the bridge release.
