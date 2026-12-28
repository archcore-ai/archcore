#!/usr/bin/env bats

setup() {
  load '../helpers/common'
  common_setup
  EXPORT="$WORKSPACE_ROOT/scripts/export-plugin.sh"
  OUTPUT="$BATS_TEST_TMPDIR/published"
}

@test "export preserves every marketplace's runtime subdirectory" {
  run "$EXPORT" "$OUTPUT" 1.2.3
  assert_success
  local catalog source manifest
  for catalog in .agents/plugins/marketplace.json .claude-plugin/marketplace.json .cursor-plugin/marketplace.json; do
    source=$(jq -r '.plugins[0].source | if type == "object" then .path else . end' "$OUTPUT/$catalog")
    [ "$source" = './plugins/archcore' ] || fail "$catalog changed its public runtime path"
  done
  for manifest in .claude-plugin .cursor-plugin .codex-plugin .plugin; do
    [ -f "$OUTPUT/plugins/archcore/$manifest/plugin.json" ] || fail "missing $manifest"
  done
}

@test "export preserves runtime executables, branding, MCP configs and public docs" {
  run "$EXPORT" "$OUTPUT" 1.2.3
  assert_success
  [ -x "$OUTPUT/plugins/archcore/bin/session-start" ]
  [ -x "$OUTPUT/plugins/archcore/bin/cli-gte" ]
  local path
  for path in assets/icon.png assets/logo.png .claude.mcp.json .codex.mcp.json hooks/copilot.hooks.json; do
    [ -f "$OUTPUT/plugins/archcore/$path" ] || fail "missing $path"
  done
  for path in docs/TERMS.md docs/cursor.mcp.example.json README.md LICENSE NOTICE SECURITY.md; do
    [ -f "$OUTPUT/$path" ] || fail "missing $path"
  done
}

@test "export excludes both component source trees and development context" {
  run "$EXPORT" "$OUTPUT" 1.2.3
  assert_success
  [ ! -e "$OUTPUT/cli" ]
  [ ! -e "$OUTPUT/plugin" ]
  [ ! -e "$OUTPUT/.github" ]
  [ ! -e "$OUTPUT/.gitmodules" ]
  local forbidden
  forbidden=$(find "$OUTPUT" \( -name .archcore -o -name AGENTS.md -o -name CLAUDE.md -o -name .mcp.json -o -name test \) -print)
  [ -z "$forbidden" ] || fail "development files leaked: $forbidden"
}

@test "export refuses to overwrite an existing destination" {
  mkdir -p "$OUTPUT"
  printf 'keep me\n' > "$OUTPUT/keep"
  run "$EXPORT" "$OUTPUT" 1.2.3
  assert_failure
  assert_output --partial 'must be empty'
  [ "$(cat "$OUTPUT/keep")" = 'keep me' ]
}

@test "export rejects nested Archcore context inside otherwise shipped runtime" {
  local fixture="$BATS_TEST_TMPDIR/fixture"
  mkdir -p "$fixture/scripts" "$fixture/plugin" "$fixture/docs"
  cp "$EXPORT" "$fixture/scripts/export-plugin.sh"
  cp "$WORKSPACE_ROOT/LICENSE" "$WORKSPACE_ROOT/NOTICE" "$WORKSPACE_ROOT/README.md" "$WORKSPACE_ROOT/SECURITY.md" "$fixture/"
  local path
  for path in .agents .claude-plugin .cursor-plugin plugins docs; do
    cp -R "$REPO_ROOT/$path" "$fixture/plugin/"
  done
  mkdir -p "$fixture/plugin/plugins/archcore/nested/.archcore"
  printf 'internal context\n' > "$fixture/plugin/plugins/archcore/nested/.archcore/leak.md"
  run "$fixture/scripts/export-plugin.sh" "$OUTPUT" 1.2.3
  assert_failure
  assert_output --partial 'Development files found'
  assert_output --partial 'nested/.archcore'
}

# Every host clones the exported tree on each plugin update, and Codex and the
# Archcore CLI give a host command 30 s; media in the tree is what outgrew that.
@test "export stays small enough for a host to clone on a slow link" {
  run "$EXPORT" "$OUTPUT" 1.2.3
  assert_success
  [ ! -e "$OUTPUT/docs/promo.gif" ] || fail "docs/promo.gif reached the exported tree"
  local kb
  kb=$(du -sk "$OUTPUT" | cut -f1)
  [ "$kb" -le 2048 ] || fail "exported tree is ${kb} KB, over the 2048 KB budget"
}

@test "export leaves out the OpenCode package, which ships through npm" {
  run "$EXPORT" "$OUTPUT" 1.2.3
  assert_success
  [ ! -e "$OUTPUT/plugins/opencode" ] || fail "plugins/opencode reached the exported plugin tree"
}

@test "export refuses a destination symlink without writing through it" {
  local target="$BATS_TEST_TMPDIR/target"
  mkdir -p "$target"
  ln -s "$target" "$OUTPUT"
  run "$EXPORT" "$OUTPUT" 1.2.3
  assert_failure
  assert_output --partial 'must not be a symlink'
  [ -z "$(ls -A "$target")" ]
}

@test "export writes the release version into all four manifests and nothing else" {
  run "$EXPORT" "$OUTPUT" 1.2.3
  assert_success
  local host source exported
  for host in .claude-plugin .cursor-plugin .codex-plugin .plugin; do
    source="$PLUGIN_ROOT/$host/plugin.json"
    exported="$OUTPUT/plugins/archcore/$host/plugin.json"
    [ "$(jq -r .version "$exported")" = '1.2.3' ] || fail "$host was not stamped"
    diff <(grep -v '^  "version"' "$source") <(grep -v '^  "version"' "$exported") \
      || fail "$host changed beyond its version line"
  done
}

@test "export refuses a missing or non-MAJOR.MINOR.PATCH version before writing" {
  run "$EXPORT" "$OUTPUT"
  assert_failure
  local version
  for version in v1.2.3 1.2 1.2.3-rc.1 01.2.3; do
    run "$EXPORT" "$OUTPUT" "$version"
    assert_failure
    assert_output --partial 'Version must be MAJOR.MINOR.PATCH'
  done
  [ ! -e "$OUTPUT" ]
}

# Under a root plugin.json, Copilot CLI ignores .plugin/plugin.json and reads
# hooks, agents and commands only from com.github.copilot/ (measured on Copilot
# CLI 1.0.94). awesome-copilot rejects any other top-level manifest field.
@test "export builds the Agent Plugins v1.0.0 package for the Copilot marketplace" {
  run "$EXPORT" "$OUTPUT" 1.2.3
  assert_success
  local pkg="$OUTPUT/plugins/archcore-copilot"
  [ "$(jq -r '."$schema"' "$pkg/plugin.json")" = 'https://agent-plugins.org/schemas/1.0.0/plugin.schema.json' ] \
    || fail "plugin.json lacks the Agent Plugins 1.0.0 \$schema"
  [ "$(jq -r .version "$pkg/plugin.json")" = '1.2.3' ] || fail "plugin.json was not stamped"
  [ "$(jq -r .name "$pkg/plugin.json")" = 'archcore' ] || fail "plugin name changed"
  local extra
  extra=$(jq -r 'keys[] | select(IN("$schema","name","version","description","author","homepage","repository","license","keywords","extensions") | not)' "$pkg/plugin.json")
  [ -z "$extra" ] || fail "fields outside Agent Plugins 1.0.0: $extra"
  cmp -s "$pkg/com.github.copilot/hooks/hooks.json" "$OUTPUT/plugins/archcore/hooks/copilot.hooks.json" \
    || fail "the Copilot hooks file differs from hooks/copilot.hooks.json"
  [ -n "$(find "$pkg/com.github.copilot/agents" -name '*.agent.md')" ] || fail "no Copilot agents"
  [ -f "$pkg/com.github.copilot/commands/init.md" ] || fail "no command wrappers"
  [ -f "$pkg/skills/init/SKILL.md" ] && [ -f "$pkg/skills/_shared/relation-authoring.md" ] || fail "skills incomplete"
  [ -x "$pkg/bin/session-start" ] || fail "hook scripts lost their executable bit"
  # No MCP for Copilot from the plugin (copilot-mcp-architecture.adr), and no
  # other host's manifest that Copilot could fall back to.
  [ ! -e "$pkg/mcp.json" ] && [ ! -e "$pkg/.mcp.json" ] || fail "the Copilot package ships an MCP config"
  [ -z "$(find "$pkg" -name 'plugin.json' -path '*/.*/*')" ] || fail "a host manifest directory leaked into the package"
}
