#!/usr/bin/env bats
# Structure tests: guard the /archcore:init contract (magic-first-day-init).
#
# Init is an LLM-executed prompt, so its runtime output cannot be asserted here.
# These tests guard the *structural* invariants that the adversarial review of
# the SKILL.md rewrite identified as the real failure modes: dangling catalog
# references, the detect-config security boundary, idempotency-tag drift between
# SKILL.md and the catalogs, and stale pre-rewrite step numbers.

setup() {
  load '../helpers/common'
  common_setup
  SKILL="$PLUGIN_ROOT/skills/init/SKILL.md"
  LIB="$PLUGIN_ROOT/skills/init/lib"
  GROUNDING="$PLUGIN_ROOT/skills/_shared/grounding"
  SHARED="$PLUGIN_ROOT/skills/_shared"
  TRACK="$SHARED/tracks/import.md"
  # The skill is SKILL.md plus its flow files (skill-file-structure.rule item 10).
  # Content assertions read the concatenation, so moving a passage between the
  # skill file and a flow file does not fail a test; INIT never replaces SKILL
  # where the frontmatter or a SKILL.md-only contract is the subject.
  INIT="$BATS_TEST_TMPDIR/init-all.md"
  cat "$SKILL" "$LIB"/*.md > "$INIT"
}

@test "init SKILL.md references resolve to existing catalog files" {
  local missing="" ref base
  for ref in $(grep -ohE '(skills/)?(_shared/grounding|_shared/tracks|lib|_shared)/[a-z0-9-]+\.md' "$SKILL" "$LIB"/*.md "$TRACK" | sort -u); do
    base=$(basename "$ref")
    case "$ref" in
      *_shared/grounding/*) [ -f "$GROUNDING/$base" ] || missing="$missing $ref" ;;
      *_shared/tracks/*)    [ -f "$SHARED/tracks/$base" ] || missing="$missing $ref" ;;
      *_shared/*)           [ -f "$SHARED/$base" ]    || missing="$missing $ref" ;;
      *lib/*)               [ -f "$LIB/$base" ]       || missing="$missing $ref" ;;
    esac
  done
  [ -z "$missing" ] || fail "init skill files reference missing files:$missing"
}

@test "init foundation catalogs and rule-contract exist" {
  local f
  for f in detect-data-model detect-integrations detect-config detect-surface; do
    [ -f "$GROUNDING/$f.md" ] || fail "missing _shared/grounding/$f.md"
  done
  [ -f "$LIB/compose-overview.md" ] || fail "missing lib/compose-overview.md"
  [ -f "$SHARED/rule-contract.md" ] || fail "missing _shared/rule-contract.md"
}

@test "detect-config enforces the never-emit-values security boundary" {
  # Anchor to the bolded **SECURITY — …** line itself: a file-wide case-insensitive
  # grep is also satisfied by the unrelated 'Read names, never values.' step, so it
  # cannot notice the security sentence being reworded or dropped.
  grep -qE '^\*\*SECURITY[^*]*NAMES AND PURPOSE ONLY, NEVER VALUES[^*]*\*\*' \
    "$GROUNDING/detect-config.md" \
    || fail "detect-config.md must carry the bolded '**SECURITY — EMIT NAMES AND PURPOSE ONLY, NEVER VALUES.**' rule on its security line"
}

@test "init Tier-1 catalogs emit the tags init idempotency keys on" {
  grep -q "data-model"            "$GROUNDING/detect-data-model.md"   || fail "detect-data-model missing 'data-model' tag"
  grep -q "integrations"          "$GROUNDING/detect-integrations.md" || fail "detect-integrations missing 'integrations' tag"
  grep -q "'config'"              "$GROUNDING/detect-config.md"       || fail "detect-config missing 'config' tag"
  grep -q "entry-points"          "$GROUNDING/detect-entry-points.md" || fail "detect-entry-points missing 'entry-points' tag"
  grep -q "'surface'"             "$GROUNDING/detect-surface.md"      || fail "detect-surface missing 'surface' tag"
  grep -q "top-level-map"         "$GROUNDING/detect-domains.md"      || fail "detect-domains missing 'top-level-map' tag"
  grep -q "architecture-overview" "$LIB/compose-overview.md"    || fail "compose-overview missing 'architecture-overview' tag"
}

@test "every Tier-1 detection catalog defines an ## Output section" {
  local f
  for f in detect-stack extract-run-instructions detect-entry-points detect-domains \
           detect-data-model detect-integrations detect-config detect-surface; do
    # Anchored to the exact heading word: an unanchored '^## Output' prefix is
    # also satisfied by a drifted '## Outputs'. A parenthetical suffix after
    # whitespace stays legal (detect-domains: '## Output (top-level map doc, …)').
    grep -qE '^## Output([[:space:]].*)?$' "$GROUNDING/$f.md" || fail "_shared/grounding/$f.md missing an ## Output section (exact heading word 'Output')"
  done
}

@test "init has no stale pre-rewrite step references" {
  run grep -rn "Step 8" "$PLUGIN_ROOT/skills/init/" "$GROUNDING"
  [ "$status" -ne 0 ] || fail "init still references removed 'Step 8': $output"
}

@test "init SKILL.md documents the phased single-confirm flow" {
  grep -q "Phase A — DETECT"    "$INIT" || fail "missing Phase A (DETECT)"
  grep -q "Phase E — CREATE"    "$INIT" || fail "missing Phase E (CREATE)"
  grep -qi "confirm / cancel\|confirm / edit / cancel\|confirm" "$INIT" || fail "missing confirm gate"
}

@test "init SKILL.md states the pre-confirm write-gate invariant" {
  grep -q "Nothing is written before" "$INIT" \
    || fail "init must state the no-writes-before-confirm gate"
}

@test "init SKILL.md still calls init_project as pre-gate infrastructure" {
  grep -q "mcp__archcore__init_project" "$INIT" \
    || fail "init must call init_project"
}

@test "rule-contract defines the mandatory rule body sections" {
  local f="$SHARED/rule-contract.md"
  grep -qi "RFC 2119"   "$f" || fail "rule-contract must require RFC 2119 statements"
  grep -qi "Enforcement" "$f" || fail "rule-contract must require an Enforcement section"
}

# Universality guard: each generalized detection catalog must LEAD with a
# high-level concept + a universal evidence method, and explicitly mark its
# concrete lists as non-exhaustive with the positive-evidence guardrail — so a
# future edit can't silently revert it to a closed allowlist that fails on
# unfamiliar/niche stacks (per magic-first-day-init universality redesign).
@test "generalized detect-* catalogs lead high-level and mark lists non-exhaustive" {
  local missing="" f base
  for base in detect-stack detect-modules detect-domains detect-scale \
              detect-entry-points detect-data-model detect-integrations \
              detect-config detect-surface detect-hotspots detect-cross-cutting \
              extract-run-instructions; do
    f="$GROUNDING/$base.md"
    grep -q "How to find it"   "$f" || missing="$missing $base:no-method"
    grep -q "non-exhaustive"   "$f" || missing="$missing $base:no-nonexhaustive"
    grep -q "positive evidence" "$f" || missing="$missing $base:no-guardrail"
  done
  [ -z "$missing" ] || fail "generalization regressed:$missing"
}

# Discovery guards (skills/init/lib/sources.md): the catalog must define all
# five levels and the four verdicts, and the skill must name the modular Cursor
# directory so discovery does not stop at the root filenames (the emphasis-bias
# failure that once left .cursor/rules/*.mdc unread).
@test "sources.md defines five discovery levels and four triage verdicts" {
  local l v
  for l in L1 L2 L3 L4 L5; do
    grep -qE "^### $l — " "$LIB/sources.md" || fail "sources.md must define level $l"
  done
  for v in convert mine reference skip; do
    grep -qF "| \`$v\` |" "$LIB/sources.md" || fail "sources.md must define the verdict '$v'"
  done
}

@test "init names modular .cursor/rules among the agent-instruction sources" {
  grep -q "cursor/rules" "$SKILL" \
    || fail "SKILL.md must name .cursor/rules, not only CLAUDE.md/AGENTS.md"
  grep -q "cursor/rules" "$LIB/sources.md" \
    || fail "sources.md must list .cursor/rules at L1"
}

@test "git history never stands alone as the source of a rule" {
  grep -qF "L5 is never the only source of a target \`rule\`" "$LIB/sources.md" \
    || fail "sources.md must keep the L5 limit on rules"
  grep -qi "shallow" "$LIB/sources.md" || fail "sources.md must turn L5 off on a shallow clone"
}

# Depth-axis guards: init exposes a synthesis-budget axis (light opt-down / standard
# default / deep opt-up) orthogonal to scale, and the universality invariant that a
# depth is a budget ceiling — never a quota the model pads to hit — must survive edits.
@test "init documents the depth toggle with standard as the default" {
  grep -qF 'depth:light|standard|deep' "$INIT" \
    || fail "init must document the depth: preview toggle"
  grep -qF 'default `standard`' "$INIT" \
    || fail "SKILL.md must state standard as the default depth (light is the opt-down)"
  grep -qi "opt-down" "$INIT" \
    || fail "SKILL.md must frame light as the explicit opt-down tier"
}

@test "init SKILL.md states the depth ceiling-not-quota universality invariant" {
  grep -qiE "ceiling, never a quota|ceiling, not.*quota|never pad" "$INIT" \
    || fail "SKILL.md must state that a depth is a budget ceiling, never a quota to pad"
}

# Import-rebalance renamed the extract-mode target dirs (Route 1 → conventions/,
# Routes 2/3 → imported/). Guard against a stale reference to the old imports/* scheme
# creeping back — the taxonomy has no imports/rules|docs|decisions bucket anymore.
@test "init lib/ has no stale pre-rebalance import directories" {
  run grep -rn "imports/rules\|imports/docs\|imports/decisions" "$LIB" "$GROUNDING"
  [ "$status" -ne 0 ] || fail "init lib/ or grounding/ still references pre-rebalance imports/* directories: $output"
}

# Cross-file budget guard: SKILL.md's Depth axis table and detect-hotspots.md's
# "Spec budget by coverage rate" section must agree on the per-depth rate and floor.
# The spec budget is a share of the ranked pool with NO absolute maximum — a constant
# ceiling is exactly what kept a 773-module repo at 24 specs (magic-first-day-init.adr).
@test "SKILL.md and detect-hotspots.md agree on the per-depth coverage rates" {
  local hotspots="$GROUNDING/detect-hotspots.md"
  # detect-hotspots.md owns the formula and the numeric rate/floor table.
  grep -qF 'budget = max(floor(depth), round(rate(depth) × pool_size))' "$hotspots" \
    || fail "detect-hotspots.md must carry the budget formula"
  grep -qE '^\| `light` \(opt-down\) \| 0\.10 \| 3 \|'      "$hotspots" || fail "detect-hotspots.md missing light rate/floor (0.10 / 3)"
  grep -qE '^\| `standard` \(default\) \| 0\.25 \| 4 \|'    "$hotspots" || fail "detect-hotspots.md missing standard rate/floor (0.25 / 4)"
  grep -qE '^\| `deep` \(opt-up\) \| 0\.60 \| 6 \|'         "$hotspots" || fail "detect-hotspots.md missing deep rate/floor (0.60 / 6)"
  # SKILL.md restates the same three tiers as percentages + floors.
  grep -qF '10% of the ranked pool, floor 3' "$INIT" || fail "SKILL.md Depth axis missing light tier (10%, floor 3)"
  grep -qF '25% of the ranked pool, floor 4' "$INIT" || fail "SKILL.md Depth axis missing standard tier (25%, floor 4)"
  grep -qF '60% of the ranked pool, floor 6' "$INIT" || fail "SKILL.md Depth axis missing deep tier (60%, floor 6)"
}

# The whole point of the redesign: no constant ceiling may creep back in.
@test "the spec budget carries no absolute maximum" {
  grep -qi "no absolute maximum" "$GROUNDING/detect-hotspots.md" \
    || fail "detect-hotspots.md must state that the budget has no absolute maximum"
  grep -qi "no absolute maximum" "$INIT" \
    || fail "SKILL.md must state that the spec budget has no absolute maximum"
  local stale
  stale=$(grep -nE 'cap (12|24|40)|min (6|10|14),' "$INIT" "$GROUNDING/detect-hotspots.md" || true)
  [ -z "$stale" ] \
    || fail "stale clamp constants from the superseded per-domain cap survive: $stale"
}

@test "init Phase A collects the whole eligible hotspot pool, not a per-depth slice" {
  grep -q "whole eligible ranked pool" "$INIT" \
    || fail "SKILL.md Step A.3 must collect signal data for the whole eligible pool — pool_size feeds every depth's budget"
  grep -q "whole eligible pool" "$GROUNDING/detect-hotspots.md" \
    || fail "detect-hotspots.md must state that Detect collects the whole eligible pool"
}

# Depth/breadth re-balance guards (foundation-thinness fix): cross-cutting runs at EVERY
# depth (not standard/deep only); the large-mode spec budget scales per selected domain;
# the preview surfaces coverage; flagship hotspots get a raised cap or decomposition; and
# init-synthesized specs are drafts.
@test "cross-cutting synthesis runs at every depth, not standard/deep only" {
  grep -qF 'at **every**' "$GROUNDING/detect-cross-cutting.md" \
    || fail "detect-cross-cutting.md must state the scan runs at every --depth"
  grep -qi "every depth" "$INIT" \
    || fail "SKILL.md must state cross-cutting runs at every depth"
}

# The domain dialog allocates the budget; it no longer sizes it (the pool does).
# What must survive: no domain the user named ends the run with zero specs.
@test "large-mode allocation floors every selected domain at one spec" {
  grep -qi "per-selected-domain floor" "$GROUNDING/detect-hotspots.md" \
    || fail "detect-hotspots.md must define the per-selected-domain floor"
  local f
  for f in "$INIT" "$GROUNDING/detect-hotspots.md"; do
    grep -qF "floor of ≥ 1 spec" "$f" \
      || fail "$(basename "$f") must guarantee a floor of >= 1 spec per selected domain"
  done
}

@test "init preview surfaces a coverage line" {
  grep -q "Coverage:" "$INIT" \
    || fail "SKILL.md Phase C must include a Coverage line"
  grep -q "load-bearing modules" "$INIT" \
    || fail "SKILL.md Coverage line must report load-bearing module count"
}

@test "flagship hotspots get a raised cap or decomposition" {
  grep -q "Flagship specs" "$GROUNDING/detect-hotspots.md" \
    || fail "detect-hotspots.md must define the flagship (size/churn-gated) treatment"
  grep -qi "flagship" "$SHARED/spec-contract.md" \
    || fail "spec-contract.md must define the flagship body cap"
}

@test "init-synthesized hotspot specs are created as drafts" {
  grep -qiE "status.{0,3}draft" "$SHARED/spec-contract.md" \
    || fail "spec-contract.md must state init-synthesized specs are status: draft"
  grep -q "status='draft'" "$INIT" \
    || fail "SKILL.md Phase E must create hotspot specs with status='draft'"
}

# Host-wiring parity guards (CLI >= v0.6.1 moved the claude-code nudge from the owned
# .claude/rules/archcore.md to CLAUDE.md + AGENTS.md managed blocks).
# The preview/closing file lists and the version gate must move
# in lockstep — a stale path or gate value re-opens the preview/reality mismatch where
# the skill promises one layout and the CLI writes another.
@test "init host wiring names CLAUDE.md + AGENTS.md for claude-code, never the legacy rules file" {
  run grep -rn "\.claude/rules/archcore\.md" "$PLUGIN_ROOT/skills/init/" "$GROUNDING"
  [ "$status" -ne 0 ] || fail "init still references the legacy .claude/rules/archcore.md: $output"
  grep -qE 'claude-code → .*CLAUDE\.md.*AGENTS\.md' "$INIT" \
    || fail "SKILL.md per-host list must name CLAUDE.md + AGENTS.md for claude-code"
}

@test "init protects existing configs when the active installer predates the CLI update" {
  grep -Fq 'OpenCode JSONC, existing Codex TOML server definitions and modified legacy Claude rules' "$INIT"
  grep -Fq 'Never use a fallback for a skipped host' "$INIT"
  grep -Fq 'Omit `all_detected=true` even on `hosts: all`' "$INIT"
}

# Copilot host parity (copilot-adapter-design.adr). bin/detect-host cannot detect
# Copilot — the CLI exports no marker into agent shell commands — so a Copilot
# session ALWAYS falls through to the AskUserQuestion branch. If that question
# offers only the three detectable hosts, a Copilot user is stuck with no correct
# answer and init picks the wrong agent id. The ask-fallback is therefore the only
# thing that makes init usable on this host, and it must not silently regress.
@test "init host wiring names all three files copilot needs, and calls them non-optional" {
  # The claude-code row above is pinned by name; this is its copilot twin, and
  # without it the row can be trimmed to any subset and nothing notices.
  #
  # The three are not interchangeable. The plugin ships no MCP for Copilot
  # (copilot-mcp-architecture.adr), so .mcp.json is the ONLY thing that gives
  # that host document tools — a session missing it has skills and hooks and no
  # way to read or write a document, which looks like a broken plugin rather
  # than missing wiring. The `archcore init --agent copilot` writes exactly
  # these three (internal/agents/copilot.go, internal/wiring/hooks_agents.go),
  # so a drift here is the skill promising a layout the CLI does not produce.
  grep -qE 'copilot → .*\.mcp\.json.*\.github/hooks/archcore\.json.*AGENTS\.md' "$INIT" \
    || fail "SKILL.md per-host list must name .mcp.json + .github/hooks/archcore.json + AGENTS.md for copilot"
  grep -q 'Host wiring line is never optional' "$INIT" \
    || fail "SKILL.md must state that host wiring is not optional on copilot — no wiring means no document tools at all"
}

@test "init host question offers Copilot, which detect-host can never return" {
  grep -qi "GitHub Copilot CLI" "$INIT" \
    || fail "SKILL.md Step -1 must offer GitHub Copilot CLI in the host AskUserQuestion — detect-host cannot return it"
  grep -qF '`copilot`' "$INIT" \
    || fail "SKILL.md must map the Copilot answer to the 'copilot' agent id"
  grep -q '__UNKNOWN__' "$INIT" \
    || fail "SKILL.md must keep the __UNKNOWN__ fallback the Copilot path depends on"
}

# The Codex desktop app carries no host id of its own: it shares one binary,
# one ~/.codex/config.toml and one plugin install with the CLI. A question that
# offers only "Codex CLI" leaves a desktop user with no matching option, which
# is how a real session ended up improvising a host id (codex-adapter.spec
# item 10).
@test "init host question names the Codex desktop app, mapped to codex-cli" {
  grep -qi 'Codex (CLI or desktop app)' "$INIT" \
    || fail "SKILL.md Step -1 must offer a Codex option that names the desktop app"
  grep -qF '`codex-cli`' "$INIT" \
    || fail "SKILL.md must map the Codex answer to the 'codex-cli' agent id"
  grep -qi 'no `codex-desktop`' "$INIT" \
    || fail "SKILL.md must state that no codex-desktop agent id exists"
}

@test "init tells a codex user which consents the wiring waits on" {
  # Writing .codex/config.toml and .codex/hooks.json changes nothing until the
  # user trusts the project and approves the hooks; codex exec skips untrusted
  # hooks without saying why (developers.openai.com/codex/hooks).
  #
  # Both anchors are phrases unique to the codex paragraph. A bare `/hooks`
  # grep passed with that paragraph deleted, because `.github/hooks/…` in the
  # copilot line matches it — the assertion tested nothing.
  grep -qi 'MUST name the two consents' "$INIT" \
    || fail "SKILL.md closing message must carry the codex two-consents instruction"
  grep -qi 'trust this project' "$INIT" \
    || fail "SKILL.md closing message must name project trust as a codex prerequisite"
  grep -qi 'reviews and trusts it under' "$INIT" \
    || fail "SKILL.md closing message must name the /hooks approval as a codex prerequisite"
}

@test "init tells a copilot user to restart the session after wiring" {
  # Wiring writes .mcp.json, which Copilot reads only at session start — so the
  # session that just wired the repo still has no document tools. Told nothing,
  # the user reads a green wiring report followed by an agent that cannot touch
  # a single document as a broken plugin rather than a pending restart. No other
  # host has this gap: their tools come from the plugin's own MCP server.
  grep -qi 'restart the Copilot session' "$INIT" \
    || fail "SKILL.md closing message must tell a copilot user to restart the session after wiring"
  # Same instruction, other channel. If session-start ever drops it, the two
  # voices have diverged and this test says which one moved.
  grep -qi 'restart the session' "$PLUGIN_ROOT/bin/session-start" \
    || fail "bin/session-start no longer tells copilot users to restart — SKILL.md is now the only voice saying so"
}

@test "init verifies copilot wiring landed instead of trusting the cascade" {
  # A wiring failure is a convenience loss everywhere else and a total loss of
  # document tools here, discovered one session later. The skill therefore reads
  # the artifact back rather than believing an exit code.
  grep -qi 'verify the result instead of assuming' "$INIT" \
    || fail "SKILL.md Phase E must require reading copilot wiring back from disk"
  grep -qF '<root>/.mcp.json' "$INIT" \
    || fail "SKILL.md must name the artifact the copilot check reads (<root>/.mcp.json)"
}

# The four hosts detect-host CAN return must stay in lockstep between the script's
# contract and the skill's prose — a token added to one and not the other silently
# routes a real session into the ask-fallback (or worse, an unmapped id).
@test "init SKILL.md and bin/detect-host agree on the emitted token set" {
  local tok
  for tok in claude-code cursor codex-cli opencode __UNKNOWN__; do
    grep -qF "$tok" "$PLUGIN_ROOT/bin/detect-host" \
      || fail "bin/detect-host no longer emits '$tok' — SKILL.md Step -1 still documents it"
    grep -qF "$tok" "$INIT" \
      || fail "SKILL.md Step -1 must document the '$tok' token bin/detect-host emits"
  done
  grep -q 'echo "copilot"' "$PLUGIN_ROOT/bin/detect-host" \
    && fail "bin/detect-host now emits 'copilot' — update SKILL.md Step -1 and drop the ask-fallback note"
  return 0
}

@test "init version gate pins CLI >= 0.7.0 with no stale gate references" {
  # v0.7.0 is the release that moved the hook policy into the CLI: the
  # pre/post-tool-use leaves the launchers delegate to, the ranked SessionStart
  # recap, and hooks-install wiring for all three events. An older CLI has
  # none of those leaves, so both the launchers (bin/pre-tool-use,
  # bin/post-tool-use) and the init host-wiring gate pin 0.7.0.
  grep -qF 'cli-gte" 0.7.0' "$INIT" \
    || fail "SKILL.md must gate host wiring on cli-gte 0.7.0"
  run grep -n "cli-gte\" 0\.6\.[0-9]\b\|cli-gte 0\.6\.[0-9]\b" "$INIT"
  [ "$status" -ne 0 ] || fail "SKILL.md still calls the gate with a stale version: $output"
  run grep -n "CLI < v0\.6\.[0-9]\b\|older than v0\.6\.[0-9]\b" "$INIT"
  [ "$status" -ne 0 ] || fail "SKILL.md still names a stale gate version to the user: $output"
}

@test "import flow strips the archcore managed block, never re-importing its own nudge" {
  grep -qF "archcore:start" "$GROUNDING/convert-routing.md" \
    || fail "convert-routing.md must strip the archcore managed block before extraction"
  grep -qF "archcore:start" "$LIB/sources.md" \
    || fail "sources.md must exclude managed-block-only files from the source list"
}

@test "SKILL.md and host-wiring-parity.adr.md agree on the CLI wiring gate version" {
  # Derived from the skill rather than hardcoded twice: the next bump then
  # touches one literal, and this test still catches the ADR falling behind.
  # The accepted host-wiring-parity ADR pins the current gate.
  local gate
  gate=$(grep -o 'cli-gte" [0-9]\+\.[0-9]\+\.[0-9]\+' "$INIT" | head -1 | awk '{print $2}')
  [ -n "$gate" ] || fail "SKILL.md has no cli-gte call to read the gate version from"
  grep -qF "v$gate" "$WORKSPACE_ROOT/.archcore/plugin/host-wiring-parity.adr.md" \
    || fail "host-wiring-parity.adr.md must pin the same v$gate wiring gate (SKILL.md says $gate)"
}

@test "init Step A.4 sizes CLAUDE.md/AGENTS.md only after stripping the managed block" {
  grep -qF "after stripping any archcore managed block" "$INIT" \
    || fail "SKILL.md Step A.4 must require stripping the managed block before sizing CLAUDE.md/AGENTS.md — a raw byte-size probe re-admits managed-block-only files as import candidates"
}

@test "init description names the managed block and no lib file drifts to a synonym" {
  grep -qE '^description: .*CLAUDE\.md/AGENTS\.md managed block' "$SKILL" \
    || fail "SKILL.md frontmatter description must name the CLAUDE.md/AGENTS.md managed block as a host-wiring output"
  run grep -rn "usage nudge" "$PLUGIN_ROOT/skills/init/" "$GROUNDING"
  [ "$status" -ne 0 ] || fail "init skill re-introduced the 'usage nudge' synonym (canonical terms: 'managed block' / 'usage hint'): $output"
}

# --- init rework (init-import-mode.adr) ---------------------------------------

@test "init skill files stay inside the skill-file-structure line maxima" {
  local n f
  n=$(wc -l < "$SKILL"); [ "$n" -le 300 ] || fail "init/SKILL.md has $n lines (max 300)"
  for f in "$LIB"/*.md; do
    n=$(wc -l < "$f"); [ "$n" -le 200 ] || fail "init/lib/$(basename "$f") has $n lines (max 200)"
  done
}

@test "init SKILL.md carries the five mandatory sections" {
  local h
  for h in '# /archcore:init' '## When to use' '## Routing table' '## Execution' '## Result'; do
    grep -qxF "$h" "$SKILL" || fail "init/SKILL.md lacks the section '$h'"
  done
}

@test "the retired link-and-copy import assets are gone" {
  [ ! -e "$LIB/agent-files.md" ] || fail "init/lib/agent-files.md must be removed"
  [ ! -e "$GROUNDING/extract-routing.md" ] || fail "_shared/grounding/extract-routing.md must be removed"
  run grep -rn "agent-files\.md\|extract-routing\.md" "$PLUGIN_ROOT/skills"
  [ "$status" -ne 0 ] || fail "a shipped skill file still names a removed asset: $output"
}

@test "no init asset instructs an import mark" {
  # The prohibition sentences themselves name the marks, so the guard looks for
  # the old *instructions*: the pointer-line format, the prefixed filename, the
  # imported/ target directory, the umbrella document, and the has_imports flag.
  run grep -rnE 'Imported from `|filename=.?imported-|`imported/`.{0,40}(Directory|directory:)|Directory: `imported/`|[Uu]mbrella `doc`|has_imports' \
    "$PLUGIN_ROOT/skills/init" "$GROUNDING" "$TRACK"
  [ "$status" -ne 0 ] || fail "an init asset still instructs an import mark: $output"
  grep -qF 'no `imported` tag, no `source:` tag, no pointer line' "$GROUNDING/convert-routing.md" \
    || fail "convert-routing.md must state the no-import-mark rule"
}

@test "the import track defines its eight gates in order" {
  local got
  got=$(grep -E '^### gate: ' "$TRACK" | sed 's/^### gate: //' | tr '\n' ' ')
  [ "$got" = "import.assess import.discover import.triage import.plan import.convert import.verify import.retire import.discharge " ] \
    || fail "import track gates are: $got"
}

@test "the import plan tag is one literal across the skill and the track" {
  grep -qF "import-plan" "$SKILL" || fail "SKILL.md must name the import-plan tag"
  grep -qF "tags=['import-plan']" "$TRACK" || fail "the track must create the plan with the import-plan tag"
}

@test "retire edits agent-instruction files only and keeps the managed block" {
  grep -qF 'no file outside level L1 was edited' "$TRACK" || fail "retire must be limited to L1"
  grep -qF 'every archcore managed block is unchanged' "$TRACK" || fail "retire must keep the managed block"
}

@test "a plain init keeps one confirm while import confirms per wave" {
  grep -qF 'One preview, one confirm.' "$SKILL" || fail "SKILL.md must keep one preview and one confirm for the seed"
  grep -qF 'One confirm per wave when the plan grew' "$SKILL" || fail "SKILL.md must state the per-wave confirm for import"
  grep -qF 'No `proposed` row was converted' "$TRACK" || grep -qF 'no `proposed` row was converted' "$TRACK" \
    || fail "the track must hold proposed rows until the checkpoint confirm"
}

@test "the coverage set is labeled an estimate wherever the preview shows it" {
  grep -qi 'estimate' "$LIB/seed-detect.md" || fail "seed-detect.md must label the coverage set an estimate"
  grep -qF 'Covered by authored sources (estimate)' "$LIB/seed-compose.md" || fail "the preview must carry the estimate label"
}

@test "the no-source outcome is defined once and every entry routes to it" {
  grep -qF '## No authored source' "$LIB/sources.md" || fail "sources.md must define the no-source outcome"
  grep -qF '`none` when `targets_est` is 0' "$LIB/sources.md" || fail "tier must be none at zero targets"
  grep -qF '**no-source**' "$SKILL" || fail "SKILL.md must route import with no source to no-source"
  grep -qF 'MUST NOT fall back to the code seed' "$SKILL" || fail "import must not fall back to the code seed"
  grep -qF 'prints the no-source report' "$TRACK" || fail "import.assess must exit to the no-source report"
  grep -qF 'No authored source' "$LIB/seed-compose.md" || fail "the seed preview must cover the no-source case"
}

@test "the no-source route row precedes the import row, because the first match wins" {
  nosrc=$(grep -nF '→ **no-source**' "$SKILL" | head -1 | cut -d: -f1)
  imp=$(grep -nF '→ **import**' "$SKILL" | head -1 | cut -d: -f1)
  [ -n "$nosrc" ] && [ -n "$imp" ] && [ "$nosrc" -lt "$imp" ] || fail "no-source row must come before the import row"
}

@test "the deeper-level presence probe feeds no measure" {
  grep -qF 'The result never enters `targets_est`, `tier`, or `coverage_set`' "$LIB/sources.md" \
    || fail "deeper_present must stay outside the measures"
}

@test "import small completion requires no persisted row state" {
  local convert
  convert=$(sed -n '/^### gate: import.convert$/,/^### gate: import.verify$/p' "$TRACK" | tr '\n' ' ' | tr -s ' ')
  [[ "$convert" == *'when an import plan exists, one `update_document` call'* ]] \
    || { fail "wave persistence must be conditional on an import plan"; return 1; }
  [[ "$convert" == *'for tier `S`, finished rows are `done` in the session only'* ]] \
    || { fail "small imports need an in-session completion path"; return 1; }
  [[ "$convert" == *'no plan or state block was written to persist row states'* ]] \
    || { fail "small imports must not persist bookkeeping in a target"; return 1; }
  grep -qF 'Import exception:' "$SHARED/gate-contract.md" \
    || fail "the shared lifecycle must permit the import exception"
}

@test "import resume checkpoint handles proposed rows before conversion" {
  local convert
  convert=$(sed -n '/^### gate: import.convert$/,/^### gate: import.verify$/p' "$TRACK" | tr '\n' ' ' | tr -s ' ')
  [[ "$convert" == *'skip_when: every row is `done` or `dropped`.'* ]] \
    || { fail "proposed-only imports must enter convert"; return 1; }
  [[ "$convert" == *'On resume, resolve `proposed` rows at the checkpoint before converting any row.'* ]] \
    || { fail "resume must reach the proposed-row checkpoint"; return 1; }
  [[ "$convert" == *'On confirm, set those rows to `confirmed` and convert them in the current wave.'* ]] \
    || { fail "checkpoint confirmation must lead to conversion"; return 1; }
  [[ "$convert" == *'keep unresolved rows as `proposed` in its wave update.'* ]] \
    || fail "checkpoint cancellation must retain pending proposals"
}

@test "site reference records count toward assessment before the no-source exit" {
  local sources
  sources=$(tr '\n' ' ' < "$LIB/sources.md" | tr -s ' ')
  [[ "$sources" == *'During assessment, record each in-scope site'*'as an L4 `reference` source, once per config root.'* ]] \
    || { fail "site records must exist during assessment, within the path scope"; return 1; }
  [[ "$sources" == *'count one target for each L4 `reference` site record.'* ]] \
    || { fail "site reference targets must enter the size estimate"; return 1; }
  [[ "$sources" == *'An L4 `reference` site record includes L4 even when every page is `skip`'* ]] \
    || fail "reference-only sites must not take the no-source exit"
}

@test "init reads every local page before evaluating seed and import state" {
  grep -qF 'tags=["import-plan"]' "$SKILL"
  grep -qF 'offset = offset + returned' "$SKILL"
  grep -qF 'truncated: true' "$SKILL"
}

@test "import discharge needs separate removal consent and keeps a declined plan" {
  local discharge
  discharge=$(sed -n '/^### gate: import.discharge/,$p' "$TRACK")
  [[ "$discharge" == *"explicit confirmation to remove this plan"* ]]
  [[ "$discharge" == *"Otherwise keep the plan"* ]]
}

@test "init offers OpenCode and previews OpenCode and Codex writes" {
  grep -qF 'GitHub Copilot CLI / OpenCode' "$LIB/host-wiring.md"
  grep -qF 'opencode → `opencode.json` + `AGENTS.md`' "$LIB/host-wiring.md"
  grep -qF 'codex-cli → `.codex/config.toml` + `.codex/hooks.json`' "$LIB/host-wiring.md"
}

@test "refresh checks local spec paths before preview and after edits" {
  grep -Fq 'source="local", types=["rule","guide","doc","spec"]' "$SKILL"
  grep -Fq 'local spec paths' "$SKILL"
  grep -Fq 'skip (exists)' "$LIB/seed-compose.md"
  grep -Fq 'local spec paths' "$LIB/seed-compose.md"
  grep -Fq 'Recheck' "$LIB/seed-compose.md"
}
