#!/usr/bin/env bats
# Structure test: the balance table in skills/_shared/delta-routing.md holds one
# complete row for every type the CLI accepts (requirement-types-leave-generation.adr).
# The type list comes from ValidTypes in cli/templates/templates.go, so no CLI
# binary is needed.

setup() {
  load '../helpers/common'
  common_setup
  CONTRACT="$PLUGIN_ROOT/skills/_shared/delta-routing.md"
  TEMPLATES="$WORKSPACE_ROOT/cli/templates/templates.go"
  [ -f "$TEMPLATES" ] || skip "cli/templates/templates.go is not in this checkout"
}

# cli_types prints the value of every constant ValidTypes returns, in order.
cli_types() {
  local names
  names=$(awk '/^func ValidTypes\(\)/{on=1; next} on && /^}/{exit} on' "$TEMPLATES" \
    | grep -oE 'string\(Type[A-Za-z]+\)' | sed -E 's/string\((Type[A-Za-z]+)\)/\1/')
  local name
  for name in $names; do
    grep -E "^[[:space:]]+${name}[[:space:]]+DocumentType = \"" "$TEMPLATES" | sed -E 's/.*= "([^"]+)".*/\1/'
  done
}

# legacy_types prints the constants IsLegacyType accepts.
legacy_types() {
  local names name
  names=$(awk '/^func IsLegacyType\(/{on=1; next} on && /^}/{exit} on' "$TEMPLATES" | grep -oE 'Type[A-Za-z]+')
  for name in $names; do
    grep -E "^[[:space:]]+${name}[[:space:]]+DocumentType = \"" "$TEMPLATES" | sed -E 's/.*= "([^"]+)".*/\1/'
  done
}

# table_rows prints "<type>\t<instrument>\t<trigger>\t<consumer>\t<exit>" per row.
table_rows() {
  awk '/^## Balance table/{on=1; next} /^## /{on=0} on && /^\| `/' "$CONTRACT" \
    | awk -F'|' '{for (i = 2; i <= 6; i++) gsub(/^ +| +$/, "", $i); t = $2; gsub(/`/, "", t); print t "\t" $3 "\t" $4 "\t" $5 "\t" $6}'
}

@test "the CLI type list has 23 types, 7 of them legacy" {
  [ "$(cli_types | wc -l | tr -d ' ')" = 23 ] || fail "ValidTypes: $(cli_types | paste -sd' ' -)"
  [ "$(legacy_types | wc -l | tr -d ' ')" = 7 ] || fail "IsLegacyType: $(legacy_types | paste -sd' ' -)"
}

@test "every CLI type has exactly one balance row, and every row names a CLI type" {
  local types rows missing="" extra="" t
  types=$(cli_types)
  rows=$(table_rows | cut -f1)
  for t in $types; do
    [ "$(printf '%s\n' "$rows" | grep -cx "$t")" = 1 ] || missing="$missing $t"
  done
  for t in $rows; do
    printf '%s\n' "$types" | grep -qx "$t" || extra="$extra $t"
  done
  [ -z "$missing$extra" ] || fail "rows missing or repeated:$missing; rows for no CLI type:$extra"
}

@test "every generated type names an instrument, a trigger, a consumer, and an exit" {
  local legacy bad="" type instrument trigger consumer exit
  legacy=$(legacy_types)
  while IFS="$(printf '\t')" read -r type instrument trigger consumer exit; do
    printf '%s\n' "$legacy" | grep -qx "$type" && continue
    if [ -z "$instrument" ] || [ -z "$trigger" ] || [ -z "$consumer" ] || [ -z "$exit" ] || [[ "$instrument" == none* ]]; then
      bad="$bad $type"
    fi
  done < <(table_rows)
  [ -z "$bad" ] || fail "generated types with an incomplete row:$bad"
  [ "$(table_rows | cut -f1 | grep -cvxF "$legacy")" = 16 ] || fail "expected 16 generated rows"
}

@test "every legacy type has no instrument and exits through the review migration batch" {
  local legacy bad="" type instrument trigger consumer exit
  legacy=$(legacy_types)
  while IFS="$(printf '\t')" read -r type instrument trigger consumer exit; do
    printf '%s\n' "$legacy" | grep -qx "$type" || continue
    [ "$instrument" = "none (legacy)" ] && [ "$exit" = "review migration batch" ] || bad="$bad $type"
  done < <(table_rows)
  [ -z "$bad" ] || fail "legacy rows without the legacy instrument or exit:$bad"
}
