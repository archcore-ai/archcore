---
title: "Add a Document Type to the Engine"
status: draft
tags:
  - "component:cli"
  - "document-types"
  - "golang"
  - "mcp"
---

## What

Add one or more document types to the CLI so that `create_document` generates them, the scan and the categories recognize them, the post-write precision check measures them, the advisory engines rank them, and every public inventory counts them. The result is a green suite, a clean linter, and a working tree the release process can tag.

Applied twice: the research vocabulary (`research`, `evidence`, v0.8.3) and the actor-subject vocabulary (`scenario`, `journey`). Both runs followed the same shape; the pitfalls below are the places the second run had to discover again.

## When to Use

Use when:

- An accepted or draft RFC in the `archcore` global source adds a type to the shared vocabulary
- A local plan under `document-types/` names the type as a `creates` capability

Do NOT use when:

- The change alters a template of an existing type only: edit the generator and its test directly
- The change adds a relation value: follow phase 2 of the research-vocabulary plan of step 1 instead

## Steps

1. Read the two prior plans, `research-and-evidence-vocabulary.plan.md` and `scenario-and-journey-vocabulary.plan.md`, from git history: `git show 6872822c^:.archcore/document-types/<name>`.
2. Load every document tagged `code-quality` before the first Go edit.
3. Add the `TypeXxx` constant, the `categoryMap` row, and the `ValidTypes` entry in @cli/templates/templates.go.
4. Write `generateXxxTemplate` with visible placeholders and wire it into `GenerateTemplate`.
5. Add `RequiredSections`, `ProseProfiles`, and any `StepSections` or `ForeignSections` rows in @cli/templates/precision.go.
6. Add a body cap row in `MaxBodyLines` when the type carries one.
7. Add a per-type finding function in @cli/internal/advisory/precision.go only for checks the shared tables cannot express.
8. Decide the injection rank in @cli/internal/advisory/code_alignment.go; leave vision types out.
9. Extend the type lines in @cli/internal/mcp/tools/create_document.go.
10. If the type needs a selection or relation hint, extend the server instructions in @cli/internal/mcp/server.go within the 2,048-character cap.
11. Add the type to `corpusTypes` in @cli/internal/testsupport/corpus.go on the correct side of the allowlist.
12. Add template, precision, alignment, search-ranking, cascade, and restatement tests beside each change.
13. Add a lifecycle test in @cli/internal/mcp/integration/ on the pattern of @cli/internal/mcp/integration/research_spec_test.go.
14. Update the counts and tables in @cli/README.md, the categories doc, the building doc, the free-form rule, and the advisory doc.
15. Search `.archcore/` for the old type count and for the old injection list; fix every hit.
16. Run `go test ./...`, `golangci-lint run ./...`, and `go build -o archcore .`.
17. Remove one new registry entry, confirm the tests fail, and restore it by editing, never by `git checkout`.

## Example

The actor-subject run: @cli/templates/templates.go (`TypeScenario`, `TypeJourney`), @cli/templates/precision.go (`SectionActors`, `ObservationSections`, `ActorStepSections`, `MaxBodyLines`), @cli/internal/advisory/precision.go (`actorSubjectFindings`), @cli/internal/advisory/precision_actor_subject_test.go, @cli/internal/mcp/integration/actor_subject_spec_test.go.

## Things to Watch Out For

- `TestValidTypes_Completeness` and `TestProseProfiles_Completeness` fail when one table gains the type and another does not; add all three rows together.
- `TestPrecisionFindings_GeneratedTemplatesAreClean` runs the checker over the new template; a modal in a step placeholder, a vagueness word, or a missing Anchors line fails it.
- `TestSectionTables_MatchTemplates` needs at least one numbered item under every `StepSections` heading; an unnumbered form such as Given/When/Then needs its own collector.
- Section matching is a prefix match on the heading text, so `Examples` in a new type collides with the `Examples` heading of `rule` and `doc`; scope a `ForeignSections` row to the types whose templates never emit that heading.
- A type absent from `alignmentTypePriority` is never injected; the corpus helper and the advisory doc both state the allowlist and go stale silently.
- The type count appears in the README three times, in the free-form rule, in the categories doc, and in older ideas; a content search for the old number finds them.
- An older binary skips files of an unknown type in the scan and reports them in `status`; state that in the spec's Failure Behavior and in the release notes.
- The plugin gates the new names on a CLI version probe; record the version that ships the type in that probe.
- `git checkout <file>` discards uncommitted edits to that file; restore an injected fault by editing.
