---
title: "Reach CLI Installs That Cannot Self-Update After the Repository Move"
status: draft
tags:
  - "component:plugin"
  - "hooks"
  - "update"
---

## Goal

A CLI at v0.8.7 or older asks `archcore-ai/cli` for its latest release. Before 2026-12-04 the archived repository made it report "Already up to date (v0.8.7)". A v0.10.1 CLI asks `archcore-ai/plugin`, gets a 301 without `/releases/tag/`, and fails with "unexpected redirect" (`curl -sI https://github.com/archcore-ai/plugin/releases/latest`, 2026-12-04). Before this plan nothing told these users to run the installer: the session-start advisory trusted `archcore update --check` (@plugin/plugins/archcore/bin/session-start), and the hint texts named `archcore update`.

After this plan, the plugin tells every CLI older than v0.10.2 to run `archcore update` and names the installer as the fallback, through the plugin's own update channel. One bridge release in `archcore-ai/cli` moves installs at or below v0.8.7 through `archcore update`; v0.10.1 still needs the installer.

## Tasks

### Phase 1: Plugin names the installer to pre-move CLIs

1. [x] T1 Replace the update advisory with a reinstall notice when `cli-gte 0.10.2` returns no

   - files: @plugin/plugins/archcore/bin/session-start @plugin/test/unit/session-start.bats @plugin/test/helpers/common.bash @plugin/test/unit/session-start-goldens.bats @plugin/test/unit/session-start-copilot-wiring.bats @plugin/test/unit/session-start-codex-stdout.bats @.archcore/plugin/hooks-validation-system.spec.md
   - covers: hooks-validation-system#13, hooks-validation-system#28, hooks-validation-system#F3
   - done when: `bats plugin/test/unit/session-start.bats -f "pre-move"` passes "pre-move CLI: names the installer, skips update --check"
   - proof: `make -C plugin test-unit` @ a72d2a95

2. [x] T2 Name the installer in the outside-project hint when the CLI predates v0.10.2

   - files: @plugin/plugins/archcore/bin/session-start @plugin/test/unit/session-start-outside-project.bats
   - covers: none
   - done when: `bats plugin/test/unit/session-start-outside-project.bats -f "pre-move"` passes
   - proof: `make -C plugin test-unit` @ a72d2a95

3. [x] T3 Name the installer beside every `archcore update` hint in skills and the plugin README

   - files: @plugin/plugins/archcore/skills/init/lib/host-wiring.md @plugin/plugins/archcore/skills/_shared/globals.md @plugin/plugins/archcore/skills/_shared/target-project.md @plugin/README.md @plugin/test/structure/update-hints.bats
   - covers: none
   - done when: `bats plugin/test/structure/update-hints.bats` passes "every archcore update hint names the installer"
   - proof: `make -C plugin test-structure` @ a72d2a95

4. [x] T4 Name the installer in the OpenCode warning for a CLI below the gate

   - files: @plugin/plugins/opencode/src/bridge.ts @plugin/plugins/opencode/src/bridge.test.ts
   - covers: none
   - done when: `cd plugin/plugins/opencode && bun test src/bridge.test.ts` passes "spawns no launcher when the CLI is older than 0.10.0"
   - proof: `make -C plugin test-opencode` @ a72d2a95

5. [x] T5 Run the plugin suites and a mutation probe on the version gate

   - files: none
   - covers: none
   - done when: `make -C plugin test-unit test-structure test-opencode` passes, and fails with the T1 gate removed
   - proof: `make -C plugin test-unit test-structure test-opencode` and a mutation probe of the `cli-gte 0.10.2` gates (`bats -f pre-move`: 6/6 pass, the mutated gates fail the tests) @ f47477e3

## Bridge release

The owner approved the bridge release on 2026-12-04, reversing declined alternative 4 of `unified-release-from-the-monorepo.adr`. The release is published.

State read from GitHub on 2026-12-04:

- `https://github.com/archcore-ai/cli/releases/latest` redirects to the `v0.15.11` tag page.
- Release `v0.15.11` in `archcore-ai/cli` holds 9 assets, published 2026-12-04T08:58:05Z.
- `archcore-ai/cli` is archived.

Verification reported by the task coordinator on 2026-12-04:

- A released v0.8.7 darwin_arm64 binary ran `archcore update` to v0.15.11 and then reported up to date.
- The updater code of v0.1.0, v0.3.0, v0.4.0, v0.6.0, v0.7.0, and v0.8.7 passed a local rehearsal.

### Publication procedure

This procedure records a completed publication. Publishing to `archcore-ai/cli` again needs the repository owner's approval.

Prerequisites: owner access to `archcore-ai/cli`, and an authenticated `gh`.

The tag is the latest `archcore-ai/archcore` release at publication time. A tag at v0.10.1 points the updated binary at the wrong repository.

The task coordinator reported these steps of the 2026-12-04 publication:

1. The `release.yml` workflow in `archcore-ai/cli` was disabled before the tag was created, because a `v*` tag would run GoReleaser on the old code.
2. After the release was published, `main` of `archcore-ai/cli` was reduced to `README`, `LICENSE`, and `NOTICE`. This removed `release.yml` with the rest of the tree.
3. The repository was archived again.

On 2026-12-04, `gh workflow list -R archcore-ai/cli --all` showed only Dependency Graph and CodeQL, and `.github/workflows` returned 404. Step 1 was not verified from GitHub after the fact.

WARNING: `main` holds no `release.yml` now. IF the procedure runs again, THEN skip the `gh workflow disable` line, because the command fails on a missing workflow. The listing below is the 2026-12-04 procedure without step 2.

```sh
TAG=v0.15.11
D=$(mktemp -d)
gh release download "$TAG" -R archcore-ai/archcore -D "$D"
(cd "$D" && shasum -a 256 -c checksums.txt)

gh repo unarchive archcore-ai/cli --yes
gh workflow disable release.yml -R archcore-ai/cli
gh release create "$TAG" -R archcore-ai/cli --target main \
  --title "$TAG (moved to archcore-ai/archcore)" \
  --notes "Archcore moved to https://github.com/archcore-ai/archcore. This release moves older installs there. Future updates come from the new repository." \
  "$D"/archcore_*.tar.gz "$D"/archcore_*.zip "$D"/checksums.txt "$D"/install.sh "$D"/install.ps1
gh release view "$TAG" -R archcore-ai/cli --json isLatest,assets -q '.isLatest, (.assets|length)'
gh repo archive archcore-ai/cli --yes
```

Expected result of `gh release view`: `true` and `9`.

### Limits

- A v0.10.1 binary asks `archcore-ai/plugin`, so the bridge does not reach it.
- The oldest Windows builds fail on the bridge; the limit is recorded in the Costs and boundaries of `unified-release-from-the-monorepo.adr`.

## Waiting on

- Acceptance of the `hooks-validation-system.spec` amendment and of this plan's status (owner: repository owner).

## Acceptance Criteria

1. A mocked `archcore --version` of v0.8.7 or v0.10.1 produces the reinstall notice with `install.sh` and `install.ps1`, and no `update --check` call.
2. A mocked v0.10.2 or newer CLI produces the existing advisory byte for byte.
3. The notice keeps the 24-hour stamp `last-update-advisory`, and Codex and Copilot still receive exactly one JSON document.
4. No skill or plugin README line names `archcore update` without the installer.

## Dependencies

- `unified-release-from-the-monorepo.adr`: Amendment 2026-12-04 records the bridge release; the installer stays the path for v0.10.1.
- @plugin/plugins/archcore/bin/cli-gte: the existing version gate.
- The plugin reaches users through the marketplace export of `main`, so the notice reaches them only after a release.

## Declared Delta

- amend: hooks-validation-system.spec #13 — the `update --check` advisory applies to a CLI at v0.10.2 or newer.
- add: hooks-validation-system.spec #28 — a CLI below v0.10.2 gets `archcore update` with the installer as the fallback.
- amend: hooks-validation-system.spec #F3 — the recovery channel for a CLI below v0.7.0 is the update notice.
- amend: unified-release-from-the-monorepo.adr — Amendment 2026-12-04 reverses declined alternative 4.