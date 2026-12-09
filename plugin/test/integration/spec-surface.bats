#!/usr/bin/env bats
# Real CLI, stdio MCP, and temporary storage. Pins the parity of the spec
# surface profiles between the CLI template (the canon) and the table in
# skills/_shared/spec-contract.md. A CLI without the surface parameter runs the
# degrade path instead: the call succeeds and the key is absent.

setup() {
  load '../helpers/common'
  load '../helpers/mcp'
  common_setup
  CONTRACT="$PLUGIN_ROOT/skills/_shared/spec-contract.md"
  mcp_start
  mcp_call tools/list '{}'
  SURFACE_SUPPORTED=$(jq -r '[.tools[] | select(.name == "create_document") | .inputSchema.properties | has("surface")] | any' <<< "$MCP_RESULT")
}

teardown() {
  mcp_stop
}

# contract_rows prints "<value>\t<subsection>|<subsection>..." for each row of
# the Surface profiles table.
contract_rows() {
  awk '/^## Surface profiles/{on=1; next} /^## /{on=0} on && /^\| `/ && !/###/' "$CONTRACT" \
    | awk -F'|' '{v=$2; s=$4; gsub(/[ `]/, "", v); gsub(/^ +| +$/, "", s); gsub(/ · /, "|", s); print v "\t" s}'
}

# surface_headings reads the ### headings under ## Surface from MCP_RESULT.content.
surface_headings() {
  jq -r '.content' <<< "$MCP_RESULT" \
    | awk '/^## /{on=($0 == "## Surface")} on && /^### /{sub(/^### /, ""); print}' | paste -sd'|' -
}

@test "spec-contract lists the five surface values" {
  run contract_rows
  assert_success
  [ "$(printf '%s\n' "$output" | cut -f1 | paste -sd' ' -)" = "behavior interface schema protocol runtime" ] \
    || fail "contract table values: $output"
}

@test "every contract profile matches the CLI template subsections" {
  [ "$SURFACE_SUPPORTED" = true ] || skip "the CLI has no surface parameter; the degrade test covers it"
  local value subsections
  while IFS="$(printf '\t')" read -r value subsections; do
    mcp_tool create_document "$(jq -cn --arg s "$value" '{type:"spec",filename:("p-" + $s),surface:$s}')"
    mcp_assert --arg s "$value" '.surface == $s and (has("warnings") | not)'
    mcp_get "$(jq -r '.path' <<< "$MCP_RESULT")"
    [ "$(surface_headings)" = "$subsections" ] \
      || fail "surface $value: CLI subsections '$(surface_headings)' differ from contract '$subsections'"
  done < <(contract_rows)
}

@test "a spec without surface keeps the six sections and warns missing_surface" {
  mcp_create spec plain
  if [ "$SURFACE_SUPPORTED" = true ]; then
    mcp_assert '[.warnings[].code] == ["missing_surface"]'
  fi
  mcp_get "$MCP_PATH"
  mcp_assert '[.content | split("\n")[] | select(startswith("## ")) | ltrimstr("## ")] == ["Purpose & Scope","Surface","Normative Behavior","Constraints & Invariants","Failure Behavior","Conformance"]'
  mcp_assert '.content | contains("### ") | not'
}

@test "an older CLI accepts surface without an error and writes no key" {
  [ "$SURFACE_SUPPORTED" = false ] || skip "the CLI supports surface; the parity test covers it"
  mcp_tool create_document '{"type":"spec","filename":"degrade","surface":"runtime"}'
  mcp_assert '.path == ".archcore/degrade.spec.md"'
  run grep -c '^surface:' "$MCP_ROOT/.archcore/degrade.spec.md"
  [ "$output" = 0 ] || fail "an older CLI wrote a surface key"
}
