#!/usr/bin/env bats
# Structure test: the command entry grammar from
# context-driven-routing-beneath-command-grammar.adr and command-surface-v2.spec.
# plan and review take one optional free-text argument and give a
# retired form no handling of its own; init keeps its closed mode list, which
# names no document type or route. No hint carries a flag (init settings are
# preview toggles per init-import-mode.adr), and no skill Result section tells the
# agent to print a gate address.

setup() {
  load '../helpers/common'
  common_setup
}

hint_of() {
  awk '/^---$/ { if (++d == 2) exit; next }
       d == 1 && /^argument-hint:/ { sub(/^argument-hint: */, ""); print; exit }' "$1"
}

@test "each argument hint pins its form" {
  local expected skill hint
  while IFS='|' read -r skill expected; do
    hint=$(hint_of "$PLUGIN_ROOT/skills/$skill/SKILL.md")
    [ "$hint" = "$expected" ] || { fail "$skill hint is $hint, expected $expected"; return 1; }
  done <<'HINTS'
init|"[import|refresh] [path or domain]"
plan|"[topic]"
review|"[free text: a path, a topic, 'close out the feature', 'are docs stale', 'audit the docs']"
HINTS
}

@test "the init mode list names no document type or route" {
  local modes word
  modes=$(hint_of "$PLUGIN_ROOT/skills/init/SKILL.md" | sed -E 's/^"\[([^]]*)\].*/\1/')
  for word in $(printf '%s' "$modes" | tr '|' ' '); do
    case "$word" in
      adr|rfc|rule|guide|doc|spec|research|evidence|task-type|cpat|prd|idea|plan|rnd|mrd|brd|urd|brs|strs|syrs|srs|scenario|journey|null|decision|amendment|capability|umbrella)
        fail "init mode list names $word"; return 1 ;;
    esac
  done
}

@test "no argument hint carries a flag" {
  local skill hint
  for skill in init plan review; do
    hint=$(hint_of "$PLUGIN_ROOT/skills/$skill/SKILL.md")
    [[ "$hint" != *--* ]] || { fail "$skill hint carries a flag: $hint"; return 1; }
  done
}

@test "every hint is byte-identical in the skill and the command wrapper" {
  local skill
  for skill in init plan review; do
    [ "$(hint_of "$PLUGIN_ROOT/skills/$skill/SKILL.md")" = "$(hint_of "$PLUGIN_ROOT/commands/$skill.md")" ] \
      || fail "$skill argument-hint differs between skills/$skill/SKILL.md and commands/$skill.md"
  done
}

@test "no shipped skill or command text uses a retired entry form" {
  local hits
  hits=$(grep -rn -E '/archcore:(review --(drift|deep)|init (--(refresh|domain|depth|scale)|domain ))|document (adr|rfc|rule|evidence|scenario|journey)`|/archcore:(plan (sdd|sources|iso)|document (decision|code)|review (drift|deep|closeout|experience))\b|/archcore:document\b' \
    "$PLUGIN_ROOT/skills" "$PLUGIN_ROOT/commands" "$REPO_ROOT/README.md" | grep -v 'README.md:[0-9]*:| `/archcore:' || true)
  [ -z "$hits" ] || fail "retired entry forms remain:
$hits"
}

@test "every track-running skill Result section forbids printing a gate address" {
  local skill result
  for skill in plan review; do
    result=$(sed -n '/^## Result/,$p' "$PLUGIN_ROOT/skills/$skill/SKILL.md")
    [[ "$result" == *'do not print a gate address of the form `<track>.<stage>`'* ]] \
      || { fail "$skill Result section lacks the gate-address rule"; return 1; }
    if printf '%s' "$result" | grep -v 'gate address' | grep -E -q '`(decision|describe|research|closeout|actualize|experience|sdd|requirements-cascade)\.[a-z]+`'; then
      fail "$skill Result section still names a gate address"; return 1
    fi
  done
}

@test "the present-state entry maps each signal to its track entry, and plan and review both reach it" {
  local routing="$PLUGIN_ROOT/skills/_shared/delta-routing.md"
  grep -F -q '| decision track — `skills/_shared/tracks/decision.md`, entry at `decision.resolve` |' "$routing" || { fail "resolution row"; return 1; }
  grep -F -q '| decision track — `skills/_shared/tracks/decision.md`, entry at `decision.classify`, which selects `rule`, `adr`, or `rfc` |' "$routing" || { fail "decision row"; return 1; }
  grep -F -q '| describe track — `skills/_shared/tracks/describe.md`, entry at `describe.read` |' "$routing" || { fail "code-doc row"; return 1; }
  grep -F -q '| research track — `skills/_shared/tracks/research.md`, entry at `research.frame` |' "$routing" || { fail "research material row"; return 1; }
  grep -F -q 'Context resolution, then the Present-state entry of `skills/_shared/delta-routing.md`' "$PLUGIN_ROOT/skills/plan/SKILL.md" || { fail "plan does not reach the present-state entry"; return 1; }
  grep -F -q 'Present-state entry: `skills/_shared/delta-routing.md`' "$PLUGIN_ROOT/skills/review/SKILL.md" || { fail "review does not name the present-state entry"; return 1; }
  [ ! -e "$PLUGIN_ROOT/skills/document" ] || { fail "the document skill is back"; return 1; }
  [ ! -e "$PLUGIN_ROOT/commands/document.md" ] || { fail "the document command is back"; return 1; }
}

@test "review routes plain-language signals to each track" {
  local skill="$PLUGIN_ROOT/skills/review/SKILL.md"
  grep -F -q '| Staleness wording:' "$skill" || { fail "staleness row"; return 1; }
  grep -F -q '| Audit wording:' "$skill" || { fail "audit row"; return 1; }
  grep -F -q '| Completion signals:' "$skill" || { fail "completion row"; return 1; }
  grep -F -q '| Capture wording:' "$skill" || { fail "capture row"; return 1; }
  grep -F -q '| Git resolves no scope and the request names none | → ask one question for a path, topic, or ref; show no health report |' "$skill" || { fail "no-scope row"; return 1; }
}

@test "no skill gives a retired form handling of its own" {
  local hits
  hits=$(grep -n -i -E 'no longer a mode|retired (mode word|form)|name the current form' \
    "$PLUGIN_ROOT/skills/init/SKILL.md" "$PLUGIN_ROOT/skills/plan/SKILL.md" \
    "$PLUGIN_ROOT/skills/review/SKILL.md" "$PLUGIN_ROOT/skills/_shared/gate-contract.md" || true)
  [ -z "$hits" ] || fail "a former mode word still has its own handling:
$hits"
}

@test "plain branch review checks matching plans without a completion phrase" {
  local skill="$PLUGIN_ROOT/skills/review/SKILL.md"
  local closeout="$PLUGIN_ROOT/skills/_shared/tracks/closeout.md"
  grep -F -q 'Match local `plan` documents to the branch work:' "$skill" \
    || { fail "plain branch review does not search for matching plans"; return 1; }
  grep -F -q 'Run `closeout.verify` even when the request contains no completion wording.' "$skill" \
    || { fail "matching plan does not enter closeout on plain review"; return 1; }
  grep -F -q 'IF step 2 matched no `plan`, THEN skip closeout and run the durable-context selection.' "$skill" \
    || { fail "plain review without a plan skips durable-context selection"; return 1; }
  grep -F -q 'IF matched plans exist but none reached `closeout.capture`, THEN run the durable-context selection' "$skill" \
    || { fail "a review whose plans stop at verify selects nothing from the branch"; return 1; }
  grep -F -q 'reports the capture line once' "$PLUGIN_ROOT/skills/_shared/tracks/closeout.md" \
    || { fail "capture line is not bounded to once per review"; return 1; }
  grep -F -q 'IF a candidate matches ambiguously, THEN report it as a candidate and skip closeout for it.' "$skill" \
    || { fail "ambiguous plan candidates are not bounded"; return 1; }
  grep -F -q 'a task or' "$closeout" && grep -F -q 'acceptance criterion of that plan carries a verdict other than fulfilled.' "$closeout" \
    || { fail "closeout no longer guards unfinished plans"; return 1; }
  grep -F -q 'IF any task or acceptance criterion of the plan' "$closeout" \
    || { fail "plain-review entry runs gates past verify on unfinished work"; return 1; }
  grep -F -q 'run the full gate sequence once per plan' "$closeout" \
    || { fail "closeout does not loop per matched plan"; return 1; }
  grep -F -q 'confirmation naming that specific plan' "$closeout" \
    || { fail "closeout no longer confirms the removal of a plan git does not hold"; return 1; }
  grep -F -q 'Every other fulfilled plan is removed without a question.' "$closeout" \
    || { fail "closeout asks before removing a fulfilled, committed plan"; return 1; }
}

@test "a settled statement becomes one rule, and an adr only with a rejected alternative" {
  local track="$PLUGIN_ROOT/skills/_shared/tracks/decision.md"
  grep -F -q '`decision.rule` when the request binds future work and only an `adr` records the same choice, or the statement is settled and no rejected alternative is named; `decision.adr` when one is named;' "$track" \
    || { fail "decision.classify does not split rule and adr by the rejected alternative"; return 1; }
  grep -F -q 'once the user names the chosen option, a settled statement' "$track" \
    || { fail "an answered open choice skips the rule and adr split"; return 1; }
  grep -F -q 'binds future work ("make it our standard") goes to `decision.rule` when only the `adr` exists, and a request that names a type goes to its gate when no document of that type exists' "$track" \
    || { fail "a standard or a named type over an existing document exits without its own"; return 1; }
  grep -F -q 'when only an `adr` records the choice — one `rule` that `implements` it' "$PLUGIN_ROOT/skills/plan/SKILL.md" \
    || { fail "the plan skill does not show the rule over an existing adr"; return 1; }
  grep -F -q 'even beside a `rule` with the same choice; with no alternative named, it says so and invents none' "$PLUGIN_ROOT/skills/plan/SKILL.md" \
    || { fail "the plan skill does not show the requested adr with no alternative"; return 1; }
  grep -F -q 'one `adr` that `supersedes` it; a replaced `rule` gets the same edge' "$PLUGIN_ROOT/skills/plan/SKILL.md" \
    || { fail "the plan skill does not link a new choice to the one it replaces"; return 1; }
  grep -F -q 'and no `adr` was created beside it' "$track" \
    || { fail "decision.rule may leave an adr beside the rule"; return 1; }
  grep -F -q 'MUST NOT list an alternative nobody considered' "$PLUGIN_ROOT/skills/_shared/adr-contract.md" \
    || { fail "the adr contract lets an author invent an alternative"; return 1; }
  ! grep -nE '(rationale|why).*`adr`|JWT because.*`adr`' "$PLUGIN_ROOT/skills/_shared/spec-contract.md" | grep -v '`rule`' \
    || { fail "the spec contract sends every reason to an adr"; return 1; }
}

@test "a stated decision is created accepted, a trial and an inference stay draft" {
  local rule
  rule=$(grep '^3a\. ' "$PLUGIN_ROOT/skills/_shared/gate-contract.md")
  [[ "$rule" == *'stated the choice or constraint of an `adr`, `rule`, or `cpat` as settled, or said that the team agreed on the path of a `journey` or the outcome of a `prd`'*'`status: accepted`'* ]] \
    || { fail "a stated decision does not start accepted"; return 1; }
  [[ "$rule" == *'A `prd` with an open blocking exit check stays `draft` until its gate closes.'* ]] \
    || { fail "an unfinished prd can start accepted and lose its resume state"; return 1; }
  grep -F -q 'a document created `accepted` carries no state block' "$PLUGIN_ROOT/skills/_shared/gate-contract.md" \
    || { fail "an accepted document can keep a track state block"; return 1; }
  [[ "$rule" == *"\"let's try\", \"maybe\""*'own inference, and a path or an outcome described with no word on agreement are not settled'* ]] \
    || { fail "a trial or an inference can start accepted"; return 1; }
}

@test "no command or skill description lists a mode" {
  local skill f desc
  for skill in plan review; do
    for f in "$PLUGIN_ROOT/commands/$skill.md" "$PLUGIN_ROOT/skills/$skill/SKILL.md"; do
      desc=$(awk '/^---$/ { if (++d == 2) exit; next } d == 1 && /^description:/ { print; exit }' "$f")
      ! printf '%s' "$desc" | grep -E -q 'Modes?[,:]|named as the first word|by mode' \
        || { fail "${f#"$PLUGIN_ROOT"/} description still lists modes"; return 1; }
    done
  done
}

@test "every command defines what runs with no arguments" {
  grep -F -q '| No arguments, one draft with a state block this command resumes | Resume it' "$PLUGIN_ROOT/skills/plan/SKILL.md" || { fail "plan has no resume row"; return 1; }
  grep -F -q 'Offer a start menu of at most four items' "$PLUGIN_ROOT/skills/plan/SKILL.md" || { fail "plan has no start menu"; return 1; }
  grep -F -q '| No arguments and no reliable signal | Ask one question — what outcome to plan; a dirty branch alone is not a target |' "$PLUGIN_ROOT/skills/plan/SKILL.md" || { fail "plan has no one-question row"; return 1; }
  grep -F -q '| No arguments, branch with changes | → branch review' "$PLUGIN_ROOT/skills/review/SKILL.md" || { fail "review has no no-arguments row"; return 1; }
  grep -F -q 'No arguments, or any other first word' "$PLUGIN_ROOT/skills/init/SKILL.md" || { fail "init does not state the plain run"; return 1; }
}

# call-root-resolution.spec and command-surface-v2.spec Failure Behavior 2: a
# skill asks before init_project and passes project for another project.
@test "plan and review never call init_project unasked" {
  local skill
  for skill in plan review; do
    if grep -n 'init_project` without asking' "$PLUGIN_ROOT/skills/$skill/SKILL.md"; then
      fail "$skill calls init_project without asking"; return 1
    fi
    grep -q 'skills/_shared/target-project.md' "$PLUGIN_ROOT/skills/$skill/SKILL.md" \
      || { fail "$skill does not route a missing .archcore/ to the target-project contract"; return 1; }
    # The rule can wrap across lines, so join lines before the match.
    tr '\n' ' ' < "$PLUGIN_ROOT/skills/$skill/SKILL.md" | tr -s ' ' \
      | grep -q 'ask which project to use or whether to initialize the session root, and do not call `mcp__archcore__init_project` before the answer' \
      || { fail "$skill does not ask before init_project"; return 1; }
  done
}

@test "the target-project contract carries the project argument, the question, and the old-CLI stop" {
  local f="$PLUGIN_ROOT/skills/_shared/target-project.md"
  [ -f "$f" ] || { fail "missing $f"; return 1; }
  grep -q 'pass that root as `project`' "$f" || fail "no project argument rule"
  grep -q 'WHEN a call concerns the session root, omit `project`' "$f" || fail "no omit-project rule for the session root"
  grep -q 'Do not call `init_project` before the user answers' "$f" || fail "no ask-before-init rule"
  grep -q 'IF a successful response to a call with `project` has no `project` field, THEN stop' "$f" \
    || fail "the old-CLI stop is not limited to a successful response"
  grep -q 'IF an error response names `project` or `init_project`, THEN treat the CLI as 0.15.0 or newer' "$f" \
    || fail "an error from a new CLI is read as an old CLI"
  grep -q 'Do not make the call of step 1 before `init_project`' "$f" \
    || fail "the old-CLI probe runs before init_project"
  grep -q 'Before the first write to a target project other than the session root, call `list_documents`' "$f" \
    || fail "no read before the first write to another project"
  grep -q 'cannot deliver the question.*write nothing, and stop' "$f" || fail "no stop when the question cannot be asked"
  grep -q 'skills/_shared/target-project.md' "$PLUGIN_ROOT/skills/_shared/gate-contract.md" \
    || fail "gate-contract.md does not reference the target-project contract"
  tr '\n' ' ' < "$PLUGIN_ROOT/skills/_shared/gate-contract.md" | tr -s ' ' \
    | grep -q 'pass `project` on each call that concerns a project other than the session root' \
    || fail "gate-contract.md does not pass project for another project"
}

# command-surface-v2.spec behavior 51: a request that names more than one
# target project is grounded and reported per project, and the plan report
# names each document's project.
@test "a request with several target projects is grounded and reported per project" {
  local f="$PLUGIN_ROOT/skills/_shared/target-project.md"
  grep -q 'more than one target project, run grounding in each target project' "$f" \
    || fail "no per-project grounding rule"
  grep -q 'list each produced or reviewed document beside its project root in the report' "$f" \
    || fail "no per-project report rule"
  awk '/^## Result/,0' "$PLUGIN_ROOT/skills/plan/SKILL.md" | grep -q 'beside its project root' \
    || fail "the plan Result section does not name each document's project"
}
