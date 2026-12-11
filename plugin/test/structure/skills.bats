#!/usr/bin/env bats
# Structure tests: validate skill files

setup() {
  load '../helpers/common'
  common_setup
}

@test "exactly the four v2 skills ship a SKILL.md" {
  local count
  count=$(find "$PLUGIN_ROOT/skills" -name "SKILL.md" | wc -l | tr -d ' ')
  [ "$count" -eq 4 ]
  for s in init plan document review; do
    [ -f "$PLUGIN_ROOT/skills/$s/SKILL.md" ] || fail "missing skills/$s/SKILL.md"
  done
}

@test "every skill has name: in frontmatter" {
  local missing=""
  for skill in "$PLUGIN_ROOT"/skills/*/SKILL.md; do
    if ! head -10 "$skill" | grep -q '^name:'; then
      missing="$missing $(basename "$(dirname "$skill")")"
    fi
  done
  [ -z "$missing" ] || fail "Skills missing name: $missing"
}

@test "every skill has description: in frontmatter" {
  local missing=""
  for skill in "$PLUGIN_ROOT"/skills/*/SKILL.md; do
    if ! head -10 "$skill" | grep -q '^description:'; then
      missing="$missing $(basename "$(dirname "$skill")")"
    fi
  done
  [ -z "$missing" ] || fail "Skills missing description: $missing"
}

# The Agent Skills spec caps description at 1024 characters. Copilot CLI refuses
# to load a longer skill, and awesome-copilot's lint gate rejects the plugin.
@test "every skill description fits the Agent Skills 1024-character limit" {
  local long="" skill len
  for skill in "$PLUGIN_ROOT"/skills/*/SKILL.md; do
    len=$(awk '/^---$/{n++; next} n==1' "$skill" \
      | awk '/^description:/{d=1; sub(/^description:[ ]*/, ""); print; next} d && /^[a-zA-Z_-]+:/{d=0} d' \
      | tr -d '\n' | sed -e 's/^"//' -e 's/"$//' | LC_ALL=C.UTF-8 wc -m | tr -d ' ')
    [ "$len" -le 1024 ] || long="$long $(basename "$(dirname "$skill")")=$len"
  done
  [ -z "$long" ] || fail "skill descriptions over 1024 characters:$long"
}

@test "skill name matches directory name" {
  local mismatches=""
  for skill in "$PLUGIN_ROOT"/skills/*/SKILL.md; do
    local dir_name
    dir_name=$(basename "$(dirname "$skill")")
    local skill_name
    skill_name=$(head -10 "$skill" | grep '^name:' | sed 's/^name:[[:space:]]*//')
    if [ "$dir_name" != "$skill_name" ]; then
      mismatches="$mismatches $dir_name(=$skill_name)"
    fi
  done
  [ -z "$mismatches" ] || fail "Mismatched names: $mismatches"
}

@test "no duplicate skill names" {
  local dupes
  dupes=$(for skill in "$PLUGIN_ROOT"/skills/*/SKILL.md; do
    head -10 "$skill" | grep '^name:' | sed 's/^name:[[:space:]]*//'
  done | sort | uniq -d)
  [ -z "$dupes" ] || fail "Duplicate skill names: $dupes"
}

@test "init skill calls init_project before operating on uninitialized projects" {
  grep -q "mcp__archcore__init_project" "$PLUGIN_ROOT/skills/init/SKILL.md" \
    || fail "init/SKILL.md must instruct the agent to call mcp__archcore__init_project for uninitialized projects"
}

@test "init skill documents the archcore init CLI recovery path" {
  # With /archcore:help retired, init is where a user lands when MCP tools
  # fail; it must explain how to install the CLI and wire the project with
  # `archcore init`. This is the MCP-unavailable fallback (distinct from the
  # in-session init_project call used when MCP works but .archcore/ is empty).
  grep -q 'archcore init' "$PLUGIN_ROOT/skills/init/SKILL.md" \
    || fail "init/SKILL.md must include 'archcore init' recovery instruction"
}
