---
title: "get_document MCP Tool Contract — Whole Document or Named H2 Sections"
status: accepted
tags:
  - "component:cli"
  - "mcp"
surface: interface
---

## Purpose & Scope

This spec is normative for the reply of the `get_document` MCP tool of `archcore mcp`. Agents in every host read documents through it. The plugin hook `plugin/plugins/archcore/hooks/next-step.tsx` parses the frontmatter from the `content` field.

This spec covers the `path` and `sections` parameters and the reply fields. It does not cover path validation (see @.archcore/mcp/call-root-resolution.spec.md) or relation storage.

## Surface

Handler: @cli/internal/mcp/tools/get_document.go. Section parser: @cli/internal/docs/sections.go.

### Operations

| Parameter | Required | Meaning |
|---|---|---|
| `path` | yes | A document path an Archcore tool or hook returned. |
| `sections` | no | H2 heading names, without `## `. |
| `project` | no | The project root that holds `.archcore/`. |

Reply fields: `path`, `category`, `type`, `title`, `status`, `tags`, `mtime`, `content`, `source_id`, `source_kind`, `source_root`, `outgoing_relations`, `incoming_relations`, and `partial` and `sections_missing` only when `sections` is given.

### Errors

A tool error names `document not found: <path>` or a sanitized read failure. A tool error never carries an absolute path (@.archcore/mcp/no-absolute-paths-in-mcp-errors.rule.md).

### Compatibility and Versioning

`sections` is optional, and `required` stays `["path"]`. A client that never sends `sections` receives the reply of v0.16.0 byte for byte.

## Normative Behavior

1. WHEN a call carries no `sections` or an empty `sections` array, the handler MUST return the whole file as `content`.
2. WHEN a call carries a non-empty `sections` array, the handler MUST keep the frontmatter block at the start of `content`.
3. WHEN a call carries a non-empty `sections` array, the handler MUST add to `content` each top-level H2 section whose heading matches a name.
4. The handler MUST compare a heading with a name case-insensitively, after trimming spaces.
5. The handler MUST keep the selected sections in document order.
6. The section parser MUST end a section at the next top-level H2 heading or at the end of the body.
7. The section parser MUST NOT treat a heading inside a fenced block, list item, or block quote as a section boundary.
8. WHEN a requested name matches no section, the handler MUST list that name in `sections_missing`, in request order.
9. WHEN every requested name matches a section, the handler MUST omit `sections_missing`.
10. WHEN a requested name ends in `…`, the handler MUST match every heading that starts with the text before `…`, case-insensitively.
11. WHEN a call carries a non-empty `sections` array, the handler MUST set `partial` to `true`.
12. The `get_document` description MUST state that a reply with `partial` is not `update_document` content.

## Constraints & Invariants

- The frontmatter stays in every reply, because released plugin hooks read `status` from `content`.
- Text before the first H2 belongs to no section and is dropped when `sections` is given.
- `title`, `status`, `tags`, and relations come from the whole file in both modes.
- WHEN `sections` is given, line endings in `content` are normalized to `\n` and a leading byte order mark is removed.

## Failure Behavior

1. IF `path` is missing, THEN the handler MUST return a tool error.
2. IF the document does not exist, THEN the handler MUST return a tool error that names the path.
3. IF every requested name is missing, THEN the handler MUST return the frontmatter and list every name in `sections_missing`.

## Conformance

An implementation conforms when it meets every numbered clause and every invariant.

- 1: `TestHandleGetDocument_NoSectionsIsByteIdentical`
- 2, 3, 5: `TestGetDocumentSections`
- 4: `TestSelectSections`
- 6, 7: `TestSplitSections`, `TestGetDocumentSections_SectionsIgnoreHeadingsInFences`
- 8, 9: `TestGetDocumentSections_UnknownSectionIsReported`, `TestGetDocumentSections`
- 10: `TestOutlineEntrySelectsItsSectionInGetDocument`
- 11, 12: `TestGetDocumentSections_ReplyIsMarkedPartial`
- F1, F2: `TestHandleGetDocument_PathTraversal` and the not-found tests in `get_document_test.go`
- F3: `TestSelectSections`

Example (non-normative):

```text
Given an ADR with Context, Decision, and Consequences
When get_document runs with sections ["Decision", "Rationale"]
Then content holds the frontmatter and the Decision section, and sections_missing is ["Rationale"]
```
