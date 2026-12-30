---
title: "File Context Resolution — The Documents That Constrain an Edit to One File"
status: accepted
tags:
  - "component:cli"
  - "hooks"
  - "integrations"
  - "mcp"
---

## Purpose & Scope

This spec defines the file-context result: for one repository file, the ordered, bounded set of `.archcore/` documents that constrain an edit to it. Normative for the engine in @cli/internal/advisory/code_alignment.go and its three renderers: the pre-edit hook (`preToolUseHandler` in @cli/cmd/hook_command.go), the shell-change hook (`changedFilesHandler` in @cli/cmd/hook_file_hint.go), and the `for_path` mode of `search_documents` (@cli/internal/mcp/tools/search_documents.go). Dependents: coding agents on every host Archcore wires, the plugin's next-step mod (@plugin/plugins/archcore/hooks/next-step.tsx), and the context-panel pilot.

Out of scope: the write guard; the other `search_documents` modes; the context address that tells an agent to request this result.

## Surface

- Input: one file path, relative to the project root or absolute. An absolute path outside the session root selects the nearest ancestor holding `.archcore/` as the project, per @.archcore/mcp/call-root-resolution.spec.md.
- Row fields: `path` (with the `.archcore/` prefix), `type`, `title`, `status`, `source_kind`, `reason`. The `for_path` envelope adds `size` (body bytes without frontmatter), `outline` (H2 headings), and `outline_more` (headings past the outline cap); the hook text does not render them.
- `reason` values: `file` (the body names the file), `kind` (a `rule` or `cpat` names the file's compound extension, such as `.test.tsx`, or a glob such as `Apps/**/*.swift` that matches the file; or an accepted one names a base name several tracked files share), `directory` (the body names a directory of the file), `general` (a pathless `rule` or `cpat`, or an accepted pathless `adr`). A `rejected` document gives no row.
- Result parts, in order: matched rows (`file`, `kind`, then `directory`), the rules part (`rule` and `cpat` rows whose own scope covers the file, then general rows), one remainder line per part. The general remainder names `adr` in its `list_documents` call only when the cut removed an `adr` row, and `status="accepted"` only when every cut row is accepted. The hook opens the rules part with the line `Rules that apply to this file:`. The shell-change hook renders the general rows apart from the parts of one file.
- Renderings: the pre-edit hook text, opened by the marker line `[Archcore Context] Read these before editing <file>:`; the shell-change hook text, opened by `[Archcore Context] <file> changed. Read these and check the change against them:`, with the general rows in one last block opened by `[Archcore Context] These documents name no path. Check the change against each one that fits it:`; and the JSON envelope of `search_documents` under `for_path`.
- Compaction signal: the host starts a session with source `compact` or `clear` after it drops context. Claude Code and Codex CLI give the signal.
- Conversation: the main thread of a session, or one subagent of it, told apart by `agent_id`.
- Ranked types: `rule`, `cpat`, `adr`, `spec`, `scenario`, `guide`, `doc`, in that priority.

## Normative Behavior

1. WHEN a document names the edited file by full path, `@`-path, or file name, the engine MUST give it reason `file`.
2. The engine MUST order matched rows by reason: `file`, then `kind`, then `directory`.
3. WHEN two rows tie on reason and matched depth, the engine MUST rank an `accepted` document above a `draft`.
4. WHEN two rows still tie, the engine MUST rank by type priority, then by the number of matches.
5. The engine MUST NOT order rows by document path except as the final tie-break.
6. The engine MUST rank `doc` below every other ranked type.
7. The engine MUST list each `rule`, each `cpat`, and each accepted `adr` that carries no code reference as a `general` row.
8. The engine MUST place general rows after matched rows.
9. The engine MUST render every row path with the `.archcore/` prefix that `get_document` accepts.
10. WHEN a part holds more rows than its cap, the engine MUST state the omitted count and the call that returns them.
11. WHEN the edited file lies outside every source root, the engine MUST still return `file` rows and general rows.
12. WHEN the hook renders a non-empty result, the hook MUST open it with one line telling the agent to read the rows before editing.
13. The hook and the `for_path` mode MUST return the same matched rows, in the same order, for one file and one corpus.
14. The engine MUST mark a row from a global source as global in both renderings.
14a. The engine MUST mark the row of a document that is not `accepted` with `[draft]` in the hook text.
15. WHEN a conversation already received a hint for a file and no compaction signal followed, the hooks MUST NOT emit another hint for that file.
16. WHEN a `rule` or `cpat` names the compound extension of the edited file, the engine MUST give it reason `kind`.
17. WHEN two general rows share a status and a type priority, the engine MUST rank a local document above a global one.
18. WHEN the stem of the edited file is a generic stem, the engine MUST NOT give reason `file` for its bare name.
19. WHEN another tracked file shares the base name of the edited file, the engine MUST NOT give reason `file` for that bare name.
20. WHEN another tracked file shares the base name and an accepted `rule` or `cpat` names it, the engine MUST give reason `kind`.
21. WHEN a `rule` or `cpat` declares a scope that covers the edited file, the engine MUST list it in the rules part ahead of the general rows. A covering glob gives reason `kind`. A directory of the file named as itself gives reason `directory`. The longest covering pattern ranks first. Source roots do not limit this behavior, and a `file` or `kind` match by name takes precedence.
22. The engine MUST give reason `directory` for a higher directory of the edited file only where the document names that directory as itself. A path or a glob through it does not count.
23. WHEN `search_documents` renders a `for_path` row, the handler MUST add `size`, `outline`, and `outline_more`.
24. WHEN rows of the rules part cover the file equally narrowly, the engine MUST rank them by status, `accepted` first, then `rule` and `cpat` above `adr`.
25. WHEN a Claude Code `Bash` call completes, the shell-change hook MUST emit a hint for each file under the project root that changed since the previous `Bash` call of the conversation, within the caps below.
26. The shell-change hook MUST take the changed files from the git working tree, never from the command text.
27. WHEN more than 3 changed files await a hint, the shell-change hook MUST state the count of the files it did not check.
28. WHEN a conversation already received the general rows of a project from the shell-change hook, the hook MUST omit the general rows of that project.
29. IF the host gives no compaction signal or the payload names no session, THEN the pre-edit hook MUST emit the hint on every edit.
30. WHEN the changed files lie under more than one top-level directory, the shell-change hook MUST take one file from each directory before it takes a second file from any directory.
31. WHEN a `Bash` call changed a `.archcore/` Markdown file, the shell-change hook MUST add the validation failures of the store to its output.
32. The shell-change hook MUST place the general rows of a project after the hints of all changed files. A file that only general rows cover takes none of the 3 hints.

## Constraints & Invariants

- Constraint: matched rows MUST NOT exceed 5, so five documents fit the hook budget with their titles.
- Constraint: general rows MUST NOT exceed 10.
- Constraint: the hint of one file MUST NOT exceed 2 048 runes. Codex caps hook context at 2 500 tokens per handler.
- Constraint: the shell-change hook emits at most 3 hints per call and starts no hint after 1 second. Without a previous `Bash` call, its window is the reported `duration_ms` plus 2 seconds.
- Constraint: behavior 30 replaces plain path order. In plain path order a change to server code and to web code spent the 3 hints on the first directory, and no hint named the web files in 2 of 4 two-area tasks measured on 2026-12-30.
- Constraint: behavior 32 exists because general rows under the header of the first changed file read as rules of that file and hid the row that names it. On a two-area task Haiku 5.5 kept both area rules in 21 of 24 runs with behavior 32 and in 18 of 24 runs of v0.19.0 (2026-12-30, p = 0.46), so the gain is not proven.
- Constraint: the general block of one project MUST NOT exceed 2 048 runes. It adds to the 3 hints.
- Constraint: behavior 31 covers the write the pre-write guard cannot see. The guard matches the edit tools of a host, and a shell redirect or `sed -i` on a document passes it.
- Constraint: the shell-change hook does not see a change the same command committed, a deleted file, a file inside a submodule or a nested repository, or a file whose modification time the command kept. A change by another process inside the window is named too.
- Constraint: on 2026-12-23 the shell-change hook took a median of 86 ms in a field repository of about 17 000 tracked files and 16 to 26 ms in three smaller ones, without the plugin launcher, which took 53 ms.
- Constraint: a row `outline` holds at most 8 H2 headings of at most 40 runes each, so outlines cannot spend the response budget.
- Constraint: the `for_path` response MUST NOT exceed 8 000 characters. Copilot in VS Code stores a result over 8 × 1 024 characters in a file.
- Constraint: the hook computation MUST finish inside the one-second host budget of the hook runtime contract.
- Invariant: the result size is a function of the caps, never of corpus size.
- Invariant: a document carries no code reference when no reference the `path_ref` extractor (`docs.ExtractPathRefs`) finds names an existing file or directory of the project.
- Invariant: a document that qualifies for `kind` and for `general` takes `kind`.
- Invariant: a document names a compound extension only where no file-name character precedes it: `*.test.tsx` names the kind, `Form.test.tsx` names one file.
- Invariant: a document names a bare file name only where no file-name character and no `.` precedes it: `create_document.go` and `.mcp.json` do not name `document.go` and `mcp.json`.
- Invariant: a full-path or `@`-path match still gives a generic-stem file reason `file`; the stems are `genericFileStems` in @cli/internal/advisory/code_alignment.go. The tracked files are those `git ls-files` lists.
- Invariant: behaviors 21 and 22 exist because on 2026-11-18 a 20-file hot set received 17 of 89 rules that declared a covering scope in one field project whose `Apps/` and `Server/` lie outside the default source roots, and 31 of 182 in a second field project, where a path through `features/` matched about 219 documents for every file under it.
- Invariant: behaviors 7, 16, and 21 include drafts because an agent creates most rules as `draft` and nobody promotes them. On 2026-12-27, of 474 code files in a field corpus, 120 received a rule with accepted rules only and 437 with drafts included; files that received nothing fell from 114 to 16.
- Invariant: behavior 17 exists because a local document is authoritative over a global one on the same topic; on 2026-10-15 the path tie-break let 8 global rules fill every shown general row and hid each local pathless rule.

## Failure Behavior

1. IF no matched row and no general row exists, THEN the hook MUST emit nothing.
2. IF the scan cannot finish inside the host budget, THEN the hook MUST emit nothing and allow the edit.
3. IF `for_path` names an absolute path with no ancestor directory holding `.archcore/`, THEN `search_documents` MUST return an error that holds no absolute path and names the `project` argument.
3a. IF `for_path` names a relative path that escapes the project root, THEN `search_documents` MUST return an error that holds no absolute path.
4. IF one document cannot be read, THEN the engine MUST skip it and keep the other rows.
4a. IF git cannot list the changed files, THEN the shell-change hook MUST emit nothing.
5. IF the engine cannot list the tracked files, THEN the engine MUST apply only behavior 18 to bare names.

## Conformance

An implementation is conformant when it satisfies behaviors 1–32, holds every constraint and invariant, and degrades per the failure rules. @cli/cmd/hook_file_hint_test.go pins behaviors 15 and 25–32.
