#!/usr/bin/env bats
# Structure test: pin the large-or-partial-result guidance.
#
# A host can refuse a large tool result, or show only its first bytes. CLI 0.8.5
# answered that with `hits` and `index` ahead of `results`, a response byte
# budget (`truncated`), and shortened bodies (`body_truncated`). The plugin tells
# the model how to read them. Reverting that text kept every other test green, so
# this file pins it in the shared convention.

setup() {
  load '../helpers/common'
  common_setup
}

@test "globals.md carries the Large or partial results section with its rules" {
  local file="$PLUGIN_ROOT/skills/_shared/globals.md" section
  grep -qx '## Large or partial results' "$file" \
    || fail "globals.md: missing the '## Large or partial results' heading"
  section=$(awk '/^## Large or partial results$/ {body=1; next} body && /^## / {exit} body {print}' "$file")
  [ -n "$section" ] || fail "globals.md: the Large or partial results section is empty"
  # shellcheck disable=SC2016 # literal backticks are the tokens under test
  for token in '`hits`' '`index`' '`truncated`' 'body_truncated: true' '`get_document`' '`update_document`' 'shortened body' 'local document'; do
    grep -qF -- "$token" <<< "$section" \
      || fail "globals.md: Large or partial results section lacks $token"
  done
}

@test "globals.md names hits as the complete count and gates hits and index on the CLI" {
  local file="$PLUGIN_ROOT/skills/_shared/globals.md" bullet
  # The bullet that introduces the two fields, up to the next bullet.
  bullet=$(awk '/^- \*\*`hits` and `index`/ {body=1; print; next} body && /^(- |## )/ {exit} body {print}' "$file")
  [ -n "$bullet" ] || fail "globals.md: no bullet introduces \`hits\` and \`index\`"
  grep -qF 'older CLI sends neither' <<< "$bullet" \
    || fail "globals.md: hits/index bullet has no old-CLI fallback"
  grep -qF 'byte budget' <<< "$bullet" \
    || fail "globals.md: hits/index bullet does not say the byte budget can cut index"
  grep -qiF 'only `hits` counts every match' <<< "$bullet" \
    || fail "globals.md: hits/index bullet does not name hits as the complete count"
}

@test "globals.md states the near-miss threshold as at least half" {
  local file="$PLUGIN_ROOT/skills/_shared/globals.md" bullet
  bullet=$(awk '/^- \*\*Retry ladder for an empty result\*\*/ {body=1; print; next} body && /^(- |## )/ {exit} body {print}' "$file")
  [ -n "$bullet" ] || fail "globals.md: no retry-ladder bullet"
  grep -qF 'at least half' <<< "$bullet" \
    || fail "globals.md: the retry ladder does not state the at-least-half threshold"
  if grep -qF 'most of the words' <<< "$bullet"; then
    fail "globals.md: the retry ladder says 'most of the words', against search-documents.spec §13.2"
  fi
}
