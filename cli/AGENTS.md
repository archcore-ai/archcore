# Repository Agent Instructions

The shared Archcore project is the repository root (`..` from this directory).
All `.archcore/` references below name that root, not `cli/.archcore/`.
Run CLI build and test commands from `cli/`.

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

### Archcore + Serena

Applies when the session lists any Serena tool, including a deferred tool that shows only its name.

Session start:

1. Before the first code read, search Archcore for accepted decisions, specifications, and rules on the affected area.
2. Treat accepted Archcore records as constraints on the change.
3. If an accepted Archcore record conflicts with the request, report the conflict to the user.
4. Make no code edit until the user resolves the Archcore conflict.
5. If the host shows Serena tools by name only, load their schemas through tool search before the first code read.
6. Before the first code read, call Serena `initial_instructions` once per session.
7. If no Serena project is active, call `activate_project` for the current repository.

Tool choice:

8. To find where a symbol is used, call `find_referencing_symbols` instead of text search.
9. To find where a symbol is defined, call `find_symbol` instead of text search.
10. To inspect a code file, call `get_symbols_overview` before reading the whole file.
11. To read one symbol, call `find_symbol` with `include_body`.
12. To rename a symbol, call `rename_symbol`.
13. To delete a symbol, call `safe_delete_symbol` when the toolset has it.
14. To find a string, JSON key, configuration key, path, or prose phrase, use text search.
15. To find a project decision, call Archcore `search_documents` instead of reading Serena memory.

Changes:

16. Before changing a symbol's name, type, signature, fields, or serialization annotation, call `find_referencing_symbols` on it.
17. Call `find_referencing_symbols` for a one-line symbol change too.
18. For serialized field names and string keys, also run a text search across code, configuration, and docs.
19. When any skill, including `/archcore:*`, or a plan step says to read code, use Serena tools.
20. To replace a whole symbol, call `replace_symbol_body`.
21. Use ordinary file edits for local changes inside a symbol, prose, configuration, and generated files.
22. If a Serena tool is missing, fails, or lacks language support, use ordinary tools for that file.
23. Name each Serena limitation in the task result.
24. After code edits, run the relevant tests.
25. Report `get_diagnostics_for_file` output beside the test results, never instead of them.

Records:

26. Record architecture and product decisions in Archcore, not in Serena memory.
27. Create a new `.archcore/**/*.md` record with status `draft`, unless the user stated its decision or constraint as settled.
28. Set status `accepted` on an existing record only after the user accepts it.
29. If a document carries `read_only: true`, name its owning project instead of writing to it.
30. If more than one writable `.archcore/` is present, confirm the target project before writing a record.
31. If the project has no `.archcore/`, do not call `init_project` without the user's request.

Result:

32. After a task that changed code, end with `Serena: <tools used>` or `Serena: not used — <reason>`.
33. For a change covered by an Archcore specification or plan, name that record in the result.
34. If another connected recipe conflicts with these instructions, report the conflict in the task result.
35. If another connected recipe conflicts with these instructions, keep that recipe's applicable contribution.

## Purpose

This repository develops the Archcore CLI, MCP server, host integrations, and document templates.

Write technical documentation so that human readers and AI agents can identify the subject, understand the constraints, and apply the information without guessing.

Two profiles govern every document: an ASD-STE100-inspired profile constrains the sentence, and an ISO 24495-1-inspired profile constrains the structure. Both apply everywhere; the document type decides which half binds and which half advises.

The assignment — profile, line format, and metric per document type — lives in the shared Archcore rule `concepts/document-prose-canon`, mounted read-only from the `archcore` global source. Do not restate that assignment here, and do not classify a document into a profile by hand when the rule already assigns one to its type.

This policy is an internal writing profile. It is not a claim of compliance, certification, or approval by ASD, ISO, or any standards organization.

## Scope

Apply this policy when creating or updating:

- `.archcore/**/*.md`;
- `README.md`;
- `docs/**/*.md`;
- `templates/**/*.md`;
- Markdown embedded in Go source;
- CLI help text and error messages;
- MCP tool descriptions and prompts;
- agent instruction files;
- user-facing installation, migration, recovery, and troubleshooting instructions.

Do not rewrite or translate:

- Go identifiers;
- package names;
- commands;
- flags;
- paths;
- configuration keys;
- MCP tool names;
- JSON fields;
- document type names;
- literal values;
- generated output;
- exact quotations from external sources.

## Precedence

Apply instructions in this order:

1. Explicit user requirements.
2. Accepted rules and decisions in `.archcore/`.
3. Type-specific document contracts and templates.
4. This repository writing policy.
5. General stylistic preferences.

When instructions conflict, follow the higher-priority instruction.

## Archcore-first context

Before researching project behavior, architecture, conventions, or implementation approaches:

1. Search `.archcore/` documents first.
2. Read only the documents relevant to the current task.
3. Search the codebase when `.archcore/` does not provide enough evidence.
4. Use external sources only when repository context and source code are insufficient.

Treat global Archcore documents as defaults a local document overrides. Edit one only when the user asks, through its source project (`project` set to its `source_root`). Do not create relations between projects.

## Go code quality

`.archcore/code-quality/` holds the binding coding agreements for this repository. This writing
policy governs prose; those documents govern Go source.

Before writing or editing any `.go` file in `cmd/`, `internal/`, `templates/`, or `main.go`:

1. Call `list_documents` with `tags: ["code-quality"]`.
2. Call `get_document` for each returned path.
3. Apply every clause to the code you write.
4. IF a change must deviate from a clause, THEN add an inline comment that names the clause and the
   reason.
5. IF the code raises a question no document answers, THEN state the gap and propose a document
   rather than inventing an undocumented convention.
6. Run `golangci-lint run ./...` before reporting Go work as complete.

`CLAUDE.md` lists which document binds which kind of change. Do not restate the clauses here.

## General writing rules

1. Identify the intended reader and the task that the text supports.
2. State the purpose, result, or principal conclusion near the beginning.
3. Organize information in the order in which the reader needs it.
4. Express one primary idea in each sentence.
5. Express one topic in each paragraph or list item.
6. Use an explicit actor when responsibility or behavior matters.
7. Prefer active voice when it identifies the responsible component.
8. Put a condition before the action, requirement, or result that depends on it.
9. Use one preferred term for one concept.
10. Do not replace an established term with a synonym for stylistic variety.
11. Preserve identifiers, commands, flags, paths, API names, configuration keys, document types, and literal values exactly.
12. Replace qualitative claims with facts, versions, thresholds, units, or observable outcomes.
13. Mark unsupported technical claims with `[assumption]`.
14. Distinguish current behavior, proposed behavior, planned behavior, and possible future behavior.
15. Distinguish facts, decisions, requirements, examples, and assumptions.
16. Separate instructions, notes, warnings, examples, and explanations.
17. Do not hide required actions inside notes or explanatory paragraphs.
18. Remove filler that adds no architectural, operational, or normative information.
19. Do not invent missing constraints, measurements, behavior, rationale, compatibility, or guarantees.
20. Use visible placeholders when required information is unavailable.

Use placeholders such as:

- `[ACTOR REQUIRED]`
- `[CONDITION REQUIRED]`
- `[METRIC REQUIRED]`
- `[LIMIT REQUIRED]`
- `[EVIDENCE REQUIRED]`

## Terminology

Maintain stable terminology within a file and across related Archcore documents.

- Use the canonical repository term for each concept.
- Define an unfamiliar term before relying on it.
- Do not use the same term for different concepts.
- Do not translate or paraphrase code identifiers.
- Avoid ambiguous pronouns when more than one referent is possible.
- When two existing terms might represent the same concept, surface the conflict instead of silently normalizing it.

Use these repository terms consistently:

- Archcore CLI
- Archcore MCP server
- MCP tool
- document type
- relation type
- host wiring
- SessionStart hook
- managed block
- local document
- global source
- project context
- `.archcore/`

## Procedures and guides

Apply these rules to installation instructions, migrations, runbooks, recovery procedures, troubleshooting, and numbered workflows.

1. State prerequisites before the procedure.
2. State required inputs before the procedure.
3. Use the imperative form for actions.
4. Put one primary action in each numbered step.
5. Put the condition before the step that it controls.
6. Put a warning before a hazardous, destructive, or irreversible action.
7. Do not put mandatory actions in notes.
8. Separate alternative flows into branches or subsections.
9. Preserve commands exactly as the reader must enter them.
10. State the expected result after important verification points.
11. Include rollback or recovery instructions only when repository evidence supports them.
12. Keep background explanation outside the numbered steps.
13. Name the supported platform or host before platform-specific instructions.
14. Do not present unsupported installation methods as alternatives.

Prefer this structure when applicable:

1. Purpose
2. Prerequisites
3. Inputs
4. Procedure
5. Verification
6. Rollback
7. Troubleshooting

Prefer this step form:

`If <condition>, <imperative action>.`

Add an observable result when needed:

`Expected result: <observable outcome>.`

## Requirements, rules, and specifications

Apply these rules to `rule`, `spec`, `brs`, `strs`, `syrs`, `srs`, contracts, invariants, acceptance criteria, MCP contracts, and CLI behavior contracts.

1. Put one requirement in each numbered item.
2. Use one normative modal in each requirement.
3. State the obligated actor explicitly.
4. Put the trigger or condition before the obligation.
5. Use `MUST`, `MUST NOT`, `SHOULD`, or `MAY` in uppercase for normative meaning.
6. Use `MUST` only for behavior required for correctness, interoperability, safety, or an accepted repository constraint.
7. Make each requirement objectively verifiable.
8. Give requirements stable identifiers when traceability is needed.
9. State measurable limits when repository evidence provides them.
10. Do not use open-ended lists such as `etc.` in normative statements.
11. Do not hide requirements in rationale, examples, headings, or notes.
12. Do not combine independent obligations with `and` or `or`. Split them into separate requirements.
13. Preserve the notation and mandatory sections defined by the relevant Archcore document type.
14. State error behavior and observable recovery behavior when the subject can fail.
15. State path-safety, filesystem-safety, and information-disclosure constraints explicitly when they apply.

Prefer these forms:

- `The <actor> MUST <response>.`
- `WHEN <trigger>, the <actor> MUST <response>.`
- `WHILE <state>, the <actor> MUST <response>.`
- `IF <undesired condition>, THEN the <actor> MUST <response>.`

## Architecture, decisions, and explanatory documents

Apply these rules to ADRs, RFCs, architecture documents, PRDs, plans, research documents, reference documents, and README sections.

1. Do not force imperative or normative phrasing into descriptive content.
2. State the purpose, conclusion, or decision before supporting detail.
3. Separate context from the decision or proposal.
4. Separate mechanism from rationale.
5. Separate benefits from verified outcomes.
6. Identify trade-offs, limitations, compatibility effects, and operational consequences.
7. Label examples as non-normative examples.
8. Use headings that describe the reader's question or task.
9. Keep paragraphs short enough to expose the logical structure.
10. Reference source files with `@path/to/file` instead of reproducing implementation bodies.
11. Distinguish the CLI surface, MCP surface, hook surface, and internal package behavior.
12. State whether behavior is current, deprecated, planned, or unsupported.

## CLI help and errors

For CLI help text:

- Begin with the action that the command performs.
- State required arguments before optional arguments.
- Use the exact command and flag names.
- Put platform-specific differences in separate sections.
- Include one canonical example when it removes ambiguity.
- Do not list unsupported or historical installation methods as current options.

For error messages:

- State what failed.
- State the affected object or input.
- State the next supported action when one exists.
- Do not expose absolute filesystem paths, secrets, tokens, or internal implementation details.
- Do not use blame-oriented language.
- Do not claim that an operation succeeded when only part of it succeeded.

## MCP tools and prompts

When writing MCP tool descriptions, schemas, prompts, and server instructions:

- Name the tool action in the first sentence.
- State preconditions before the action.
- State write boundaries explicitly.
- State path and input validation constraints explicitly.
- State whether an operation is read-only or mutating.
- State the observable result.
- State partial-failure behavior when multiple operations can succeed independently.
- Use the same tool name and argument name everywhere.
- Do not rely on examples to define required behavior.
- Keep one required action in each numbered instruction.

## Agent instructions

When writing instructions for Claude Code, Codex CLI, Cursor, Copilot, Gemini CLI, or another agent:

- Write instructions as direct actions.
- Put routing conditions before the routed action.
- Keep one required action in each numbered instruction.
- Name the tool, file, document type, host, or state explicitly.
- Separate mandatory behavior from rationale.
- State exceptions immediately after the rule they modify.
- Do not rely on an instruction implied only by an example.
- Preserve Archcore workflow and document-type terminology.
- Do not duplicate detailed contracts that can be referenced from one canonical file.

## Language

English is the default language for repository documentation unless the user or existing document requires another language.

For Russian documentation:

- apply the same structural, terminology, evidence, and condition-first rules;
- use explicit actors in requirements and procedures;
- avoid impersonal normative expressions when they hide responsibility;
- do not imitate ASD-STE100 English vocabulary or English grammar;
- preserve BCP 14 keywords when the Archcore document contract requires them.

## Review checklist

Before finalizing technical documentation, silently verify:

- The intended reader and task are clear.
- The purpose or result appears near the beginning.
- Terminology is consistent.
- Identifiers and literal values are unchanged.
- Every normative statement has an explicit actor.
- Every requirement contains one obligation and one modal.
- Every procedural step contains one primary action.
- Conditions appear before dependent actions.
- Required actions are not hidden in notes.
- Qualitative claims have evidence, a measurement, or `[assumption]`.
- Facts, proposals, assumptions, and examples are distinguishable.
- No unsupported behavior, compatibility statement, or guarantee was introduced.
- The text follows the relevant Archcore document type and accepted repository rules.

Revise known violations before returning the text. Do not include the checklist or a writing-quality score unless the user asks for a review report.
