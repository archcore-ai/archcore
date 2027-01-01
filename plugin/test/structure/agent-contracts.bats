#!/usr/bin/env bats
# Instruction contracts of the skills and their command wrappers.

setup() {
  load '../helpers/common'
  common_setup
}

@test "inventory consumers require pagination and reject a non-progressing page" {
  local file="$PLUGIN_ROOT/skills/review/SKILL.md"
  grep -Fq 'truncated: false' "$file" || { fail "$file never finishes pagination"; return 1; }
  grep -Fq '`offset`' "$file" || { fail "$file has no page offset"; return 1; }
  grep -Fq '`returned`' "$file" || { fail "$file does not advance by returned rows"; return 1; }
  grep -Fq 'truncated page returns zero documents' "$file" || { fail "$file can loop on an empty page"; return 1; }
}

@test "hints are free text; a leading type slug is a type request; no hint lists rnd or evidence" {
  local file hint
  grep -Fq '| The first word is a type slug, or the subject writes a slug in backticks | Named type of `skills/_shared/delta-routing.md`, per `explicit-type-request-wins.adr`; a leading `research` requests the type `research`; `plan` is also a verb, so only `plan:` or `plan` in backticks names that type |' "$PLUGIN_ROOT/skills/plan/SKILL.md" \
    || { fail "plan/SKILL.md does not read a leading type slug as a type request"; return 1; }
  for file in "$PLUGIN_ROOT/skills/plan/SKILL.md" "$PLUGIN_ROOT/commands/plan.md"; do
    hint=$(sed -n '/^argument-hint:/p' "$file")
    [[ "$hint" != *rnd* ]] || { fail "$file advertises rnd as an entry"; return 1; }
    [[ "$hint" != *evidence* ]] || { fail "$file advertises evidence as an entry"; return 1; }
    [[ "$hint" != *'|'* ]] || { fail "$file hint still lists modes"; return 1; }
  done
}

@test "command hints match the supported arguments of their skills" {
  local skill command_hint skill_hint
  for skill in init plan review; do
    command_hint=$(sed -n '/^argument-hint:/p' "$PLUGIN_ROOT/commands/$skill.md")
    skill_hint=$(sed -n '/^argument-hint:/p' "$PLUGIN_ROOT/skills/$skill/SKILL.md")
    assert_equal "$command_hint" "$skill_hint" || return 1
  done
}

@test "actualize names every check kind" {
  local actualize="$PLUGIN_ROOT/skills/_shared/tracks/actualize.md" kinds k missing=""
  # The CLI kind constants plus the two kinds the field-audit plan adds.
  kinds=$(grep -ho 'CheckKind = "[a-z_]*"' "$WORKSPACE_ROOT/cli/internal/advisory/corpus_check.go" | sed 's/.*"\(.*\)"/\1/')
  for k in $kinds oversize journal; do
    grep -F -q "| \`$k\`" "$actualize" || grep -F -q "\`$k\`, \`" "$actualize" || grep -F -q ", \`$k\` |" "$actualize" \
      || missing="$missing $k"
  done
  [ -z "$missing" ] || fail "the actualize verdict table has no row for:$missing"
  grep -F -q '(oversize)' "$WORKSPACE_ROOT/cli/cmd/check.go" || fail "check Long text does not name oversize"
  grep -F -q '(journal)' "$WORKSPACE_ROOT/cli/cmd/check.go" || fail "check Long text does not name journal"
  grep -F -q 'oversize documents, journal paragraphs' "$WORKSPACE_ROOT/cli/README.md" || fail "cli/README.md does not name the new kinds"
}

@test "no shipped file names the removed auditor agent" {
  ! grep -rn --exclude-dir=node_modules 'archcore-auditor' "$PLUGIN_ROOT" "$PLUGIN_ROOT/../opencode/src" \
    || fail "a shipped file still names the archcore-auditor agent"
}
