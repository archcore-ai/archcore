---
title: "Move open Waiting on items before deleting a completed plan"
status: draft
---

## Context

A completed plan can still contain work that depends on an owner, such as a release confirmation. Deleting the plan would remove the only current record of that obligation.

## Decision

Closeout uses one confirmation for each open Waiting on item, its owner and its surviving destination together with deletion of the source plan.

## Alternatives Considered

1. Deleting the source immediately would lose an open item if the destination write failed.
2. Keeping every finished plan until external work ends would retain completed plans in the active corpus.

## Consequences

Closeout writes the confirmed moves before deleting the plan. A declined or failed move keeps the source available, as specified in @plugin/plugins/archcore/skills/_shared/tracks/closeout.md.

An outstanding move can delay deletion even when every implementation task has proof. This decision covers the closeout workflow.