---
title: "Acme scenario example"
status: draft
---

## Subject

[SYSTEM REQUIRED] — the system this document illustrates.

Illustrates: clauses [CLAUSES REQUIRED] of the linked spec. Link the spec with a
depends_on relation; name clauses by number here, never by path.

Depended on by: [who relies on the illustration].

## Actors

| Actor | Who they are | What they want |
|---|---|---|
| [ACTOR REQUIRED] | [DESCRIPTION REQUIRED] | [GOAL REQUIRED] |

## Flows

One subsection per actor. An Anchors line cites the code and test files the flow walks.
Every step names the actor as its subject, then the observable response, and carries no modal.

### [ACTOR REQUIRED]

Anchors: @path/to/code, @path/to/test

1. [ACTOR REQUIRED] [does one thing]; the system [shows one observable response].
2. [ACTOR REQUIRED] [does the next thing]; the system [responds].

Extensions:

- [Alternative or failure path: what the actor does and what the system shows.]

## Examples

Background:

Given [context shared by every example, past tense]

### [What is special about this example]

Illustrates: clause [N REQUIRED]

Given [ACTOR REQUIRED] [had done something, past tense]
When [ACTOR REQUIRED] [does one action]
Then [ACTOR REQUIRED] sees [the observable outcome]

| case | input | outcome | notes |
|---|---|---|---|
| [CASE REQUIRED] | [INPUT REQUIRED] | [OUTCOME REQUIRED] | [NOTE] |

## Open Questions

- [What the team does not know yet.]
