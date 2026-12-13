#!/bin/sh
# Exercise both installers offline, including a rollback and a second upgrade.
# Run both installers only on formats that both versions can edit.
set -eu
old=${1:?Usage: host-config-compatibility.sh OLD_CLI NEW_CLI}
new=${2:?Usage: host-config-compatibility.sh OLD_CLI NEW_CLI}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/path" "$work/home"

install_host() {
  # Keep the user's host clients, credentials and plugin registries out of init.
  env -i HOME="$work/home" PATH="$work/path" DO_NOT_TRACK=1 ARCHCORE_TELEMETRY_OPTOUT=1 \
    "$1" init --project "$project" --yes --agent "$host" >"$work/log" 2>&1 || {
    cat "$work/log" >&2
    exit 1
  }
  test -s "$project/.archcore/settings.json"
  test -z "$(find "$project" -name '*.bak' -print)"
  grep -q 'keep-this-setting' "$project/opencode.json"
  grep -q 'keep-this-setting' "$project/.codex/config.toml"
  case "$host" in
    opencode) grep -q '"archcore"' "$project/opencode.json" ;;
    codex-cli) test "$(grep -Fxc '[mcp_servers.archcore]' "$project/.codex/config.toml")" = 1 ;;
    claude-code|copilot) grep -q '"archcore"' "$project/.mcp.json" ;;
    cursor) grep -q '"archcore"' "$project/.cursor/mcp.json" ;;
    gemini-cli) grep -q '"archcore"' "$project/.gemini/settings.json" ;;
    roo-code) grep -q '"archcore"' "$project/.roo/mcp.json" ;;
    cline) grep -q '<!-- archcore:start -->' "$project/AGENTS.md" ;;
  esac
  (cd "$project" && find . -type f -exec shasum -a 256 {} +) >"$work/hashes"
  sort "$work/hashes" >"$work/$2"
}

for host in claude-code cline codex-cli copilot cursor gemini-cli opencode roo-code; do
  echo "Checking $host"
  project="$work/$host"
  mkdir -p "$project/.codex"
  echo '{"mcp":{"keep-this-setting":{"type":"local","command":["echo"],"enabled":false}}}' >"$project/opencode.json"
  printf '%s\n' '[mcp_servers.keep-this-setting]' 'command = "echo"' >"$project/.codex/config.toml"
  install_host "$old" before
  install_host "$new" upgraded
  install_host "$old" rollback
  install_host "$new" repeated
  diff -u "$work/before" "$work/rollback"
  diff -u "$work/upgraded" "$work/repeated"
done

# A rollback can keep the existing wiring. Never run a JSON-only installer
# over JSONC, or one that recognizes only unquoted Codex table names here.
project="$work/keep-wiring"
mkdir -p "$project/.codex"
printf '%s\n' '{// keep' '"mcp":{"archcore":{"type":"local","command":["archcore","mcp"]}},}' >"$project/opencode.json"
printf '%s\n' '[mcp_servers."archcore"]' 'command = "archcore"' 'args = ["mcp"]' >"$project/.codex/config.toml"
(
  cd "$project"
  shasum -a 256 opencode.json .codex/config.toml >"$work/original"
)
env -i HOME="$work/home" PATH="$work/path" DO_NOT_TRACK=1 ARCHCORE_TELEMETRY_OPTOUT=1 \
  "$new" init --project "$project" --yes --agent opencode --agent codex-cli
env -i HOME="$work/home" PATH="$work/path" DO_NOT_TRACK=1 ARCHCORE_TELEMETRY_OPTOUT=1 \
  "$old" status --project "$project"
(cd "$project" && shasum -a 256 -c "$work/original")

# A shared config can live outside the project. A broken target must stay
# private, and repairing it must allow the next init to use the same link.
project="$work/linked"
mkdir -p "$project/.cursor"
ln -s ../../cursor.json "$project/.cursor/hooks.json"
ln -s ../shared.jsonc "$project/opencode.json"
printf '%s\n' 'invalid private config' >"$work/invalid"
cp "$work/invalid" "$work/cursor.json"
cp "$work/invalid" "$work/shared.jsonc"
init_linked() {
  env -i HOME="$work/home" PATH="$work/path" DO_NOT_TRACK=1 ARCHCORE_TELEMETRY_OPTOUT=1 \
    "$new" init --project "$project" --yes --agent cursor --agent opencode >"$work/log" 2>&1
  test -L "$project/.cursor/hooks.json"
  test -L "$project/opencode.json"
  test -z "$(find "$project" -name '*.bak' -print)"
}
init_linked
grep -Fq "cannot reset invalid config $project/.cursor/hooks.json" "$work/log"
grep -Fq "cannot reset invalid config $project/opencode.json" "$work/log"
cmp "$work/invalid" "$work/cursor.json"
cmp "$work/invalid" "$work/shared.jsonc"
echo '{"version":1,"hooks":{},"extra":"keep-this-setting"}' >"$work/cursor.json"
printf '%s\n' '{// keep-this-comment' '"theme":"keep-this-setting",}' >"$work/shared.jsonc"
init_linked
grep -q 'archcore hooks cursor' "$work/cursor.json"
grep -q '"archcore"' "$work/shared.jsonc"
grep -q '// keep-this-comment' "$work/shared.jsonc"
for file in "$work/cursor.json" "$work/shared.jsonc"; do
  grep -q 'keep-this-setting' "$file"
done
