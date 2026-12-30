---
title: "The Advisory Subsystem"
status: accepted
tags:
  - "architecture"
  - "code-quality"
  - "component:cli"
  - "integrations"
---

## Overview

`internal/advisory` holds the four engines the hooks call; all four are advisory, all four fail open,
and none of them can block an edit.

The one thing that blocks is the write guard at @cli/cmd/hook_write_guard.go, which runs first and alone
and is not part of this subsystem. Everything described here degrades to silence on error.

## Content

### The four engines

- `CodeAlignment` runs before a source edit (`preToolUseHandler`) or on `search_documents` with `for_path`. It returns the documents that constrain the file. `ChangedFileAlignment` gives the same result after a Claude Code `Bash` call changed files (`changedFilesHandler`), with the `general` rows as a separate text.
- `Precision` runs after a document write (`postToolUseHandler`). It reports vague requirements.
- `Restatement` runs after a document write. It reports a statement copied from a document the written one builds on.
- `Staleness` runs at session start (`buildSessionContext`). It reports documents that mention directories that moved.

One more session-start advisory lives outside this package: the managed-block advisory, described below.

### Code alignment

`CodeAlignment` is the reason a rule reaches an agent that never searched for it.

An agent about to edit a file has no reason to know a document constrains it. `ResolveFileContext` in
@cli/internal/advisory/code_alignment.go gives each matching document a reason — `file` (the body names
the file), `kind` (a `rule` or `cpat` names the compound extension, such as `.test.tsx`),
`directory` (the body names a directory of the file), or `general` (a `rule`, a `cpat`, or an accepted `adr` whose
references name no existing path). A draft row follows the accepted ones and carries `[draft]`. The hook renders the result before the edit; `search_documents`
returns the same result under `for_path`. The shared path-reference extractor lives in
@cli/internal/docs/pathref.go.

A bare file name gives reason `file` only when its stem is not in `genericFileStems` and no other tracked
file carries it; a shared name reaches the edit only through an accepted `rule` or `cpat` that names it,
with reason `kind`. A name counts only where no file-name character and no `.` precede it. `git.BaseNameShared` in @cli/internal/git/git.go asks `git ls-files` with one name
pathspec; outside git only the stem list decides. A file at the project root needs no query: its bare
name is its full path.

Source roots come from `settings.json` → `codeAlignment.sourceRoots`; `ARCHCORE_DISABLE_INJECTION=1` is the kill switch. A file outside every source root gets no `directory` row from a path token; it still gets `file` rows, the rules whose own glob or directory scope covers it, and the general rows. `config.CodeAlignment` preserves unknown nested
keys in `Extra`, so a newer binary's settings survive a write by an older one.

Document types are ranked by how much they constrain an edit — `rule`, `cpat`, `adr`, `spec`,
`scenario`, `guide`, then `doc`. Rows order by reason (`file`, `kind`, `directory`), then match depth,
then `accepted` before `draft`, then type, then mention count. A `scenario` reaches an edit through the
`Anchors:` line of its flows, below the `spec` it illustrates. A type absent from that map is not injected: a `plan` or an
`idea` is context for a discussion, not a constraint on a line of code. The accept-set is derived from
the ranking, so the allowlist has one definition.

The filter is a cost control, not a preference. `docs.ScanTypes` opens only the ranked types, so
the walk rejects roughly three quarters of the corpus before reading anything, on a path that blocks
the user's edit under a one-second host budget. Output is bounded by named ceilings in the advisory package (matched rows, general rows, hook message length, `for_path` response bytes). A `general` row is title only, and at equal status and type priority a local row precedes a global one, so a mounted global
source cannot fill every shown row.

### Precision and restatement

Both run after a document write and both measure a document against a canon, not against code.

`Precision` measures the written document against the canon in `@cli/templates/precision.go`; the engine
and the canon are separate files so either can change alone. It is deliberately over-eager — a false
"look at this" costs a glance. Two of its checks read language data from that canon: a graded clause
with no BCP 14 keyword is reported with the native modal it used (`NativeModals`, one row per
language), and a code reference with a line number is reported when the path ends in one of
`CodeReferenceExtensions` — `plugin/language-neutral-structure-tokens.adr` and
`plugin/code-references-name-a-file-or-directory.adr`.

`Restatement` reads the documents the written one builds on through `implements` and `extends` relations and reports
a statement that survived the move nearly word for word. It matches near-verbatim text only: a
paraphrase scores far under the threshold, because a `prd` requirement and the `spec` behavior that
grades it are meant to differ. The rule it enforces is ownership rule 1 of
`document-types/prd-spec-plan-content-ownership.adr`.

### Staleness

`Staleness` compares the last commit that touched `.archcore/` against everything committed since, and
names the documents that mention the directories that moved.

The correlation is by directory name, so it over-reports by design. It is rate-limited to 24 hours
through an `internal/stamp` claim and bounded in @cli/internal/advisory/staleness.go.

### Managed-block advisory

The managed-block advisory compares the managed block in `AGENTS.md`, `CLAUDE.md`, and `GEMINI.md` with the block the installed CLI writes, and names the fix — `managed-block-version-and-staleness-advisory.adr`.

`agents.InspectInstructionBlocks` in @cli/internal/agents/instructions.go reads the three files and skips a file it cannot read. `describeInstructionBlocks` in @cli/cmd/instructions.go turns each finding into a problem and a fix. The session-start recap (`instructionsAdvisory` in @cli/cmd/hooks_common.go) and `archcore doctor` (`reportInstructionBlocks` in @cli/cmd/doctor.go) phrase that pair for their own readers. Neither surface writes the file.

The recap takes an `internal/stamp` claim in its own `instructions-stamps` scope, once per project in 24 hours. It takes the claim only when a finding exists, so a session with current blocks does not use up the day's advisory.
