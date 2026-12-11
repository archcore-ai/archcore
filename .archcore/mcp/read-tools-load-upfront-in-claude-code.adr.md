---
title: "search_documents and get_document Ask Claude Code to Load Their Schemas Upfront"
status: accepted
tags:
  - "component:cli"
  - "mcp"
---

## Context

Claude Code defers MCP tool schemas behind tool search. The agent spends one extra turn to load a schema before the first Archcore read.

Measured in a bench of 60 question pairs: the first read took 3 turns without the key and 2 turns with it, in 60 of 60 pairs. The cache-aware cost changed by −$0.0010 (95% CI −0.0044 to +0.0024) on standard questions and by −$0.0101 on paraphrased questions.

## Decision

The `archcore mcp` server sets `_meta["anthropic/alwaysLoad"] = true` on `search_documents` and `get_document` only. The option is `alwaysLoad()` in @cli/internal/mcp/tools/common.go. The other tools carry no `_meta`.

## Alternatives

- Server-level `alwaysLoad` in the host MCP config. Rejected: it loads all 11 tools, including `create_document` (more than 3,600 description units); host startup waits on the server; it covers only plugin installs.
- Status quo. Rejected: one extra turn on every first read.

## Consequences

- About 6.1 KB of schemas sit in every Claude Code prompt that has the archcore server, also when the session makes no archcore call. [assumption: the cost in sessions without an archcore call was not measured]
- Code Mode can ignore the key (anthropics/claude-code#112925).
- A user setting `alwaysLoad: false` overrides the key.
- A host that does not read `_meta` keeps today's behavior. `_meta` is an optional MCP field.

Supersede this decision when Claude Code changes the key semantics, or when a measurement of sessions without archcore calls shows a net loss.
