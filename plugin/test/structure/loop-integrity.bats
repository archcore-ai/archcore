#!/usr/bin/env bats
# Structure tests: the plan → review loop has no dead end.
# Each test pins one transition a user relies on to leave a stopped, open, or
# unfinished state; phrases are matched on flattened prose so re-wrapping holds.

setup() {
  load '../helpers/common'
  common_setup
  SHARED="$PLUGIN_ROOT/skills/_shared"
  GATE="$SHARED/gate-contract.md"
  ELICIT="$SHARED/elicitation-contract.md"
  TRACKS="$SHARED/tracks"
  PLAN_SKILL="$PLUGIN_ROOT/skills/plan/SKILL.md"
  ROUTING="$SHARED/delta-routing.md"
  REVIEW_SKILL="$PLUGIN_ROOT/skills/review/SKILL.md"
}

flat() { tr '\n' ' ' < "$1" | sed 's/  */ /g'; }

gate_of() {
  awk -v h="### gate: $2" '$0 == h { f = 1; next } f && /^### / { exit } f' "$1" | tr '\n' ' ' | sed 's/  */ /g'
}

@test "a resume starts a fresh question ceiling, so a blocked gate cannot loop on a spent budget" {
  [[ "$(flat "$ELICIT")" == *'A new invocation, including a resume, starts a fresh ceiling; the `budget` field of a resumed state block does not reduce it.'* ]] \
    || fail "elicitation-contract.md lets a recorded budget block every resume"
  [[ "$(flat "$GATE")" == *'The `budget` field never reduces a later invocation'"'"'s question ceiling'* ]] \
    || fail "gate-contract.md leaves the budget field's meaning open"
}

@test "a stopped gate names the ways to continue and only a recorded delegation passes it" {
  local elicit
  elicit=$(flat "$ELICIT")
  [[ "$elicit" == *'answer it now, delegate it ("you decide"), or proceed anyway'* ]] \
    || fail "a stopped gate does not tell the user how to continue"
  [[ "$elicit" == *'treat every open material question at that gate as explicitly delegated'* ]] \
    || fail "\"proceed anyway\" has no defined effect"
  [[ "$elicit" == *'An `[assumption]` mark alone is not a delegation.'* ]] \
    || fail "an interrupted [assumption] can pass as a delegation"
  [[ "$elicit" == *'record it in `deferred` with the reason `interrupted`'* ]] \
    || fail "an interruption at sdd.design leaves no record"
  [[ "$(flat "$PLAN_SKILL")" == *'WHEN a blocking exit check stopped the selection, skip this step and go to Result.'* ]] \
    || fail "plan/SKILL.md offers the implement fork after a blocked route"
  [[ "$(flat "$PLAN_SKILL")" == *'the resume command `/archcore:plan <spec title>`'* ]] \
    || fail "plan/SKILL.md names a resume command that fails off the branch"
}

@test "resume rules settle precedence, ownership, and several open drafts" {
  local gate
  gate=$(flat "$GATE")
  [[ "$gate" == *'MUST resume at that gate even when its `skip_when` holds.'* ]] \
    || fail "resume and skip_when have no precedence"
  [[ "$gate" == *'except at a gate that resume rule 7 selects'* ]] \
    || fail "execution rule 1 contradicts resume rule 7"
  [[ "$gate" == *'IF the state block names a track that the executing command does not run, THEN the executing skill MUST NOT write to that draft.'* ]] \
    || fail "another command can write into a foreign track's draft"
  [[ "$gate" == *'MUST name the command that resumes it.'* ]] \
    || fail "a foreign block leaves the user without a resume command"
  [[ "$gate" == *'MUST list them and ask one question, recommending the most recently modified draft.'* ]] \
    || fail "several open drafts have no selection rule"
  [[ "$(flat "$PLAN_SKILL")" == *'resume it per the resume rules in `skills/_shared/gate-contract.md` and `skills/_shared/delta-routing.md` instead of opening a new track'* ]] \
    || fail "/archcore:plan never resumes its own drafts"
  [[ "$gate" == *'Commands that resume a track: `/archcore:plan` — `sdd`, `research`, `decision`, and `describe`;'* ]] \
    || fail "a decision or describe draft has no resume command"
}

@test "a selection keeps its state block until its last instrument ends" {
  [[ "$(flat "$SHARED/delta-routing.md")" == *'WHILE the selection has instruments left, keep the `archcore:track` state block'* ]] \
    || fail "a session break between instruments loses the selection"
  [[ "$(flat "$GATE")" == *'the track exits at the last selected instrument'* ]] \
    || fail "gate-contract.md removes the block after each instrument"
}

@test "closeout never accepts unfinished work or an rfc" {
  local accept
  accept=$(gate_of "$TRACKS/closeout.md" closeout.accept)
  [[ "$accept" == *'blocking: no status transition targets a document that carries an `archcore:track` state block'* ]] \
    || fail "closeout can accept a draft with an open state block"
  [[ "$accept" == *'blocking: no status transition targets an `rfc`'* ]] \
    || fail "closeout can accept an rfc outside decision.resolve"
  [[ "$(flat "$TRACKS/actualize.md")" == *'for an `rfc`, use the verdict line of check 9 instead of a status change'* ]] \
    || fail "the temporal fix can change an rfc status"
  [[ "$(flat "$TRACKS/actualize.md")" == *'9. **Open choices.** List every `draft` `rfc`, and every `draft` `rnd` whose Recommendation states proceed, refine, defer, or stop.'* ]] \
    || fail "review has no check that lists the open choices"
  [[ "$(flat "$TRACKS/actualize.md")" == *'Route an accepted or rejected answer to `decision.resolve`'* ]] \
    || fail "an rfc verdict given at review reaches no adr"
  [[ "$(flat "$REVIEW_SKILL")" == *'10. Run the open-choice check (actualize check 9) over every `draft` `rfc` and every `draft` `rnd` with a recorded Recommendation — on every branch review'* ]] \
    || fail "a branch review leaves open choices unasked"
}

@test "a verdict line alone opens the fix gate" {
  local verdict fix
  verdict=$(sed -n '/^### gate: actualize.verdict$/,/^### gate: actualize.fix$/p' "$TRACKS/actualize.md")
  fix=$(sed -n '/^### gate: actualize.fix$/,$p' "$TRACKS/actualize.md")
  grep '^- Next:' <<<"$verdict" | grep -F -q 'or verdict line (check 9); otherwise exit' || fail "actualize.verdict exits before a lone verdict line"
  grep '^  - skip_when:' <<<"$fix" | grep -F -q 'check 9 listed no verdict line' || fail "actualize.fix skips a lone verdict line"
  grep '^  - trigger:' <<<"$fix" | grep -F -q 'or a verdict line awaits' || fail "a verdict line awaits no confirmation"
  grep '^  - budget:' <<<"$fix" | grep -F -q 'verdict lines included' || fail "a verdict line sits outside the one confirmation"
}

@test "review reports open tracks and always names a next command" {
  local review
  review=$(flat "$REVIEW_SKILL")
  [[ "$review" == *'List open tracks in scope'* ]] || fail "review ignores drafts with an open state block"
  [[ "$review" == *'a `code-wrong` finding: fix the code against the governing document'* ]] \
    || fail "a code-wrong finding has no next action"
  [[ "$review" == *'a coverage gap: `/archcore:plan <subject>`'* ]] || fail "a coverage gap has no next action"
  [[ "$review" == *'drafts the branch created with no matched `plan`: `/archcore:review close out <scope>`'* ]] \
    || fail "unplanned drafts never reach an acceptance offer"
  [[ "$review" == *'On completion or capture wording under the `empty-diff` sentinel, WHEN the arguments name no plan, path, or commit range, ask one question for that scope'* ]] \
    || fail "review closeout on an empty diff does not ask for a scope"
  [[ "$(flat "$TRACKS/actualize.md")" == *'propose a new decision through `/archcore:plan <decision>` that supersedes it'* ]] \
    || fail "drift rewrites an adr's decision in place"
}

@test "decision.classify routes an existing adr or open rfc instead of failing its entry condition" {
  local classify
  classify=$(gate_of "$TRACKS/decision.md" decision.classify)
  [[ "$classify" == *'a local `adr` or `rule` the request would replace ("switch to", "replace", "we moved to") → record it as the replaced document'* ]] \
    || fail "\"should we switch to Y\" over an existing adr has no route"
  [[ "$classify" == *'a local `adr` that already records the same choice → report it and exit without a write'* ]] \
    || fail "a duplicate decision has no defined outcome"
  [[ "$classify" == *'skip_when: never.'*'the check below still runs'* ]] \
    || fail "a named type skips the check for an existing document"
  ! grep -F -q 'skip_when' "$ROUTING" \
    || fail "the present-state entry lets a request skip a gate the track runs"
  [[ "$classify" == *'an open `rfc` draft → `decision.resolve` when a verdict is stated'* ]] \
    || fail "an open rfc on the topic blocks classification"
  [[ "$(gate_of "$TRACKS/decision.md" decision.adr)" == *'`supersedes` → the local document that `decision.classify` recorded as replaced'* ]] \
    || fail "a replacing adr does not link the replaced one"
  [[ "$(gate_of "$TRACKS/decision.md" decision.rule)" == *'`supersedes` → the local document that `decision.classify` recorded as replaced'* ]] \
    || fail "a replacing rule does not link the replaced one"
  [[ "$(gate_of "$TRACKS/decision.md" decision.cascade)" == *'the spec passes the user-owned choice check of `sdd.design`'* ]] \
    || fail "the architecture cascade creates a spec past an open user-owned choice"
}

@test "describe asks about a spec rewrite only on an authority conflict, and a question with no material goes to selection" {
  [[ "$(gate_of "$TRACKS/describe.md" describe.draft)" == *'apply a `spec-wrong` update and report it, ask the user only about an authority conflict, and report a `code-wrong` conflict without writing'* ]] \
    || fail "describe asks about a settled update or rewrites a spec past an authority conflict"
  [[ "$(flat "$ROUTING")" == *'| An unanswered question with neither a report nor a material | Selection above — the unknown table names the instrument |'* ]] \
    || fail "a question with nothing in hand is filed as research material"
}

@test "a document the ordered change made wrong is corrected without a question, and an unordered break is not" {
  local verdict actualize merge
  verdict=$(flat "$SHARED/verdict-contract.md")
  actualize=$(flat "$TRACKS/actualize.md")
  merge=$(gate_of "$TRACKS/closeout.md" closeout.merge)
  [[ "$verdict" == *'the executing skill MUST make the **correction** without a confirmation question'* ]] \
    || fail "a settled correction still waits for a yes"
  [[ "$verdict" == *'A lookup settles a reference that the statement names'*'→ `spec-wrong`. A lookup never settles what a clause obliges, forbids, or allows. - The user'"'"'s request, the user'"'"'s answer, or the plan the user approved orders the new behavior → `spec-wrong`.'* ]] \
    || fail "an ordered change is asked about, or a lookup can rewrite an obligation"
  [[ "$verdict" == *'keeps the status, and appears by document name in the report. A reversed `adr` Decision, or a reversed choice recorded as a `rule`, gets a new document that supersedes the old one, whose status stays.'* ]] \
    || fail "a correction can move a status or overwrite a reversed decision"
  [[ "$actualize" == *'An accepted clause that the code does not meet is an authority conflict, whatever verdict a check table gives'* ]] \
    || fail "a mechanical check can rewrite an obligation nobody met"
  [[ "$merge" == *'no other divergence is asked about'* ]] || fail "closeout asks about a settled divergence"
  [[ "$(flat "$SHARED/delta-routing.md")" == *'settle the side per rule 2 of `skills/_shared/verdict-contract.md` before any write, and ask the user only about an authority conflict'* ]] \
    || fail "the plan conductor asks about the change the user just ordered"
  [[ "$verdict" == *'For an `adr` Decision or a `rule` clause, those words must address that decision or clause.'* ]] \
    || fail "any request can change a decision or a rule it never names"
  [[ "$verdict" == *'No match → an authority conflict: report it and wait for the user'"'"'s decision before any write to that clause.'* ]] \
    || fail "a break nobody ordered can rewrite the document"
  [[ "$verdict" == *'MUST NOT treat a newer commit date, a passing test, or a commit message as authority'* ]] \
    || fail "the code can prove itself right"
  [[ "$actualize" == *'Apply every **correction** first, without a question'*'A cut, a removal, a relation, a status change, and a migration are never corrections.'* ]] \
    || fail "the fix batch asks about corrections, or hides a removal among them"
  [[ "$merge" == *'budget: 1 — one list of every authority conflict in scope'* ]] \
    || fail "closeout asks once per document again"
}

@test "durable-context selection asks once, never writes unauthorized, and never accepts its own drafts" {
  local sel capture
  sel=$(flat "$SHARED/durable-context-selection.md")
  capture=$(gate_of "$TRACKS/closeout.md" closeout.capture)
  [[ "$sel" == *'Ask one question for the whole preview'* ]] || fail "the selection asks per document"
  [[ "$sel" == *'Count that question against the per-invocation ceiling.'* ]] || fail "the preview escapes the question ceiling"
  [[ "$sel" == *'no rejected alternative, THEN propose a `rule`, not an `adr`'* ]] || fail "the selection sends a choice with no alternative to an adr"
  [[ "$sel" == *'does not record the reason of a choice, THEN propose no document; report the rationale as an open gap'* ]] || fail "the selection can invent a rationale"
  [[ "$sel" == *'Never select a `journey`.'* ]] || fail "the selection can produce a journey"
  [[ "$capture" == *'blocking: every write but a correction was authorized at the preview before the call.'* ]] || fail "capture writes without authorization"
  [[ "$capture" == *'blocking: no document created at this gate was offered for acceptance in this invocation.'* ]] \
    || fail "capture accepts the drafts it just created"
  [[ "$sel" == *'The preview is the capture offer; a decline writes nothing.'* ]] \
    || fail "capture wording can write without the preview"
}

@test "the free-text rewrite keeps the review sentinels, the no-material exit, and the named-type path" {
  local review
  review=$(flat "$REVIEW_SKILL")
  [[ "$review" == *'| `detached-head` | State the detached state; request an explicit path, topic, or ref. |'* ]] || fail "review lost the detached-head sentinel"
  [[ "$review" == *'No sentinel reports project health; the review skill has no health dashboard.'* ]] || fail "a sentinel can fall back to a health dashboard"
  [[ "$review" != *'on-default-branch'* ]] || fail "review still treats the default branch as unreviewable"
  [[ "$(flat "$SHARED/branch-state.md")" == *'`git rev-parse --verify --quiet @{upstream}`'* ]] || fail "branch-state does not probe the upstream on the default branch"
  [[ "$(flat "$SHARED/branch-state.md")" == *'otherwise set `<default-ref>` to `HEAD`.'* ]] || fail "branch-state has no HEAD fallback without an upstream"
  [[ "$(flat "$SHARED/branch-state.md")" != *'on-default-branch'* ]] || fail "branch-state still stops on the default branch"
  [[ "$(flat "$SHARED/durable-context-selection.md")" == *'`captured: none — <reason>`'* ]] || fail "the selection report has no captured line"
  [[ "$review" == *'- Captured: one `captured:` line per invocation'* ]] || fail "review result has no Captured line"
  [[ "$(flat "$ROUTING")" == *'### Named type'* ]] || fail "the conductor lost the Named type path"
  [[ "$(flat "$ROUTING")" == *'## Present-state entry'* ]] || fail "the conductor lost the common entry into the tracks"
}

@test "a plan no branch matched leaves the corpus through one batch on every review" {
  local review actualize describe
  review=$(flat "$REVIEW_SKILL")
  actualize=$(flat "$TRACKS/actualize.md")
  describe=$(flat "$TRACKS/describe.md")
  [[ "$review" == *'Run the hung-plan check (actualize check 7) over every `plan` step 2 did not match'* ]] \
    || fail "a plain branch review never looks at plans the branch did not match"
  [[ "$actualize" == *'7. **Hung plans.**'* ]] || fail "actualize has no hung-plan check"
  [[ "$actualize" == *'Offer every fix in one batch'* ]] \
    || fail "fixes cost one question each and exhaust the budget"
  [[ "$actualize" == *'- Hung plans, `spec-wrong`: remove a `shipped` plan without a question WHEN'*'Every other hung plan is one line per plan in the same batch'* ]] \
    || fail "hung plans are not lines of the one batch"
  [[ "$actualize" == *'every `update_document`, `remove_document`, and `add_relation` call followed the batch confirmation'* ]] \
    || fail "a fix, a plan removal, or a relation can run outside the confirmed batch"
  [[ "$describe" == *'Tag each gathered fact `code-says` with its `@path` or `code-cannot-say` with its kind'* ]] \
    || fail "describe does not sort facts into what the code says and what it cannot"
}

@test "a branch review reads the actualize check definitions before it runs them" {
  # Steps 2 and 3 name checks 4, 6, 7, 8, and 9 by number on every branch review,
  # and the track file is otherwise loaded only on a drift signal.
  local review
  review=$(flat "$REVIEW_SKILL")
  [[ "$review" == *'Before this step, read the Detection procedure section of `skills/_shared/tracks/actualize.md`.'* ]] \
    || fail "a plain branch review runs numbered checks it was never told to read"
  [[ "$review" == *'Steps 2 and 3 run its checks 4, 6, 7, 8, and 9 on every branch review'* ]] \
    || fail "the list of checks a branch review runs omits one"
  grep -qx '## Detection procedure' "$TRACKS/actualize.md" \
    || fail "the section the review skill names is gone from the actualize track"
}

@test "every branch review offers the drafts that already match the changed code" {
  local review
  review=$(flat "$PLUGIN_ROOT/skills/review/SKILL.md")
  [[ "$review" == *'Run the shipped-draft check (actualize check 6) over every `draft` step 2 read because it names changed code — on every branch review'* ]] \
    || fail "a plain branch review leaves shipped drafts unchecked without a drift signal"
  [[ "$review" == *'IF the corpus check of step 2 gave a draft a `spec-wrong` finding, THEN report that finding, sample no claim of the draft, and do not offer it.'* ]] \
    || fail "a draft that cites missing code can be offered for acceptance"
  [[ "$review" == *'after the track exits → the shipped-draft check (step 3, item 9) |'* ]] \
    || fail "a closeout the user names never reaches the shipped-draft check"
  [[ "$review" == *'first run directions 1 and 3 of step 2 over the closeout scope'* ]] \
    || fail "the closeout route reaches the shipped-draft check without its inputs"
}

@test "one strikable list confirms every acceptance at closeout and in the fix batch" {
  local accept
  accept=$(gate_of "$TRACKS/closeout.md" closeout.accept)
  [[ "$accept" == *'one list for every draft document in scope, one strikable line per document'* ]] \
    || fail "closeout asks about each draft on its own"
  [[ "$accept" == *'every status transition followed the list confirmation and applies a line the user did not strike'* ]] \
    || fail "closeout can accept a draft the user struck or never saw"
  [[ "$(flat "$TRACKS/actualize.md")" == *'set `accepted` only on a line the user did not strike'* ]] \
    || fail "the fix batch can accept a struck draft"
}

@test "a draft that code cites ranks first in the promotion batch without replacing claim sampling" {
  local actualize
  actualize=$(flat "$TRACKS/actualize.md")
  [[ "$actualize" == *'Judge every `draft_cited_by_code` document first, and put its promotion line first in the batch; the code citation ranks it but verifies no claim.'* ]] \
    || fail "check 6 does not rank code-cited drafts first"
  [[ "$actualize" == *'Flag it `spec-wrong` when at least one claim verified, none failed'* ]] \
    || fail "claim sampling no longer decides a shipped draft"
}

@test "journal cleanup is one strikable line per finding in the batch, behind the CLI gate" {
  local actualize
  actualize=$(flat "$TRACKS/actualize.md")
  [[ "$actualize" == *'- Journal, cut candidate: run `"${CLAUDE_SKILL_DIR:-<absolute dir of the executing SKILL.md>}/../../bin/cli-gte" 0.16.1` once.'* ]] \
    || fail "journal fixes are not gated on the CLI version that ships the journal kind"
  [[ "$actualize" == *'IF it returns `no` or `__NO_CLI__`, THEN offer no journal line.'* ]] \
    || fail "an older CLI does not degrade silently"
  [[ "$actualize" == *'offer one strikable line per `journal` finding in the same batch'* ]] \
    || fail "journal fixes are not lines of the one batch"
  [[ "$actualize" == *'name the commit that still carries each document, or name an uncommitted document as unrecoverable'* ]] \
    || fail "journal cuts lack the recovery notice"
  [[ "$actualize" == *'IF a paragraph still states a current decision, requirement, or status provenance, THEN keep it or rewrite it as current prose without the date'* ]] \
    || fail "a journal cut can remove a live decision"
  [[ "$actualize" == *'IF no obsolete paragraph remains, THEN offer no cut line for that finding.'* ]] \
    || fail "a journal finding with only live text still gets a cut line"
}

@test "instruction-file drift is a report-only deep check outside the managed block" {
  local actualize
  actualize=$(flat "$TRACKS/actualize.md")
  [[ "$actualize" == *'5. **Instruction-file drift.**'* ]] || fail "deep checks have no instruction-file drift check"
  [[ "$actualize" == *'each counted as one document of the budget'* ]] || fail "instruction files escape the deep-check budget"
  [[ "$actualize" == *'Skip the text between the `archcore:start` and `archcore:end` markers'* ]] \
    || fail "the managed block is not excluded"
  [[ "$actualize" == *'the review never edits an instruction file, because only `import.retire` edits one'* ]] \
    || fail "instruction-file drift is not report-only"
  [[ "$actualize" == *'relation candidates, and instruction-file drift — carry no verdict'* ]] \
    || fail "instruction-file drift is not an observation"
}
