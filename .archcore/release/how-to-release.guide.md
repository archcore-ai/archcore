---
title: "How to Create a New Release"
status: accepted
tags:
  - "component:cli"
  - "release"
---

## Purpose

Publish one release of the plugin and the CLI from one git tag on `archcore-ai/archcore`. The tag is the only version source: the release writes it into the four published plugin manifests and into the CLI binary.

The former `archcore-ai/cli` channel receives no regular releases (one bridge release, 2026-12-04), and this repository was renamed from `archcore-ai/plugin` on 2026-09-22; GitHub redirects the old address for git and web traffic. The workflows live in the root `.github/workflows/`.

## Prerequisites

- Push access to the `archcore-ai/archcore` repository.
- Every intended change merged to `dev`, with `Plugin Tests` and `CLI Tests` green on `dev`.
- Repository variables `POSTHOG_KEY` and `POSTHOG_HOST` present in `archcore-ai/archcore` (copied 2026-09-22). Without them the GoReleaser post-build hook @cli/scripts/assert-not-inert.sh fails the release.
- Repository secret `NPM_TOKEN`: an npm granular token with read-and-write (publish) permission on the `@archcore` scope and 2FA bypass. Without it `publish-opencode` fails.

## Procedure

Do not edit `version` in the four manifests under `plugin/plugins/archcore/`. They stay at `0.0.0` on `dev`, and @plugin/test/structure/manifest-version-parity.bats fails on any other value.

1. Check out `dev` and pull.

   ```bash
   git checkout dev
   git pull origin dev
   ```

2. Choose the next patch, minor, or major version after the latest `v*` tag.

   - `v1.0.0` — first stable release, or a breaking change
   - `v1.1.0` — new features, backwards compatible
   - `v1.1.1` — bug fixes only

3. Confirm that `Plugin Tests` and `CLI Tests` are green on the `dev` head.

4. Create and push the tag.

   ```bash
   git tag vX.Y.Z
   git push origin vX.Y.Z
   ```

5. Monitor the `Release` run at `https://github.com/archcore-ai/archcore/actions`.

   Expected result: `verify-version`, `test-plugin` and `test-cli`, `publish-plugin`, `publish-opencode`, and `publish-cli` complete in that order (@.github/workflows/release.yml). `publish-opencode` needs `publish-plugin`; `publish-cli` needs both. `publish-cli` uploads the assets to a draft release, attests them, and publishes the draft in its last step.

6. Verify the published release.

   ```bash
   gh release view vX.Y.Z
   git fetch origin main && git ls-tree --name-only origin/main
   git show origin/main:plugins/archcore/.claude-plugin/plugin.json | jq -r .version
   npm view @archcore/opencode-plugin@X.Y.Z version
   ARCHCORE_VERSION=vX.Y.Z bash cli/install.sh
   archcore --version
   ```

   Expected result: 9 assets on the release page (6 archives, `checksums.txt`, `install.sh`, `install.ps1`), the plugin layout on `main`, `X.Y.Z` from the published manifest, `X.Y.Z` from npm, and `vX.Y.Z` from `archcore --version`.

Run the installer from the checkout, not from `archcore.ai`. The checkout copy carries the `__POSTHOG_KEY__` placeholder, so a release check installs without reporting an install event. See install-script-usage.guide.md.

## One version for both components

The version arguments that the launchers and the files under `skills/` pass to `bin/cli-gte` name the minimum CLI a feature needs. WHEN a plugin change needs a new CLI capability, set that argument to the release version that ships the capability; both halves ship in the same tag, so the argument and the tag never diverge.

## Sequencing a release that adds a settings.json field

`Settings` parsing is forward-compatible: the tolerant parser captures an unknown config field in `Settings.Extra` with a soft warning instead of a hard error. Tolerance protects only binaries that already ship it. A CLI released before the tolerant parser hard-fails on any unknown field.

Requirement: a release that introduces a new `settings.json` field MUST ship no earlier than the release that carries the tolerant parser, which shipped with the globals rollout.

When planning such a release:

1. Confirm that the previous released version already tolerates unknown fields. Every release from the globals rollout onward does; keep this check for a long-lived maintenance branch.
2. Ship the parser and validation change in an earlier, separate release from the feature that writes the new field, so a user on the intermediate version upgrades smoothly in either order.
3. Do not backport a new config field to a branch whose parser is still strict.

## Publishing an installer change

The installers live at @cli/install.sh and @cli/install.ps1 on `dev`. They resolve the newest release from `https://github.com/archcore-ai/archcore/releases/latest`, so an installer change needs no release of its own.

1. Merge the change to `dev`. `CLI Install Smoke` (@.github/workflows/cli-install-smoke.yml) runs on the push and installs the latest release on Windows, Ubuntu, macOS, Alpine, and a dash-only Debian.
2. If the smoke run is red, fix it before publication.
3. Trigger the landing deploy by hand. This repository has no dispatcher for it yet (open task in `unified-release-cutover.plan`).
4. The landing deploy re-fetches both installers, substitutes the PostHog key, and republishes them.

## Republishing the bridge release in archcore-ai/cli

The bridge release `v0.15.11` in `archcore-ai/cli` moves CLI installs at or below v0.8.7 to this repository through `archcore update`. The installs the bridge does not reach are listed in the Amendment 2026-12-04 and the Costs and boundaries of `unified-release-from-the-monorepo.adr`.

WARNING: a new release in `archcore-ai/cli` needs the repository owner's approval.

Prerequisites: owner access to `archcore-ai/cli`, and an authenticated `gh`.

Input: `TAG`, the latest `archcore-ai/archcore` release. A tag at v0.10.1 points the updated binary at the wrong repository.

State after the 2026-12-04 publication: `main` of `archcore-ai/cli` holds only `README`, `LICENSE`, and `NOTICE`, so no `release.yml` runs on a new tag. The task coordinator reported that `release.yml` was disabled before the tag and that `main` was reduced after the release; GitHub showed no `release.yml` and a 404 for `.github/workflows` on 2026-12-04.

```sh
TAG=v0.15.11
D=$(mktemp -d)
gh release download "$TAG" -R archcore-ai/archcore -D "$D"
(cd "$D" && shasum -a 256 -c checksums.txt)

gh repo unarchive archcore-ai/cli --yes
gh release create "$TAG" -R archcore-ai/cli --target main \
  --title "$TAG (moved to archcore-ai/archcore)" \
  --notes "Archcore moved to https://github.com/archcore-ai/archcore. This release moves older installs there. Future updates come from the new repository." \
  "$D"/archcore_*.tar.gz "$D"/archcore_*.zip "$D"/checksums.txt "$D"/install.sh "$D"/install.ps1
gh release view "$TAG" -R archcore-ai/cli --json isLatest,assets -q '.isLatest, (.assets|length)'
gh repo archive archcore-ai/cli --yes
```

Expected result of `gh release view`: `true` and `9`.

The task coordinator reported on 2026-12-04 that a released v0.8.7 darwin_arm64 binary ran `archcore update` to v0.15.11, and that the updater code of v0.1.0, v0.3.0, v0.4.0, v0.6.0, v0.7.0, and v0.8.7 passed a local rehearsal.

## Verification

- The GitHub Release page shows 6 archives (4 `.tar.gz` for darwin and linux on amd64 and arm64, 2 `.zip` for windows on amd64 and arm64), `checksums.txt`, `install.sh`, and `install.ps1`.
- `archcore --version` on the installed binary prints the tag, for example `v0.10.2`.
- `gh attestation verify "$(command -v archcore)" -R archcore-ai/archcore` succeeds on the installed binary.
- `gh release verify vX.Y.Z -R archcore-ai/archcore` succeeds. The command fails for v0.18.1 and older releases, which are not immutable.
- `main` carries only the exported plugin layout, and its four manifests carry the tag's version.
- The install script succeeds on a clean macOS or Linux machine.
- `install.ps1` succeeds on a clean Windows machine.

The related reference document on release infrastructure carries the full build matrix, artifact naming, and update paths.

## Troubleshooting

- `verify-version` fails: the tag is not `vMAJOR.MINOR.PATCH`, or it skips, repeats, or goes back a version. The error names the three accepted versions. Delete the tag and push an accepted version.

  Warning: deleting a pushed tag rewrites published state. Do it only while no GitHub Release exists for the tag.

  The repository ruleset `Protect release tags` blocks the deletion of every `v*` tag. Disable the ruleset in the repository settings before the command, and enable it again after the command.

  ```bash
  git push origin :vX.Y.Z && git tag -d vX.Y.Z
  ```

- A test job fails: nothing was published. Fix on `dev`, delete the tag as above, and tag the fixed commit.
- `publish-opencode` fails: `main` already carries the new tree and `publish-cli` has not run. Fix the cause and re-run the tag's run. A version that npm already has is skipped, so the re-run does not fail on it.
- `publish-cli` fails after `publish-opencode`: `main` already carries the new tree, npm already has the package, and the GitHub Release is absent or a draft that users cannot see. If the cause is outside the tagged commit, re-run the failed job: GoReleaser deletes the draft and starts again (`release.replace_existing_draft` in @cli/.goreleaser.yaml). If the cause is in the tagged commit, fix it on `dev` and release the next version.
- A published release is wrong: release the next version. The assets and the tag of a published release cannot change. A re-run of `publish-cli` for that tag fails with `already exists and is immutable` and changes nothing. The title and the release notes stay editable.
- GoReleaser fails: check the syntax of @cli/.goreleaser.yaml, and run `goreleaser check` locally when the binary is available.
- `install.sh` or `install.ps1` cannot find the release: confirm that the tag follows the `v*` pattern, for example `v1.0.0` rather than `1.0.0`.
- The Windows zips are missing from the release: confirm that `format_overrides` in @cli/.goreleaser.yaml still maps `windows` to `zip`.
- archcore.ai still serves an old script: check the landing deploy's installer fetch path and its last run.