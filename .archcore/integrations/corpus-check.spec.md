---
title: "Corpus Check — The Document Claims a Lookup Settles"
status: accepted
tags:
  - "component:cli"
  - "precision"
  - "review"
---

## Purpose & Scope

This spec defines `archcore check`: one deterministic pass over the local documents that reports every claim a lookup settles, so `/archcore:review` spends model turns only on claims that need judgment. Normative for @cli/internal/advisory/corpus_check.go, @cli/internal/advisory/code_scan.go, @cli/internal/advisory/corpus_delta.go, @cli/internal/git/base.go, and @cli/cmd/check.go. Dependents: the actualize track's check 4 (@plugin/plugins/archcore/skills/_shared/tracks/actualize.md) and the `archcore-auditor` agent.

Out of scope: verdicts on old findings; semantic claims; global sources. The exit code is a gate on the findings the branch added; the review still decides each finding.

## Surface

- Invocation: `archcore check [scope...]`, where a scope is a document or a directory under `.archcore/`; `--project` names the root.
- Exit codes: 0 — no new blocking finding; 1 — a new blocking finding, a blocking kind that could not run inside a git repository, an interrupted run, or an operational error as before.
- Output: one JSON object on stdout with `documents`, `totals` per kind, `findings`, `omitted` per kind, `skipped` per kind, `new_totals` per kind, and `base`.
- `base`: `ref` and `commit` of the chosen merge base, or `error` with the reason no base was found.
- Finding fields: `kind`, `doc`, `other`, `subject`, `evidence`, `count`, `historical`, `status`, `normative`, `line`, `new`, `owner`.
- Dated entry: a paragraph, heading, or list item that opens with `Updated`, `Changed`, `Amended`, `Revised`, `Reopened`, `Reviewed`, `Settled`, `Added` (each with optional `on`), or `Session of`, or a Russian equivalent, then an ISO date; or a list item whose label holds `(<who>, <date>):`.
- Base candidates, in this order: the target of `refs/remotes/origin/HEAD`, then `origin/<name>` and the local `<name>` for `main`, `master`, `dev`, `develop`, except the local branch `HEAD` is on: a branch is no base for itself, so its unpushed commits count as new. Missing refs are dropped.
- Deferred candidate: a target of `refs/remotes/origin/HEAD` that is `origin/<name>` of the branch `HEAD` is on, where `<name>` is not `main`, `master`, `dev`, or `develop`. A clone of a checkout that sat on a feature branch has this layout. The deferred candidate counts only when no other candidate has a merge base with `HEAD`; it then makes the commits on the server copy old and the unpushed commits new. Git records no difference between that clone and a project whose default branch has another name, so the residual case is a branch with a pushed bad commit in a repository with no other candidate: the gate passes it.
- Chosen base: the candidate whose merge base with `HEAD` has the fewest commits up to `HEAD`; a tie goes to the fewest commits up to the candidate, then to candidate order.
- Kinds: `unresolved_path`, `line_anchor`, `missing_identifier`, `missing_string`, `draft_cited_by_code`, `dangling_code_citation`, `duplicate_text`, `restated_code`, `machine_path`, `finished_plan`, `oversize`, `journal`.
- Machine path: a backticked, `@`-prefixed, or Markdown link target token outside a fenced block that starts with `/Users/<seg>/`, `/home/<seg>/`, `/var/folders/`, `/private/var/folders/`, `/tmp/`, `/private/tmp/`, or `<drive>:\Users\`, has one more segment, and holds no `…`, `...`, `<`, `{`, or `$`. A fenced block closes only on a bare run of its fence character at least as long as the opening run. A path that code also holds as text is still a machine path; the check makes no exception by shape.
- Finding identity: `kind`, `doc`, `other`, and `subject`; a `line_anchor` identity omits `subject`. Count-bearing kinds: `line_anchor`, `draft_cited_by_code`, `dangling_code_citation`, `journal`.
- Blocking finding: a new finding that is not `historical`, of kind `line_anchor`, `machine_path`, or `finished_plan`, or of kind `unresolved_path` in a claim-type document. The set is fixed.
- Claim types: `rule`, `cpat`, `adr`, `spec`, `doc`, `guide`, `scenario` — the types whose statements claim present state.
- Inside a git repository: `GIT_DIR` is set, or the project directory or a directory above it holds a `.git` entry, along the path as given or with its symbolic links resolved. No git process decides it, so a failing git never reads as outside; a path that does not resolve counts as inside.
- Git-dependent kinds: `unresolved_path`, `missing_identifier`, `missing_string`, `draft_cited_by_code`, `dangling_code_citation`, `restated_code` — the kinds that need the tracked-file list.
- Prohibition line: a line with a negated BCP 14 keyword, the keyword followed by `NOT`.
- Cited path: a backticked or `@`-prefixed token that holds a `/`. A segment may hold parentheses, as in the route group `app/(shop)/page.tsx`.
- Scanned code: tracked files outside `.archcore/` with an extension from `templates.CodeReferenceExtensions` or a localization format, at most 1 MiB each. Markdown outside `.archcore/` is scanned for document citations only.

## Normative Behavior

1. The check MUST skip every document with status `rejected`.
2. WHEN a cited path resolves under no project or package root, the check MUST report `unresolved_path` with the last commit that touched it, or `never-tracked`.
3. WHEN that commit moved the path, the check MUST name the new path in `evidence`.
3a. WHEN that commit moved every renamed file of a cited directory to one directory under its old relative path, the check MUST name it in `evidence`.
4. The check MUST NOT report a cited path whose first segment exists under no root.
5. WHEN a cited slash glob matches no tracked file and no directory of one under any root, the check MUST report `unresolved_path` with evidence `glob-matches-nothing`.
6. WHEN a document cites a line anchor, the check MUST report one `line_anchor` with the count and the first anchor.
7. WHEN a claim-type document cites a code identifier no scanned file holds as a whole token, the check MUST report `missing_identifier`.
8. The check MUST NOT report an identifier that a prohibition line of the same document names.
9. The check MUST NOT report an identifier that contains `xxx` in any letter case.
10. WHEN a `spec` or `scenario` quotes «interface text» no scanned file holds, the check MUST report `missing_string`.
11. WHEN every cited line of a subject in a document narrates a removal, the check MUST set `historical: true`.
12. WHEN a cited line of a subject carries a BCP 14 keyword, the check MUST set `normative: true`.
13. The check MUST order a non-historical finding before a historical one.
14. Among findings of equal history, the check MUST order an `accepted` document's finding before any other status.
15. Among findings of equal history and status, the check MUST order a normative finding before a prose one.
16. WHEN scanned code cites `<slug>.<type>` of a local `draft`, the check MUST report `draft_cited_by_code`.
17. WHEN scanned code cites `<slug> <type>` and that local document exists as a `draft`, the check MUST report `draft_cited_by_code`.
18. WHEN scanned code cites `<slug>.<type>` of no local document, the check MUST report `dangling_code_citation`.
19. WHEN two documents share three or more eight-word runs, the check MUST report `duplicate_text`.
20. The check MUST NOT count a run that four or more documents share.
21. WHEN scanned code holds at least three lines and half the non-empty lines of a fenced code block, the check MUST report `restated_code`.
22. WHEN the first line that names an unresolved path narrates a removal, the check MUST set `historical: true` on its `unresolved_path` finding.
23. WHEN a document cites a machine path, the check MUST report `machine_path` with the path as `subject` and its line in `line`.
24. WHEN a `draft` or `accepted` proof-tracked plan has no frontier phase, the check MUST report `finished_plan`.
25. WHEN every checkbox under `## Tasks` in a `draft` or `accepted` legacy plan is checked and at least one exists, the check MUST report `finished_plan`.
25a. WHEN a `draft` or `accepted` legacy plan's `## Declared Delta` names one or more documents on `create` or `adds` lines, the merge base holds the same plan bytes, and every named document exists in both trees, the check MUST report `finished_plan`.
25b. WHEN the base tree cannot be read, the check MUST NOT report a `finished_plan` of behavior 25a, so a landed plan is never new.
26. The check MUST read the base tree without changing the index, the worktree list, or `HEAD`.
27. WHEN the base findings lack the identity of a head finding, the check MUST set `new: true` on it.
28. WHEN the base holds the identity of a count-bearing finding with a smaller `count`, the check MUST set `new: true` on the head finding.
29. The check MUST order every new finding before every finding that is not new, ahead of behaviors 13–15.
30. The check MUST count the new findings of each kind in `new_totals` before the cap.
31. WHEN the chosen base commit equals `HEAD` on a clean working tree that tracks every head document, the check MUST skip the base read and report no new finding.
32. WHEN a new blocking finding exists, the command MUST exit 1 after it writes the report.
33. WHEN the command exits 1 for a new blocking finding, the command MUST name the count and kinds on stderr.
34. The check MUST order every new blocking finding before every other new finding, ahead of behaviors 13–15.
35. WHEN a body passes its type's cap in `templates.MaxBodyLines`, the check MUST report `oversize` with the line count and cap.
36. WHEN a body that is not a plan or a spec without `surface` holds a write-time journal pattern, the check MUST report `journal`.
37. The check MUST NOT count an `oversize` or `journal` finding as blocking.
38. The check MUST read the newest commit of each distinct `unresolved_path` from one `git log -1` of that path alone.
38a. IF the `git log -1` of one path fails or is cut, THEN the check MUST keep `never-tracked` for that path only.
38b. IF git cannot list a known commit's renames whole, THEN the check MUST keep that commit in `evidence` with `rename unknown`.
39. The check MUST NOT take a code identifier or «interface text» inside a code block as a claim.
40. The check MUST NOT report `missing_string` for «interface text» that a prohibition line quotes only after its keyword.
41. The check MUST NOT count an eight-word run inside a code block toward `duplicate_text`.
42. The check MUST set the `count` of a `duplicate_text` finding to the larger of the two documents' numbers of distinct passages, where a passage of a document is a maximal stretch of its words that each lie in a counted run the other document holds.
43. WHEN one `duplicate_text` document's type ranks higher in `rule`, `adr`, `spec`, `doc`, the check MUST name it in `owner`.
44. WHEN a body that is not a plan holds two or more dated entries, the check MUST report `journal`.

## Constraints & Invariants

- Constraint: each kind MUST NOT exceed 40 findings; `omitted` counts the rest.
- Constraint: the pass MUST read each scanned file at most once.
- Constraint: the code scan MUST NOT run more than 8 workers that hold one file each, nor path evidence more than 8 git processes; neither result depends on the schedule. Path evidence passes no git option that git 2.22 lacks, pins `log.showSignature=false`, `log.follow=false`, and `diff.renameLimit=1000`, accepts only full commit names from the log, reads renames from one `git diff-tree -M` per distinct newest commit against its first parent, and gives the same result under `diff.relative=true`.
- Constraint: an `unresolved_path`, `missing_identifier`, or `missing_string` finding MUST carry in `line` the first live cited line, trimmed and cut to 200 runes, so the review decides it without a second lookup.
- Invariant: a finding is a settled lookup, never a verdict; the review decides each one. The exit code reflects only new blocking findings.
- Invariant: the `findings` list stays the full list of today, so a reader of the earlier output keeps working; `new`, `new_totals`, and `base` are additive.
- Invariant: the head side is the working tree, uncommitted and untracked documents included.
- Invariant: a directory of the working tree anchors a cited path in the base run too, so an old claim under an ignored directory is not new.
- Invariant: a renamed document's findings count as new; the comparison does not follow renames.
- Invariant: the base export writes only the documents, the scanned files, and the symbolic links; the tracked-file list of the base tree answers whether any other cited path exists.
- Invariant: the base run finds a cited path wherever `os.Stat` finds it in the working tree: through a symbolic link of the base tree, and in any letter case when the working tree's file system ignores case. A link that leaves the tree counts as existing, so the base reports less and the head's finding stays new.
- Invariant: a path inside a submodule exists in the base run only when the working tree holds a checkout of that submodule (`<submodule>/.git` exists); for a submodule the clone never initialized, the base answers "missing", as `os.Stat` does at head.
- Invariant: within one priority, findings keep the order each check produced them in.
- Invariant: a `<slug>.<type>` code citation needs a hyphen in its slug, so `data.plan` in code is a field access; a `<slug> <type>` citation counts only for a document that exists, so "the plan" in a comment is a phrase.
- Invariant: a `<slug>.<type>` followed by `.` and a file-name character is a file name (`checkout-flow.spec.ts`), not a citation; a sentence-final `.` or `.md` ends a citation.
- Invariant: on 2026-11-18 the pass took 9.5 s over the 265 documents and 15 341 tracked files of a field corpus. A `git grep -F -f` over the 3 953 cited identifiers did not finish in 300 s.

## Failure Behavior

1. IF the tracked-file list cannot be read, THEN the check MUST report each git-dependent kind under `skipped` with the git error as the reason.
2. IF the tracked-file list cannot be read, THEN the check MUST still run `line_anchor` and `duplicate_text`.
3. IF a scanned file cannot be read, THEN the check MUST skip it and keep the other findings.
4. IF no base candidate has a merge base with `HEAD`, THEN the check MUST compare against an empty base, so every finding is new.
5. IF the check compares against an empty base, THEN the check MUST write the reason in `base.error`.
6. IF the repository is shallow and a base candidate has no merge base with `HEAD`, THEN the check MUST compare against an empty base and name the shallow clone in `base.error`.
7. IF the project is outside a git repository, THEN the check MUST compare against an empty base.
8. IF the base tree cannot be read, THEN the check MUST compare against an empty base.
9. IF the tracked-file list of a project inside a git repository cannot be read, THEN the command MUST exit 1 after the report.
10. IF the command exits 1 under failure rule 9, THEN the command MUST name each skipped blocking kind and the git error on stderr.
11. IF a git query on an existing base candidate fails, THEN the check MUST compare against an empty base.
12. In a full clone, the check MUST NOT drop a base candidate for a reason other than a missing ref, unrelated history, or a deferred candidate when another candidate has a merge base with `HEAD`.
13. IF `HEAD` is on a local candidate branch and no other candidate has a merge base with `HEAD`, THEN the check MUST compare against an empty base.
14. IF the run receives an interrupt or a termination signal, THEN the command MUST exit 1 without a report.
15. IF the command exits 1 under failure rule 14, THEN the command MUST print one stderr line that names the interruption and no gate verdict.

## Conformance

An implementation is conformant when it satisfies behaviors 1–44, including 3a, 25a, 25b, 38a, and 38b, holds every constraint and invariant, and degrades per failure rules 1–15. @cli/internal/advisory/corpus_check_test.go seeds one finding and one look-alike for each of the first eight kinds, pins the priority order, the moved-to evidence, and the skip outside git. @cli/internal/advisory/corpus_delta_test.go seeds `machine_path` and `finished_plan` with their look-alikes, pins the changed-plan and missing-base negatives of behaviors 25a and 25b, and pins a new finding that ranks past the cap without the new-first order, the base choice, the empty base, and the unpushed commit on a default branch. The corpus checks also exercise the size cap, dated entries, code-block exclusions, prohibitions, distinct passages, duplicate owner selection and path evidence. The delta tests verify that oversize and journal findings alone leave the gate open. @cli/internal/git/base_test.go pins the deferred candidate. @cli/cmd/check_test.go pins exit 0 on the base branch, exit 1 for a new blocking finding, and the interrupted run.