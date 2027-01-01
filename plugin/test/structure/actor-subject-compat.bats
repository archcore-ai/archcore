#!/usr/bin/env bats
# Structure tests: the actor-subject vocabulary gate (CLI 0.8.4) and its wiring.

setup() {
  load '../helpers/common'
  common_setup
  SHARED="$PLUGIN_ROOT/skills/_shared"
  COMPAT="$SHARED/actor-subject-compatibility.md"
}

@test "actor-subject compatibility file exists with the research-file structure" {
  [ -f "$COMPAT" ] || fail "missing skills/_shared/actor-subject-compatibility.md"
  local s
  for s in "Version probe" "Fallback" "Shared repositories"; do
    grep -q -x -F "## $s" "$COMPAT" || fail "missing section '## $s'"
  done
  grep -F -q '"$actor_subject_skill_dir/../../bin/cli-gte" 0.8.4' "$COMPAT" || fail "probe does not invoke cli-gte 0.8.4"
  grep -F -q 'The minimum is CLI `0.8.4`' "$COMPAT" || fail "minimum version line missing"
  grep -F -q 'Scenario and journey require Archcore CLI 0.8.4; skipping actor-subject documents.' "$COMPAT" \
    || fail "fallback report sentence missing"
  grep -F -q 'values of `create_document` in this session' <<<"$(tr '\n' ' ' < "$COMPAT" | sed 's/  */ /g')" || fail "no-shell branch missing"
  grep -F -q 'never converts' "$COMPAT" || fail "no-conversion rule missing"
}

@test "research compatibility file is unchanged by this release" {
  grep -F -q '"$research_skill_dir/../../bin/cli-gte" 0.8.3' "$SHARED/research-compatibility.md" \
    || fail "research-compatibility.md probe line changed"
  ! grep -F -q 'scenario' "$SHARED/research-compatibility.md" \
    || fail "research-compatibility.md mentions scenario; the vocabularies stay in separate files"
}

@test "every skills/_shared/actor-subject-compatibility.md reference resolves" {
  local refs
  refs=$(grep -rlF 'skills/_shared/actor-subject-compatibility.md' "$PLUGIN_ROOT/skills" 2>/dev/null || true)
  [ -n "$refs" ] || fail "no file references skills/_shared/actor-subject-compatibility.md"
  [ -f "$COMPAT" ] || fail "referenced compatibility file does not exist"
}

@test "no argument-hint lists scenario or journey as a mode" {
  local hint
  hint=$(awk '/^---$/ { if (++d == 2) exit; next }
              d == 1 && /^argument-hint:/ { print; exit }' "$PLUGIN_ROOT/skills/plan/SKILL.md")
  ! printf '%s' "$hint" | grep -E -q 'scenario|journey' \
    || fail "plan/SKILL.md argument-hint exposes an actor-subject type: $hint"
}

@test "describe produces a scenario; the path instrument produces a journey without a prd" {
  local routing="$PLUGIN_ROOT/skills/_shared/delta-routing.md"
  grep -F -q '| describe | `spec`, `doc`, `guide`, `task-type`, `scenario` | `skills/_shared/tracks/describe.md`, gate `describe.read` |' "$routing" \
    || fail "delta-routing.md does not route scenario through the describe track"
  grep -F -q '| path | `journey` | steps 3 to 8 of Named type below, per `skills/_shared/journey-contract.md` — no `prd` is required |' "$routing" \
    || fail "delta-routing.md ties a journey to a prd"
  grep -F -q '`sdd.require` produces no `journey`' "$PLUGIN_ROOT/skills/_shared/tracks/sdd.md" \
    || fail "sdd.require still produces a journey beside the prd"
  grep -F -q 'This track never produces a `journey`' "$PLUGIN_ROOT/skills/_shared/tracks/describe.md" \
    || fail "describe.md does not rule out journey production"
  grep -F -q 'IF no track produces it as its own product — `journey`, `prd`, `idea`, `plan`, `cpat`, `task-type`' "$routing" \
    || fail "an explicitly named journey has no direct path"
  grep -F -q 'ask no question.' "$routing" \
    || fail "a failed routing condition on a named type costs a question"
  grep -F -q 'skills/_shared/actor-subject-compatibility.md' "$PLUGIN_ROOT/skills/plan/SKILL.md" \
    || fail "plan/SKILL.md does not load the actor-subject compatibility file"
}

@test "an agreed user path stays a journey until a spec covers it" {
  local routing skill sdd
  routing=$(tr '\n' ' ' < "$PLUGIN_ROOT/skills/_shared/delta-routing.md" | sed 's/  */ /g')
  skill=$(tr '\n' ' ' < "$PLUGIN_ROOT/skills/plan/SKILL.md" | sed 's/  */ /g')
  sdd=$(tr '\n' ' ' < "$PLUGIN_ROOT/skills/_shared/tracks/sdd.md" | sed 's/  */ /g')
  sed -n '/^## Present-state entry/,/^## /p' "$PLUGIN_ROOT/skills/_shared/delta-routing.md" | grep -F -q '| path instrument, status per the Path chain |' \
    || { fail "a stated agreement on a path has no present-state row"; return 1; }
  [[ "$routing" == *'| Wanted, and nobody said the team agreed on it | `journey`, `draft` |'* ]] || { fail "a wanted path is not a draft journey"; return 1; }
  [[ "$routing" == *'| Agreed, and no `spec` covers it | `journey`, `accepted` |'* ]] || { fail "an agreed path is not an accepted journey"; return 1; }
  [[ "$routing" == *'IF this invocation also designs one `spec` that covers the whole path, THEN skip the path instrument'* ]] \
    || { fail "a journey can restate the scenario of one spec"; return 1; }
  [[ "$skill" == *'agreement sets the status, not the type'* ]] || { fail "the plan skill sends an agreed path to a spec"; return 1; }
  [[ "$sdd" == *'`implements` → the `journey` whose path the spec covers'* ]] || { fail "sdd.design does not consume the journey"; return 1; }
  [[ "$sdd" == *'an entry under Open Questions of the `journey` on the topic changes'* ]] || { fail "sdd.design ignores the open questions of the journey"; return 1; }
  [[ "$sdd" == *'`journey` on the topic records the user path this capability serves'* ]] || { fail "a journey does not open sdd.design"; return 1; }
  [[ "$skill" == *'search the topic once more with no type filter'* ]] || { fail "grounding filters a recorded journey out"; return 1; }
  [[ "$skill" == *'`spec` `implements` `journey`, not `related`'* ]] || { fail "the plan skill leaves the journey link type open"; return 1; }
  [[ "$skill" != *'needs-vocabulary-probe'* ]] || { fail "the plan skill stops when it has no shell"; return 1; }
  [[ "$routing" == *'| User path that no `spec` covers, wanted or agreed | `journey` per the Path chain'* ]] || { fail "the owner table lost the journey"; return 1; }
  [[ "$routing" == *'An agreed path is never recorded as an `accepted` `spec`'* ]] || { fail "an agreed path can become canon behavior"; return 1; }
  grep -F -q 'an `accepted` `journey` that no `spec` `implements`' "$SHARED/tracks/actualize.md" || { fail "an uncovered agreed path is not reported"; return 1; }
  grep -F -q 'neither does a covered `journey`' "$SHARED/tracks/closeout.md" || { fail "closeout asks to accept a journey it removes"; return 1; }
  [[ "$skill" == *'a listed type counts as `yes`'*'The same no-shell rule applies.'* ]] || { fail "the actor-subject probe has no no-shell rule"; return 1; }
  [[ "$(tr '\n' ' ' < "$SHARED/prd-contract.md")" == *'`status: accepted` when the user said the team agreed'* ]] || { fail "an agreed prd is not accepted"; return 1; }
  local f
  for f in journey prd; do
    [[ "$(tr '\n' ' ' < "$SHARED/$f-contract.md")" == *'when the user said the team agreed'* ]] || { fail "$f-contract.md disagrees with rule 3a"; return 1; }
  done
}

@test "a scenario needs a covering spec and no code, at planning or at review" {
  local routing flat_sdd
  routing=$(tr '\n' ' ' < "$PLUGIN_ROOT/skills/_shared/delta-routing.md" | sed 's/  */ /g')
  [[ "$routing" == *'A `scenario` needs a covering `spec` and no code.'* ]] || fail "the illustrate condition ties a scenario to code"
  [[ "$routing" == *'13. WHEN a capability meets the illustrate condition, sequence `sdd.illustrate` directly after'* ]] \
    || fail "the conductor does not sequence sdd.illustrate at planning"
  flat_sdd=$(tr '\n' ' ' < "$PLUGIN_ROOT/skills/_shared/tracks/sdd.md" | sed 's/  */ /g')
  [[ "$flat_sdd" != *'no code implements'* ]] || fail "sdd.illustrate skips when no code exists"
  grep -F -q 'A user-facing behavior the change implemented under a covering `spec`' "$PLUGIN_ROOT/skills/_shared/durable-context-selection.md" \
    || fail "review does not select a scenario for implemented user-facing behavior"
}

@test "an explicitly named type keeps its track, its contract, the gate-contract status, and the engine gate" {
  local flat_routing
  flat_routing=$(tr '\n' ' ' < "$PLUGIN_ROOT/skills/_shared/delta-routing.md" | sed 's/  */ /g')
  for phrase in \
    '1. IF a track produces the named type as its own product, THEN enter that track with the type settled: `rule`, `adr`, `rfc` → decision;' \
    '3. Apply the compatibility file for the type before the first MCP call that names it.' \
    'when one exists, offer to update it instead.' \
    '5. Load `skills/_shared/<type>-contract.md` when that file exists, and `skills/_shared/precision-rules.md`.' \
    '7. Create the document through `create_document`, with the status of `skills/_shared/gate-contract.md`, Execution rules 3 and 3a.'; do
    [[ "$flat_routing" == *"$phrase"* ]] || { fail "delta-routing.md lost: $phrase"; return 1; }
  done
  grep -F -q 'A type named in the text — journey, prd, idea, cpat — gives exactly that type.' "$PLUGIN_ROOT/skills/plan/SKILL.md" \
    || fail "the plan description does not promise a named type"
  grep -F -q '| The first word is a type slug, or the subject writes a slug in backticks | Named type of `skills/_shared/delta-routing.md`' "$PLUGIN_ROOT/skills/plan/SKILL.md" \
    || fail "plan/SKILL.md lost the Named type entry row"
  grep -F -q 'explicitly takes the Named type path of that file instead of this track.' "$PLUGIN_ROOT/skills/_shared/tracks/describe.md" \
    || fail "describe.md does not hand a named journey to the Named type path"
  [[ "$(tr '\n' ' ' < "$PLUGIN_ROOT/skills/_shared/journey-contract.md" | sed 's/  */ /g')" == *'its Named type path when the subject names `journey`'* ]] \
    || fail "journey-contract.md does not name the Named type path as a loader"
}

@test "a named type is a leading or backticked slug, applies before classification, and every producer honors it" {
  local flat_skill
  flat_skill=$(tr '\n' ' ' < "$PLUGIN_ROOT/skills/_shared/delta-routing.md" | sed 's/  */ /g')
  [[ "$flat_skill" == *'WHEN the first word of the subject is a kernel document type slug, or the subject writes a slug in backticks'* ]] \
    || fail "any slug in plain topic text hijacks routing"
  [[ "$flat_skill" == *'When two slugs qualify, the first one wins.'* ]] || fail "two named slugs have no tie rule"
  [[ "$flat_skill" == *'`plan` is also a verb, so only `plan:` or `plan` in backticks names that type.'* ]] || fail "a leading verb plan is read as the type"
  grep -F -q 'The word `plan` counts only as `plan:` or in backticks.' "$PLUGIN_ROOT/skills/_shared/gate-contract.md" \
    || fail "a gate still reads the verb plan as a named type"
  [[ "$(tr '\n' ' ' < "$PLUGIN_ROOT/skills/plan/SKILL.md" | sed 's/  */ /g')" == *'IF the request names a type or states a present fact, THEN apply Named type or the Present-state entry'* ]] \
    || fail "classification bypasses the named-type path"
  grep -F -q 'or names `rnd` or `research` as an explicit type request per `skills/_shared/gate-contract.md`, Entry terms, fix the artifact type' \
    "$PLUGIN_ROOT/skills/_shared/tracks/research.md" || fail "the closing test overrides a named rnd"
  [[ "$flat_skill" == *'— `journey`, `prd`, `idea`, `plan`, `cpat`, `task-type`, `mrd`, `brd`, `urd`, `brs`, `strs`, `syrs`, `srs` — THEN compose it directly'* ]] \
    || fail "the direct-composition list changed"
  [[ "$flat_skill" == *'A leading type slug takes the Named type path.'* ]] || fail "a leading slug is still sent to classification"
}

