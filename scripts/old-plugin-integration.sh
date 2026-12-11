#!/bin/sh
set -eu

# Runs the plugin of an older release against a given Archcore CLI binary: the
# old plugin's MCP integration suite, then its session-start hook over the
# legacy corpus. A failure means the CLI broke a contract that a plugin already
# in the field relies on.
#
# Usage: old-plugin-integration.sh TAG ARCHCORE_BIN [CORPUS_TAG]
#   TAG           release tag whose plugin/ tree is tested, e.g. v0.15.13
#   ARCHCORE_BIN  CLI binary the old plugin runs against
#   CORPUS_TAG    legacy corpus the session-start hook reads; defaults to TAG,
#                 so a release without its own corpus can reuse an older one

tag=${1:?Usage: old-plugin-integration.sh TAG ARCHCORE_BIN}
bin=${2:?Usage: old-plugin-integration.sh TAG ARCHCORE_BIN}

repo=$(cd "$(dirname "$0")/.." && pwd)
case $bin in */*) ;; *) bin=$(command -v "$bin") || { echo "ARCHCORE_BIN not found on PATH: $1" >&2; exit 1; } ;; esac
bin=$(cd "$(dirname "$bin")" && pwd)/$(basename "$bin")
corpus_tag=${3:-$tag}
corpus=$repo/cli/internal/mcp/integration/testdata/legacy-$corpus_tag

[ -x "$bin" ] || { echo "ARCHCORE_BIN is not executable: $bin" >&2; exit 1; }
[ -d "$corpus" ] || { echo "no legacy corpus for $corpus_tag: $corpus" >&2; exit 1; }
[ -f "$repo/plugin/test/helpers/bats-support/load.bash" ] || {
  echo "bats helpers missing: run git submodule update --init" >&2
  exit 1
}

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

git -C "$repo" archive "$tag" plugin/ | tar -x -C "$work"
# The tag's helper submodules are gitlinks, so git archive leaves them empty.
for helper in bats-support bats-assert; do
  rm -rf "$work/plugin/test/helpers/$helper"
  cp -R "$repo/plugin/test/helpers/$helper" "$work/plugin/test/helpers/$helper"
done

echo "== $tag integration suite against $bin"
make -C "$work/plugin" test-integration ARCHCORE_BIN="$bin"

echo "== $tag session-start over the $corpus_tag corpus"
mkdir -p "$work/path" "$work/project"
ln -s "$bin" "$work/path/archcore"
cp -R "$corpus" "$work/project/.archcore"
before=$(cd "$work/project" && find .archcore -type f -exec shasum -a 256 {} + | sort)
output=$(cd "$work/project" && PATH="$work/path:$PATH" CLAUDE_PROJECT_DIR="$work/project" \
  sh "$work/plugin/plugins/archcore/bin/session-start" </dev/null)
after=$(cd "$work/project" && find .archcore -type f -exec shasum -a 256 {} + | sort)

case "$output" in
  *CORPUS:*) ;;
  *) echo "session-start printed no CORPUS line:" >&2; echo "$output" >&2; exit 1 ;;
esac
[ "$before" = "$after" ] || { echo "session-start changed the corpus" >&2; exit 1; }
echo "ok"
