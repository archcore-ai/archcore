<div align="center">

# Archcore

**Git-native project context for AI coding agents.<br>The agent stops guessing and starts following the system.**

[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE) [![Release](https://img.shields.io/github/v/release/archcore-ai/archcore)](https://github.com/archcore-ai/archcore/releases) [![Platform](https://img.shields.io/badge/platform-macOS%20%7C%20Linux%20%7C%20Windows-lightgrey)](https://github.com/archcore-ai/archcore/releases) [![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white)](https://go.dev) [![Docs](https://img.shields.io/badge/docs-docs.archcore.ai-2563EB)](https://docs.archcore.ai)

**[Website](https://archcore.ai) · [Docs](https://docs.archcore.ai) · [Quick start](https://docs.archcore.ai/start/quick-start/)**

[Install](#install) · [Two commands](#two-commands) · [What you get](#what-you-get) · [How it compares](#how-it-compares) · [Go deeper](#go-deeper)

<code>curl -fsSL https://archcore.ai/install.sh | bash</code>

<br><br>

<img src="https://raw.githubusercontent.com/archcore-ai/archcore/dev/docs/promo.gif" alt="Archcore: from idea to reviewed code" width="900">

</div>

<br>

A coding agent can write the code. It does not know your project: what the feature must do, where the code belongs, and which decisions and rules already apply. So it guesses, and you explain the same things again in the next session.

Archcore keeps specs, decisions, rules, and plans in Git, next to the code. Your agent reads them before it changes the code, so the change fits your architecture and past decisions.

Ask your agent in plain words:

- *"Plan rate limiting for the public API."*
- *"Record why we chose Redis for the token bucket."*
- *"Document how the billing module works."*
- *"Review my branch before merge."*

The agent picks the document type, asks only what it cannot find in the repo, and writes plain Markdown into `.archcore/`.

---

## Install

**1. Install the CLI and the agent plugins.**

On macOS, Linux, or WSL:

```bash
curl -fsSL https://archcore.ai/install.sh | bash
```

On Windows (PowerShell 5.1+):

```powershell
irm https://archcore.ai/install.ps1 | iex
```

The installer adds the CLI. It also adds the plugins for Claude Code, Codex CLI, GitHub Copilot CLI, and OpenCode when it finds them.

The CLI is open source: [`cli/` on the `dev` branch](https://github.com/archcore-ai/archcore/tree/dev/cli). [SECURITY.md](SECURITY.md) shows how to verify the binary, what it sends, and how to turn off self-update.

On Codex CLI, open `/hooks` once after the install and approve the Archcore hooks. The approval stays valid after plugin updates. After an update, Codex can ask about the plugin's own copies of these hooks. You can skip that question.

**2. Connect your project.**

```bash
archcore init
```

`archcore init` connects the agents you choose to this project.

**3. Start in your agent.**

```text
/archcore:init
```

`/archcore:init` reads the repo and proposes a first set of documents: the stack, how to run the project, and an architecture overview. You confirm once.

<details>
<summary><b>Already have</b> <code>CLAUDE.md</code>, <code>AGENTS.md</code>, or rule files?</summary>

Say `/archcore:init import` in your agent. Archcore turns those files into typed project documents.

</details>

<details>
<summary><b>Supported agents</b></summary>

| Agent | Setup |
| --- | --- |
| Claude Code, Codex CLI, GitHub Copilot CLI | The installer adds the plugin |
| OpenCode | `archcore init` adds the plugin to the global OpenCode config, or run `opencode plugin add @archcore/opencode-plugin`. [Details](https://docs.archcore.ai/guides/connect-your-agent/#opencode) |
| Gemini CLI, Roo Code | `archcore init` connects them |
| Cline | Run `archcore init` for project instructions. Add `archcore mcp` manually in Cline’s MCP settings. |
| Cursor | [One extra setup step](https://docs.archcore.ai/guides/connect-your-agent/) |

</details>

<details>
<summary><b>Updating or rolling back an existing installation</b></summary>

Restart the agent after changing the CLI. An open session can keep the previous MCP server running.

- For projects that still declare `.archcore/global/<id>`, follow the [global source migration guide](.archcore/globals/vendoring-a-global.guide.md) before upgrading. Since v0.15.0, each source must sit outside the project's own `.archcore/`. Check that `list_documents` returns the original `source_id`.
- Cursor projects that already register `archcore hooks cursor post-tool-use` can receive validation for bare Archcore tool names. The plugin still qualifies those names for older CLIs.
- To add `replace` to an existing Gemini CLI hook, run `archcore hooks install --agent gemini-cli` in the project root.
- To keep the Codex CLI hook approval across plugin updates on an existing installation, run `archcore plugin install --agent codex-cli`, then approve the hooks once in `/hooks`.
- To name the documents for files a shell command changes in a Claude Code project wired without the plugin, run `archcore hooks install --agent claude-code` in the project root.
- Before changing a symlinked host config, check the target. Other projects can share the same file. If a linked JSON or JSONC file is malformed, Archcore skips that file without creating a backup or resetting the target. Repair the target before retrying the installation.

**Before a rollback**, save a private copy of your host configs and custom Claude rules. Keep the existing wiring when you switch binaries. Use `archcore status` to check the project. Avoid running an older installer on OpenCode JSONC, quoted or inline Codex server definitions, or customized legacy Claude rules. CLI v0.16.2 can reset the JSONC file, duplicate the Codex server or delete the legacy rule. Older backups can retain broader permissions.

</details>

<details>
<summary><b>Privacy</b></summary>

The documents stay in your repo, in `.archcore/`. Details: [privacy](https://archcore.ai/privacy).

</details>

---

## Two commands

| When | Command | What you get |
| --- | --- | --- |
| Before you build | `/archcore:plan [your feature]` | A spec, examples, and tasks, sized to the change |
| As you go | a plain sentence, no command | The agent records the decision, the open choice, or the outside source a claim rests on |
| Before merge | `/archcore:review` | The branch checked against the documents, with the side that is wrong |

Use the two commands together on one change, or use one alone. The slash commands run in Claude Code, Cursor, Codex CLI, and GitHub Copilot. In OpenCode the names use a hyphen: `/archcore-init`, `/archcore-plan`, `/archcore-review`. In every connected agent, a plain sentence works too.

### Plan: the agent builds from documents, not from a chat message

```text
/archcore:plan [your feature]
```

`/archcore:plan` reads the repo and the existing documents first. Then it asks you only what it cannot find there. You never choose a template or a mode: plan creates only the documents that the change needs. If you name a document type in the request, plan writes exactly that type.

| The change | What plan prepares |
| --- | --- |
| A small fix | No documents |
| A settled choice | A rule, or a decision record when you rejected an alternative |
| A change to existing behavior | A check of the covering spec: update the spec, or fix the code |
| A sequenced migration | A plan |
| One new capability | A spec and a plan |
| Several capabilities | A PRD, one spec per capability, and a plan |
| An investigation before the work | A research document |
| A comparison of alternatives | A short investigation that ends in a recommendation |

<details>
<summary>Risks, examples, and larger work</summary>

A user-facing change also gets examples in Given/When/Then form. A risk adds the check it needs: a security fix gets a security check. A formal requirements chain starts only when an obligation asks for traceability. A data migration that people run by hand adds a migration runbook. Larger work can add a PRD or research.

The agent then implements from the spec, the examples, and the tasks. The open questions are settled before the code, not after it.

</details>

### As you go: you say it once, the agent writes the document

```text
We chose [X] over [Y] because [reason].
We have not chosen between [A] and [B] yet.
This limit comes from [vendor page].
```

Between plan and review you need no command. When you settle a choice, the agent records the decision. When a choice is still open, the agent records a proposal with the options. When a choice waits for a fact nobody has yet, the agent records a short investigation that ends in a recommendation. When a claim rests on one outside source, the agent records that source. The situation selects the document type, not you.

```text
/archcore:plan how [module] works
```

`/archcore:plan` also takes a present fact: a decision, a team standard, how a module works, a how-to, or a finished report. It reads the code, checks that the document does not exist yet, and links the new document to the related ones.

<details>
<summary>Statuses and follow-up documents</summary>

A decision can also produce the rule and the guide that follow from it. A decision or constraint you settled starts `accepted`; every other document starts `draft`. Review checks the documents that cover the branch against the code, and asks for the verdict on each open choice.

</details>

### Review: the code and the documents agree before merge

```text
/archcore:review
```

When documents cover the change, `/archcore:review` compares the branch with them in both directions. Each finding names the code and the document that disagree, and carries one verdict:

- `code-wrong`: the code breaks a document that still stands. Fix the code.
- `spec-wrong`: the document is out of date. Fix the document.

Review also closes what is open. It asks your verdict on each open proposal and each finished investigation, removes finished plans, and offers to accept the drafts the code now confirms.

<details>
<summary>Plans, and changes no document covers</summary>

When a plan covers the branch, review checks its tasks and closes the plan when the work is done.

When a spec covers user-facing behavior that runs and has no examples yet, review writes them in Given/When/Then form.

When no document covers the change, review still checks the branch against the decisions and rules the project has. Review also offers to record what the change leaves for a later reader.

</details>

---

## What you get

Each command and each recorded sentence leaves plain Markdown in `.archcore/`, versioned with the code it describes. The document type is in the filename.

```text
.archcore/
├── architecture/
│   └── architecture-overview.doc.md    ← /archcore:init
├── conventions/
│   └── project-stack.rule.md           ← /archcore:init
└── api/
    ├── rate-limiting.spec.md           ← /archcore:plan
    ├── rate-limiting.plan.md           ← /archcore:plan
    ├── token-bucket-in-redis.adr.md    ← a plain sentence
    └── error-shapes.rule.md            ← a plain sentence
```

A change to a document is a diff in a pull request, like a change to code. This repository's own [`.archcore/`](https://github.com/archcore-ai/archcore/tree/dev/.archcore) is a working example.

---

## How it compares

| | Chat history | One `CLAUDE.md` or `AGENTS.md` | Archcore |
| --- | --- | --- | --- |
| Where context lives | In one session | In one file in the repo | In typed documents in `.archcore/` |
| Next session | Starts from zero | Reads the whole file | Reads the documents for the files it changes |
| Who writes it | Nobody | You, by hand | The agent, from one sentence from you |
| Kinds of context | Mixed in the chat | Mixed in one file | Specs, decisions, rules, plans, and guides, each in its own type |
| Checked against code | No | No | `/archcore:review` before merge |

The trade-offs are real. The documents are files in your repo: the agent corrects them together with the code, and your team reviews both. A small fix gets no documents, so Archcore adds little to a project that has only small fixes. A single `CLAUDE.md` is still enough for a small repo with few rules.

---

## Go deeper

- [How Archcore works](https://archcore.ai/how-to-use/)
- [Quick start](https://docs.archcore.ai/start/quick-start/)
- [Commands](https://docs.archcore.ai/guides/commands/)
- [Contributing](https://github.com/archcore-ai/archcore/blob/dev/CONTRIBUTING.md) (the source is on `dev`)
- [Apache 2.0 license](LICENSE)
