# Archcore Plugin

The agent half of [Archcore](../README.md): one plugin tree that Claude Code, Cursor, Codex CLI, and GitHub Copilot CLI load, with three commands, the skills behind them, and the hook launchers that hand events to the CLI. OpenCode loads the same skills and launchers through the npm package `@archcore/opencode-plugin`, built from `plugins/opencode/`. Product overview and installation: the [repository README](../README.md). This file is for people and agents who change the plugin.

The plugin needs the Archcore CLI on `PATH` (`archcore --version`). The hook launchers require CLI v0.7.0 or later and fail open on anything older; `make verify` requires v0.8.3 or later.

## Layout

| Path | Content |
| --- | --- |
| `.agents/plugins/marketplace.json`, `.claude-plugin/marketplace.json`, `.cursor-plugin/marketplace.json` | The three marketplace catalogs; each resolves `./plugins/archcore` |
| `plugins/archcore/.claude-plugin/`, `.cursor-plugin/`, `.codex-plugin/`, `.plugin/` | One manifest per host; `version` is equal in all four and equals the release tag |
| `plugins/archcore/skills/` | `init`, `plan`, `review`, and `_shared/`: content contracts, precision rules, tracks, grounding |
| `plugins/archcore/commands/` | Slash-command wrappers for Codex CLI and Copilot; each points at its skill |
| `plugins/archcore/hooks/` | `hooks.json` for Claude Code, `cursor.hooks.json`, `codex.hooks.json`, `copilot.hooks.json` |
| `plugins/archcore/bin/` | POSIX sh launchers `session-start`, `pre-tool-use`, `post-tool-use`, plus `detect-host`, `cli-gte`, and `lib/` |
| `plugins/archcore/rules/`, `plugins/archcore/assets/` | Cursor rules; the icon and logo |
| `plugins/archcore/.claude.mcp.json`, `plugins/archcore/.codex.mcp.json` | MCP registration for Claude Code and Codex CLI |
| `plugins/opencode/` | `@archcore/opencode-plugin`: the TypeScript bridge in `src/` (`bridge.ts` for OpenCode 1.x, `v2.ts` for 2.x) and `scripts/pack.sh`, which copies `bin/` and `skills/` from `plugins/archcore/` and builds `dist/index.js` |
| `docs/` | `cursor.mcp.example.json`, the user-level MCP template for Cursor; `TERMS.md`; `release.md` |
| `test/` | bats suites under `structure/`, `unit/`, `integration/`, and the on-demand `behavioral/` benches |

## Commands

| Command | Arguments | Instrument |
| --- | --- | --- |
| `/archcore:init` | `[import\|refresh] [path or domain]` | First-day seed, host wiring, conversion of instruction files and ADR folders |
| `/archcore:plan` | `[topic]` | The documents a later reader needs: none for a small fix, a plan, specs with a `scenario` for user-facing behavior, a PRD, research, or requirement levels an obligation names. Also a present fact given to the command: a rule, ADR, or RFC, a description of code, a procedure, a report, or one external material as evidence |
| `/archcore:review` | `[free text: a path, a topic, 'close out the feature', 'are docs stale', 'audit the docs']` | Branch review, staleness, full audit, feature closeout, durable-context capture, the verdict on each open choice, the `scenario` of user-facing behavior that runs and has no `scenario` yet |

`plan` and `review` take free text; no first word is a mode. `plan` opens a document and `review` closes what is open; between the two, the agent writes a document with `create_document`, and the situation selects its type. Each command reads the request, open drafts, accepted documents, the branch, and the code before it selects a track. A gate picks the document type unless the request names a type: a leading type slug, or a slug in backticks (for `plan`, only `plan:` or `plan` in backticks). Every gate skips itself when an existing document covers it, except for a type the subject names; an invocation asks at most five questions; a draft document carries the track state, so an interrupted flow resumes later.

The mode words were retired on 2026-10-16 (`context-driven-routing-beneath-command-grammar.adr`). Write the plain-language form instead:

| Retired form | Plain-language form |
| --- | --- |
| `/archcore:plan sdd <topic>` | `/archcore:plan <topic>` |
| `/archcore:plan sources <topic>` | `/archcore:plan the product requirements of <topic>` — a `prd` with Stakeholders and Operational Concept; write "market research for <topic>" for a `research` |
| `/archcore:plan iso <topic>` | `/archcore:plan trace the requirements of <topic> for <obligation>` |
| `/archcore:plan research <topic>` | unchanged: a leading `research` asks for the type `research`; write "compare the alternatives for <topic>" for an `rnd` |
| `/archcore:document <subject>` | `/archcore:plan <subject>`, or the same sentence with no command; the `document` command was removed after v0.19.2 (`plan-opens-review-closes.adr`) |
| `/archcore:document decision <subject>` | `/archcore:plan we decided <subject>` |
| `/archcore:document code <subject>` | `/archcore:plan how <subject> works` |
| `/archcore:document research <one external material>` | `/archcore:plan file <material> as evidence`; a leading `research` produces `research`, not `evidence` |
| `/archcore:review drift` | `/archcore:review are docs out of date` |
| `/archcore:review deep` | `/archcore:review audit the knowledge base` |
| `/archcore:review closeout` | `/archcore:review close out <feature>` |
| `/archcore:review experience` | `/archcore:review capture this pattern` |

Market research produces a `research` document. Traced requirements go into the `prd` Constraints and Compliance section and a `spec` per capability. The seven ISO and acquisition types (`mrd`, `brd`, `urd`, `brs`, `strs`, `syrs`, `srs`) are legacy: existing documents stay readable, and a request that names one still creates it.

A retired word at the head of a request is plain topic text: the command reads it as wording and prints no notice. The removed `document` command no longer runs; type the form in the right column. The `research` and `evidence` types need CLI v0.8.3 or later; an older CLI falls back to `rnd` and reports the version.

### Another project

A path in the request selects its own project: the nearest directory above the path that holds `.archcore/`. The commands pass that root as the `project` argument of the Archcore tools; the contract is `skills/_shared/target-project.md`. A command never creates `.archcore/` before the user answers which project to use. The `project` argument needs archcore CLI 0.15.0 or later; with an older CLI a command stops before it writes and names `archcore update`; if the version does not change after `archcore update`, reinstall: `curl -fsSL https://archcore.ai/install.sh | bash` (Windows: `irm https://archcore.ai/install.ps1 | iex`).

## Hosts

| Host | MCP | Hooks | Install |
| --- | --- | --- | --- |
| Claude Code | `.claude.mcp.json` through the manifest | `hooks/hooks.json`, `${CLAUDE_PLUGIN_ROOT}` | Platform installer; retry: `archcore plugin install --agent claude-code` |
| Cursor 2.5+ | None shipped: Cursor spawns a plugin MCP from the install directory. The user copies `docs/cursor.mcp.example.json` into `~/.cursor/mcp.json` | `hooks/cursor.hooks.json`, `${CURSOR_PLUGIN_ROOT}` | Plugins → paste the repository URL |
| Codex CLI 0.117+ | `.codex.mcp.json` through the manifest | `hooks/codex.hooks.json`, `${PLUGIN_ROOT}` | Platform installer; retry: `archcore plugin install --agent codex-cli` |
| GitHub Copilot CLI | None shipped: Copilot launches a plugin MCP without a project path. `archcore init --agent copilot --project "$PWD"` wires the project | `hooks/copilot.hooks.json`; the command probes three root variables | Platform installer; retry: `archcore plugin install --agent copilot` |
| OpenCode 1.18.34+ (1.x, 2.x) | The bridge adds `archcore mcp` as `mcp.archcore` when the config has none; an existing entry wins | The bridge spawns the `bin/` launchers from OpenCode plugin events | Platform installer, into the global OpenCode config; retry: `archcore plugin install --agent opencode`. By hand: `opencode plugin add @archcore/opencode-plugin` (2.x) or `opencode plugin -g @archcore/opencode-plugin` (1.x) |

The platform installer (`curl -fsSL https://archcore.ai/install.sh | bash`, or `irm https://archcore.ai/install.ps1 | iex` on Windows) installs the CLI and the plugin for each Claude Code, Codex CLI, GitHub Copilot CLI, and OpenCode command on `PATH`. Use the retry command when a host was installed later or its plugin setup failed.

Every launcher sources `bin/lib/plugin-cache-guard.sh` and refuses to serve from a plugin cache. Identifiers frozen across hosts: marketplace `archcore-plugins`, plugin `archcore`, id `archcore@archcore-plugins`, path `plugins/archcore`.

## Develop

```bash
claude  --plugin-dir plugins/archcore    # Claude Code
cursor  --plugin-dir plugins/archcore    # Cursor
copilot --plugin-dir plugins/archcore    # GitHub Copilot CLI
codex plugin marketplace add "$PWD"      # Codex CLI: a local marketplace, then codex plugin add archcore@archcore-plugins
```

`/reload-plugins` inside a session picks up file changes. Copilot under `--plugin-dir` may inject no plugin-root variable; when session start prints `plugin root unresolved`, use `make test-copilot-smoke` or a real install.

```bash
make verify              # JSON, permissions, ShellCheck, unit and structure tests, real MCP tests
make test                # unit and structure tests only
make test-integration    # real MCP tests; needs the CLI on PATH or ARCHCORE_BIN
make test-codex-smoke    # skips without the codex CLI
make test-copilot-smoke  # skips without the copilot CLI
```

Rules of the tree:

- Executable code under `bin/` is POSIX sh and passes ShellCheck. No Go, no bundled CLI, no download-on-first-use.
- A fourth top-level command needs an ADR; flow logic goes into the gated track layer under `skills/_shared/tracks/`.
- Every hooks config is enrolled in `test/structure/host-coverage-matrix.bats`.
- Skills perform every `.archcore/` write through an MCP tool.

## Release

`main` is generated from a tag by the root Release workflow: `scripts/export-plugin.sh` copies this tree, the repository README, `LICENSE`, and `NOTICE` into the public layout, writes the tag's version into the four manifests, and force-pushes it. The manifests stay at `0.0.0` on `dev`. Procedure, published files, and recovery: [`docs/release.md`](docs/release.md).

## Where the design lives

Under the repository's `.archcore/plugin/`, by name: `plugin-development.guide`, `plugin-testing.guide`, `component-registry.doc`, `plugin-architecture.spec`, `hooks-validation-system.spec`, `multi-host-plugin-architecture.adr`, `cursor-mcp-architecture.adr`, `copilot-mcp-architecture.adr`, `opencode-adapter.spec`, `opencode-plugin-install.guide`, and `stack-and-tooling.rule`. Read them through the MCP tools from the repository root.
