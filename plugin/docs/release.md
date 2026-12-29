# Release process

## Branch and version model

The `dev` branch owns the monorepo source: `cli/`, `plugin/`, the shared root
`.archcore/`, and CI. The `main` branch is the generated plugin distribution.

One `vX.Y.Z` tag releases both components at the same version. The tag is the
only version source. GoReleaser injects it into the CLI binary as `main.version`,
and `scripts/export-plugin.sh` writes it into the four published plugin manifests.
On `dev`, the four manifests under `plugin/plugins/archcore/` carry the
placeholder `0.0.0`; `plugin/test/structure/manifest-version-parity.bats` fails
on any other value. `archcore-ai/cli` receives no further releases; its history
lives under `cli/`.

## What one tag does

`.github/workflows/release.yml` runs on every `v*` tag, in this order:

1. `verify-version` runs `scripts/check-release-tag.sh`. It fails unless the tag
   is `vMAJOR.MINOR.PATCH` and the next patch, minor, or major version after
   the highest other release tag.
2. `test-plugin` runs `.github/workflows/test.yml`: the plugin checks and the
   MCP integration suite against the pinned CLI and the CLI built from the
   tagged commit.
3. `test-cli` runs `.github/workflows/cli-test.yml`: gofmt, vet, golangci-lint,
   `go test ./...`, the inertness self-test, and the examples fixture check.
4. `publish-plugin` exports the public tree with `scripts/export-plugin.sh`,
   writes the tag's version into the four manifests, commits the tree as an
   orphan, and force-pushes `main`. It then tags that exported commit
   `plugin-vX.Y.Z`. The `vX.Y.Z` tag stays on the `dev` source, whose manifests
   carry `0.0.0`; awesome-copilot pins a ref and checks the manifest version at
   it, so it uses `plugin-vX.Y.Z`. The name does not match the `v*` trigger, so
   it starts no release.
5. `publish-opencode` runs after `publish-plugin`, so the lineage check gates
   the npm package too. It writes the tag's version into
   `plugin/plugins/opencode/package.json` and runs `npm publish` with the
   `NPM_TOKEN` secret. If npm already has that version, the job skips the
   publish, so a re-run of the tag's run succeeds. The package's `prepack`
   script runs `plugins/opencode/scripts/pack.sh`, which copies `bin/`,
   `skills/`, and `agents/*.md` from `plugins/archcore/` at the tag and bundles
   `dist/` with Bun.
6. `publish-cli` runs after `publish-plugin` and `publish-opencode`, so a CLI
   release never installs an npm package that npm does not have. It runs
   GoReleaser from `cli/`: six archives, `checksums.txt`, and a draft GitHub
   Release for the tag with those assets plus `install.sh` and `install.ps1`. It
   then attests the archives and the bare binaries with `actions/attest`. The
   last step publishes the draft. The repository setting for immutable releases
   then locks the assets and the tag.

Every GitHub Release therefore carries the CLI assets, and
`https://github.com/archcore-ai/archcore/releases/latest` resolves to a release
that `archcore update` and both installers consume.

## Published files (plugin tree on main)

| Source on dev | Path on main |
| --- | --- |
| `plugin/plugins/archcore/` | `plugins/archcore/` |
| built from `plugins/archcore/` by the exporter | `plugins/archcore-copilot/` |
| `plugin/.agents/plugins/marketplace.json` | `.agents/plugins/marketplace.json` |
| `plugin/.claude-plugin/marketplace.json` | `.claude-plugin/marketplace.json` |
| `plugin/.cursor-plugin/marketplace.json` | `.cursor-plugin/marketplace.json` |
| `plugin/docs/TERMS.md` | `docs/TERMS.md` |
| `plugin/docs/cursor.mcp.example.json` | `docs/cursor.mcp.example.json` |
| `README.md` (repository root) | `README.md` |
| `LICENSE`, `NOTICE`, `SECURITY.md` | Their root filenames |

All three catalogs continue to resolve `./plugins/archcore`. The runtime includes
its four host manifests, MCP configs, skills, agents, copilot-agents, commands,
rules, hooks, bin scripts, and assets/. Codex composerIcon and logo paths still
resolve from the plugin root. Copilot still installs the published
`archcore-ai/archcore:plugins/archcore` subdirectory.

`plugins/archcore-copilot/` is the Agent Plugins v1.0.0 package for the GitHub
Copilot marketplace (github/awesome-copilot). Under a root `plugin.json`,
Copilot CLI ignores `.plugin/plugin.json` and reads hooks, agents and commands
only from `com.github.copilot/`. The exporter therefore copies `skills/` and
`bin/` to the package root, `copilot-agents/` to `com.github.copilot/agents/`,
`commands/` to `com.github.copilot/commands/`, and `hooks/copilot.hooks.json` to
`com.github.copilot/hooks/hooks.json`. It writes a root `plugin.json` with only
the v1.0.0 fields and the stamped version, and no MCP config.

## Excluded files

The exporter starts with an empty destination. Files outside the published list
never enter it, including `cli/`, the shared `.archcore/`, `test/`,
`reference-materials/`, `.github/`, `.claude/`, `.codex/`, `.gitmodules`,
`Makefile`, `docs/release.md`, `AGENTS.md`, `CLAUDE.md`, and the dev-only `.mcp.json`.
The exporter also removes `plugins/archcore/.claude-plugin/types/` and
`plugins/archcore/tsconfig.json`, which Claude Code writes when it loads the
plugin from a development checkout with `--plugin-dir`.
The exporter removes `plugins/opencode/` as well: `@archcore/opencode-plugin`
ships through npm, not through the tree on `main`.

A recursive check rejects nested development directories, development instruction
files, dev MCP config, and symlinks inside the exported runtime. The existing check
for literal references to bundled internal Archcore documents also runs on the
actual output. Plugin cache guards in the CLI and runtime remain additional defenses.

The shared `.archcore/` contains the team's development context. Publishing it
could make a host that starts MCP in the plugin cache serve that context as the
user's project. CLI examples contain fixture `.archcore/` directories, so removing
only a root `.archcore/` from a whole monorepo checkout would be insufficient.

## Cutting a release

Run Git commands from the repository root.

1. Push every intended change to `dev`. Wait for `Plugin Tests` and `CLI Tests`.
2. Choose the next patch, minor, or major version after the latest `v*` tag.
3. Push the tag: `git tag vX.Y.Z && git push origin vX.Y.Z`.
4. Watch the Release run. Expected order: `verify-version`, the two test jobs,
   `publish-plugin`, `publish-cli`.
5. Verify the outputs with the next section.

Do not edit `version` in the manifests. The release writes it from the tag.

When a release retires a command form, list each retired form and its
plain-language replacement in the GitHub release notes. The forms retired on
2026-10-16 are in the Commands section of `plugin/README.md`.

When a hook changes its response, name the host and the full command in the
release notes. Include this note in the release that adds Cursor project validation.

> Cursor — `archcore hooks cursor post-tool-use` now checks bare Archcore
> mutations from `afterMCPExecution` when the project registers this command.
> The plugin still qualifies tool names for older CLIs. Both registrations
> share a deduplication stamp when Cursor supplies a call ID or an identifiable
> generation and payload.

## Verification

- `gh release view vX.Y.Z` lists 9 assets: 6 archives, `checksums.txt`,
  `install.sh`, and `install.ps1`.
- `curl -sI https://github.com/archcore-ai/archcore/releases/latest` returns a
  `location:` header ending in `/releases/tag/vX.Y.Z`.
- `git fetch origin main && git ls-tree --name-only origin/main` shows the plugin
  layout only.
- `git show origin/main:plugins/archcore/.claude-plugin/plugin.json | jq -r .version`
  prints `X.Y.Z`.
- `ARCHCORE_VERSION=vX.Y.Z bash cli/install.sh` from the checkout installs the
  tag, and `archcore --version` prints `vX.Y.Z`.
- `go version -m "$(command -v archcore)"` shows `main.version=X.Y.Z` in the
  `-ldflags` line and the release commit in the `vcs.revision` line.
- `gh attestation verify "$(command -v archcore)" -R archcore-ai/archcore`
  succeeds for the installed tag.
- `gh release verify vX.Y.Z -R archcore-ai/archcore` succeeds. The command fails
  for v0.18.1 and older releases, which are not immutable.

## Local verification

To check upgrades and rollbacks, run
`./scripts/host-config-compatibility.sh /path/to/old/archcore /path/to/new/archcore`.
The script compares file hashes on all eight hosts using temporary projects
and configuration formats that both CLIs support.

Run these commands from the repository root:

```sh
make -C plugin all
./scripts/export-plugin.sh /tmp/archcore-plugin-release-check 1.2.3
./scripts/check-release-tag.sh vX.Y.Z
```

The export destination must be empty and must not be a symlink. The version
argument is `MAJOR.MINOR.PATCH` without the `v`. Inspect the resulting catalogs
and `plugins/archcore/`. `plugin/test/structure/release-blocklist.bats` checks
the actual export, including the written version and rejection of nested
development context. `plugin/test/structure/release-tag.bats` checks the tag
rules.

## Recovery

The repository ruleset `Protect release tags` blocks the deletion and the move of
every `v*` tag. To delete a tag, disable the ruleset in the repository settings,
delete the tag, and enable the ruleset again.

The workflow has no manual dispatch: the generated default branch carries no
workflow files, so GitHub cannot offer one.

- IF `verify-version` fails, THEN the tag skips, repeats, or goes back a
  version. Delete the tag locally and remotely, and push the version the error
  names. Deleting a pushed tag rewrites published state; do it only while no
  GitHub Release exists for it.
- IF a test job fails, THEN nothing was published. Fix on `dev`, delete the tag
  the same way, and tag the fixed commit.
- IF `publish-cli` fails after `publish-plugin`, THEN `main` already carries the
  new tree, and the GitHub Release is absent or a draft that users cannot see.
  If the cause is outside the tagged commit, re-run the failed job from the
  Actions page: it deletes the draft and starts again. If the cause is in the
  tagged commit, fix it on `dev` and release the next version.
- IF a published release is wrong, THEN release the next version. The assets and
  the tag of a published release cannot change. A re-run of `publish-cli` for
  that tag fails with `already exists and is immutable` and changes nothing. The
  title and the release notes stay editable.
