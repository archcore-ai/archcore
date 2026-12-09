---
title: "Acme rule example"
status: draft
---

## Description

Brief description of what this rule covers and why it exists.

## Rule

State each rule as one numbered clause carrying one BCP 14 modal (MUST /
MUST NOT / SHOULD / MAY, uppercase), one named actor, and the scope it governs —
a path, a glob, or a named situation. Keep a clause at or under 25 words: past
that it usually carries a second obligation. Put the trigger before the response.

1. The [actor] MUST [response]. Applies to `path/glob`.
2. WHEN [trigger], the [actor] MUST [response]. Applies to `path/glob`.
3. IF [undesired condition], THEN the [actor] MUST [response]. Applies to [named situation].

## Rationale

Why this rule exists and what problems it prevents.

## Examples

### Good

```
// Example of correct usage
```

```
// Another example of correct usage
```

### Bad

```
// Example of incorrect usage
```

```
// Another example of incorrect usage
```

## Exceptions

- Exception 1: When this rule does not apply
- Exception 2: When this rule does not apply

## Enforcement

Name the check that catches a violation, or state that none exists:

- `lint-rule-or-ci-step` — what it catches and where it runs.
- `manual review` — for the part no automated check covers.
