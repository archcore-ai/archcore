#!/bin/sh
set -eu

repo_root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd)
source_root="$repo_root/plugin"
output=${1:?Usage: export-plugin.sh OUTPUT_DIRECTORY VERSION}
version=${2:?Usage: export-plugin.sh OUTPUT_DIRECTORY VERSION}

if ! printf '%s\n' "$version" | grep -Eq '^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; then
  echo "Version must be MAJOR.MINOR.PATCH: $version" >&2
  exit 1
fi

if [ -L "$output" ]; then
  echo "Output directory must not be a symlink: $output" >&2
  exit 1
fi
mkdir -p "$output"
if [ -n "$(ls -A "$output")" ]; then
  echo "Output directory must be empty: $output" >&2
  exit 1
fi

for directory in .agents .claude-plugin .cursor-plugin plugins; do
  cp -R "$source_root/$directory" "$output/$directory"
done
# Claude Code writes the mod's type declarations and a tsconfig.json into a plugin
# it loads from a development directory; they describe one local build, not the release.
rm -rf "$output/plugins/archcore/.claude-plugin/types" "$output/plugins/archcore/tsconfig.json"
# @archcore/opencode-plugin ships through npm (the publish-opencode job of
# release.yml), not through this tree, so its sources and pack output stay out.
rm -rf "$output/plugins/opencode"
mkdir -p "$output/docs"
for file in TERMS.md cursor.mcp.example.json; do
  cp "$source_root/docs/$file" "$output/docs/$file"
done
cp "$repo_root/README.md" "$output/README.md"
# docs/promo.gif stays out: hosts clone this tree on every plugin update, and
# README.md loads the GIF from the dev branch instead.
for file in LICENSE NOTICE SECURITY.md; do
  cp "$repo_root/$file" "$output/$file"
done

# The release tag is the only version source: dev manifests carry 0.0.0, and
# only the top-level version line changes, so the rest stays byte-identical.
for host in .claude-plugin .cursor-plugin .codex-plugin .plugin; do
  manifest="$output/plugins/archcore/$host/plugin.json"
  sed 's/^  "version": "[^"]*"/  "version": "'"$version"'"/' "$manifest" > "$manifest.tmp"
  mv "$manifest.tmp" "$manifest"
  if [ "$(jq -r .version "$manifest")" != "$version" ]; then
    echo "Version was not written to $manifest" >&2
    exit 1
  fi
done

# Agent Plugins v1.0.0 package for the GitHub Copilot marketplace (awesome-copilot).
# Under a root plugin.json, Copilot CLI ignores .plugin/plugin.json and reads its
# hooks, agents and commands only from the com.github.copilot/ namespace
# directory (measured on Copilot CLI 1.0.94), so this is a separate folder built
# from the stamped runtime above. It ships no mcp.json: Copilot gets MCP from
# project wiring (copilot-mcp-architecture.adr).
copilot="$output/plugins/archcore-copilot"
mkdir -p "$copilot/com.github.copilot/hooks"
cp -R "$output/plugins/archcore/skills" "$output/plugins/archcore/bin" "$copilot/"
cp -R "$output/plugins/archcore/copilot-agents" "$copilot/com.github.copilot/agents"
cp -R "$output/plugins/archcore/commands" "$copilot/com.github.copilot/commands"
cp "$output/plugins/archcore/hooks/copilot.hooks.json" "$copilot/com.github.copilot/hooks/hooks.json"
jq '{"$schema": "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
     name, version, description, author, repository, license}' \
  "$output/plugins/archcore/.plugin/plugin.json" > "$copilot/plugin.json"
if [ "$(jq -r .version "$copilot/plugin.json")" != "$version" ]; then
  echo "Version was not written to $copilot/plugin.json" >&2
  exit 1
fi

forbidden=$(find "$output" \( -type l -o -name .archcore -o -name AGENTS.md -o -name CLAUDE.md \
  -o -name .mcp.json -o -name .git -o -name .gitmodules -o -name .github \
  -o -name .claude -o -name .codex -o -name reference-materials -o -name test \) -print)
if [ -n "$forbidden" ]; then
  printf 'Development files found in plugin distribution:\n%s\n' "$forbidden" >&2
  exit 1
fi

pattern='\.archcore/(plugin|knowledge|vision|experience)/[a-zA-Z0-9_-]+\.(adr|spec|prd|plan|idea|rule|guide|doc|task-type|cpat|rfc|rnd|research|evidence|mrd|brd|urd|brs|strs|syrs|srs)\.md'
if grep -rEn "$pattern" "$output/plugins/archcore" "$output/README.md" \
    | grep -v -E '\.archcore/auth/jwt-strategy\.adr\.md' | grep .; then
  echo "Plugin distribution references internal project documents" >&2
  exit 1
fi

printf 'Plugin distribution: %s\n' "$output"
