# Claude Code Repository Instructions

Read and follow `AGENTS.md` before creating or editing repository documentation, Archcore documents, skills, agents, rules, or user-facing Markdown.

## Shared agent instructions

`AGENTS.md` is the shared instruction file for every host, including the `## Integrations` section. It is imported below so Claude Code receives it natively.

@AGENTS.md

## Archcore operations

Use Archcore MCP tools for all `.archcore/` document operations.

- Create documents with `create_document`.
- Update documents with `update_document`.
- Remove documents with `remove_document`.
- Read documents with `list_documents` and `get_document`.
- Manage document relations with `add_relation`, `remove_relation`, and `list_relations`.

Do not use direct file-writing tools to modify `.archcore/` documents.

Before creating an Archcore document:

1. Check existing documents for duplicates.
2. Read the relevant content contract under `plugin/plugins/archcore/skills/_shared/`.
3. Read `plugin/plugins/archcore/skills/_shared/precision-rules.md`.
4. Apply the controlled technical writing policy in `AGENTS.md`.

When modifying files under `plugin/plugins/archcore/skills/`, preserve existing routing terminology, document-type names, tool names, state names, and contract semantics.

Do not edit content inside an Archcore-managed block:

```text
<!-- archcore:start --> managed by `archcore init`, block v6 — edit outside these markers
## Archcore — project context for this repo

`.archcore/` holds this project's recorded context as typed Markdown files,
`<slug>.<type>.md`, in three categories: knowledge (decisions, rules, contracts,
reference), vision (requirements, plans, research), and experience (lessons from
past work). `list_documents` filters by `category` and `types`.

Before you change, test, or explain code here, call `search_documents` with `for_path` set to the file, and read the rules, decisions, and specs it returns with `get_document`. Accepted rules and decisions bind the change. Without the Archcore MCP tools, read `.archcore/` as Markdown: the `*.rule.md` files first, then grep `.archcore/` for the file name.

1. Once per session, before the first code edit, call `list_documents` with
   `types: ["rule", "cpat"]` and `status: "accepted"`, and read every rule that
   applies to the code you will write. A rule that names no path reaches you this way.
2. Before you state how this system behaves, search the topic. Cite the document,
   or say that none exists.
3. If the task would break an accepted rule or decision that the user did not ask to
   change, ask the user before you edit.
4. If a search is empty, read `near_misses` and retry with fewer words before you
   conclude that no document exists.
5. When the user settles a choice ("we'll use X", "from now on Y") or gives a reason or a
   limit the code cannot show, record it in the document that owns the subject, or, if
   later work must follow it, in a new one. A reversed decision gets a new document that
   supersedes the old one, whose status stays.
6. Record what the work leaves open or rests on, each as a draft: a choice the user named
   as open is an `rfc` (a question of your own goes into the document you write or your
   reply); a choice that waits for a fact no source holds is an `rnd`; an external material
   a claim falls without is an `evidence`; a user path no spec covers yet is a `journey`,
   accepted when the user said the team agreed on it.
7. When the change the user ordered makes part of a document wrong, accepted or not,
   correct that part with `update_document` in the same task and keep the status. If the
   user did not order the new behavior, fix the code, not the document.
8. Do steps 5 to 7 without asking or offering. Name each document you wrote in one line
   of your reply.

If the Archcore MCP tools are missing or fail to connect, tell the user once, then
take the file route above. Do not write `.archcore/` files by hand.

A `.archcore/` may also declare **global sources** — shared, org-wide context.
`list_documents` / `search_documents` surface them alongside local docs, tagged
`source_kind: "global"` with a `source_root`. Treat them as defaults a local doc
can override. A change to a source reaches every project that declares it: make
one only when the user asks, with `project` set to its `source_root`.

Skip these steps only for turns this repo would have no opinion on: syntax
trivia, throwaway snippets, pure mechanics.
<!-- archcore:end -->
```

Keep repository-specific instructions outside that block.
