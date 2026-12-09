---
title: "Acme adr example"
status: draft
---

## Context

State the trigger in 2 to 4 sentences: the situation now, the constraint or
measurement that turns it into a problem, and what breaks if nothing changes.
Cite the evidence — @path/to/file, a metric, a commit, an external authority —
or mark the claim [assumption] when the decision runs ahead of the code.

Prose only in this section. A bullet list drops the connective tissue between
those sentences, and that tissue is what makes the decision follow from them.

## Decision

State the decision that was made.

### Rationale

Explain why this decision was chosen over alternatives:

- Key factors that influenced the decision
- Trade-offs that were considered
- Assumptions that were made

## Alternatives Considered

One numbered item per alternative, each naming what ruled it out. The reason is
the part a later reader cannot reconstruct, and an alternative recorded without
one reads as a preference rather than a choice.

1. [Alternative] — rejected because [the measurement or constraint that ruled it out].
2. [Alternative] — rejected because [the measurement or constraint that ruled it out].

## Consequences

### Positive

- Benefit 1: Description
- Benefit 2: Description
- Benefit 3: Description

### Negative

- Trade-off 1: Description and mitigation
- Trade-off 2: Description and mitigation

### Risks

- Risk 1: Description and mitigation strategy
- Risk 2: Description and mitigation strategy

## Implementation Notes

Key implementation considerations:

- Migration path (if applicable)
- Dependencies affected
- Timeline considerations
