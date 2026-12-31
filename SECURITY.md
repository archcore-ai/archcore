# Security

This file tells you how to report a vulnerability, how to verify the `archcore` binary, and what the binary does on your machine.

## Report a vulnerability

Do not open a public issue for a vulnerability.

- If the repository's [Security tab](https://github.com/archcore-ai/archcore/security) shows **Report a vulnerability**, use that button.
- Otherwise, send an email to `archcore-ai@proton.me`.

Include the output of `archcore --version`, the operating system, and the steps that reproduce the problem.

Fixes ship in the next release. Older releases receive no fixes.

## Source code

The CLI is open source under Apache 2.0. Its source is in [`cli/` on the `dev` branch](https://github.com/archcore-ai/archcore/tree/dev/cli). The `main` branch is generated for each release and carries only the plugin.

[The Release workflow](https://github.com/archcore-ai/archcore/blob/dev/.github/workflows/release.yml) builds every published binary on GitHub Actions from a tagged commit on `dev`.

## Verify a binary

Every release after v0.18.0 carries a signed [build attestation](https://docs.github.com/en/actions/concepts/security/artifact-attestations). The attestation states which commit and which workflow produced the file.

Prerequisite: the [GitHub CLI](https://cli.github.com), authenticated.

To verify the installed binary on macOS, Linux, or WSL:

```bash
gh attestation verify "$(command -v archcore)" -R archcore-ai/archcore
```

To verify the installed binary on Windows (PowerShell):

```powershell
gh attestation verify (Get-Command archcore).Source -R archcore-ai/archcore
```

The same command accepts an archive from the [Releases page](https://github.com/archcore-ai/archcore/releases).

Expected result: `Verification succeeded!`. If the verification of a release after v0.18.0 fails, do not run the file, and report it.

Releases after v0.18.1 are [immutable](https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases): after publication, nobody can replace their files or move their tag. To check a release, run `gh release verify vX.Y.Z -R archcore-ai/archcore`.

## What the binary does

**Network.** The binary connects to these hosts:

| Host | When | Turn it off |
| --- | --- | --- |
| `github.com`, and the GitHub download hosts it redirects to | It looks for a release and downloads it: on `archcore update`, and at most once per 24 hours while `archcore mcp` runs | `ARCHCORE_NO_AUTO_UPDATE=1` stops the background check |
| `raw.githubusercontent.com` | It moves a plugin installed from a former repository name to the current one | |
| `edge.archcore.ai` | It sends one event per update attempt | `DO_NOT_TRACK=1` or `ARCHCORE_TELEMETRY_OPTOUT=1` |
| The sync server in `.archcore/settings.json` | `archcore doctor` checks that it answers | Off by default: `sync` is `none` |

The plugin commands also start the host's own command, for example `claude` or `codex`, which makes its own connections.

**Data.** An update event carries versions, the operating system, the CPU architecture, whether the run looked like CI, what started the update, the update result, and a random install identifier. It carries no document content, file path, or repository name. The [privacy policy](https://archcore.ai/privacy) lists every field, and also covers the install event that the install scripts send.

**Self-update.** `archcore mcp` can replace the binary with a newer release in the background. Set `ARCHCORE_NO_AUTO_UPDATE=1` in the environment of `archcore mcp` to stop it.

## Known limits

- The binaries have no Apple or Microsoft code signature. macOS or Windows can warn about a file that you download with a browser.
- The installers and the self-update check the SHA-256 checksum of an archive. They do not check the attestation. The checksum file comes from the same release as the archive, so it detects a damaged download, not a replaced release.
