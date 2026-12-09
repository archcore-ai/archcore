#!/bin/sh
set -eu

# Builds the legacy compatibility corpus with a given Archcore CLI. The fixture
# under cli/internal/mcp/integration/testdata/legacy-v0.15.13 is the output of
# the v0.15.13 binary, so it does not depend on this branch's code.
#
# Usage: build-legacy-corpus.sh ARCHCORE_BIN OUT_DIR
#   OUT_DIR receives the contents of the generated .archcore/ directory.
#   An existing OUT_DIR is replaced.

bin=${1:?Usage: build-legacy-corpus.sh ARCHCORE_BIN OUT_DIR}
out=${2:?Usage: build-legacy-corpus.sh ARCHCORE_BIN OUT_DIR}

# The calls run from another directory, so the binary is resolved to an absolute path first.
case $bin in */*) ;; *) bin=$(command -v "$bin") || { echo "ARCHCORE_BIN not found on PATH: $1" >&2; exit 1; } ;; esac
bin=$(cd "$(dirname "$bin")" && pwd)/$(basename "$bin")

command -v jq >/dev/null 2>&1 || { echo "jq not found" >&2; exit 1; }

root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT

(cd "$root" && "$bin" init --yes >/dev/null)

# One server process per call keeps the writes sequential: the server handles
# concurrent requests out of order.
call() {
  tool=$1
  args=$2
  reply=$(
    printf '%s\n%s\n%s\n' \
      '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"build-legacy-corpus","version":"0"}}}' \
      '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
      "$(jq -cn --arg tool "$tool" --argjson args "$args" '{jsonrpc:"2.0",id:2,method:"tools/call",params:{name:$tool,arguments:$args}}')" |
      (cd "$root" && "$bin" mcp 2>/dev/null) | jq -c 'select(.id==2)'
  )
  # Exactly one reply with a result object, no protocol error and no tool error
  # lets the build go on. The slurped length keeps an empty stream a failure on jq 1.6.
  verdict=$(printf '%s\n' "$reply" | jq -rs 'if length == 1 and (.[0] | type) == "object" and (.[0].error == null) and (.[0].result | type) == "object" and ((.[0].result.isError // false) | not) then "ok" else "bad" end' 2>/dev/null) || verdict=bad
  if [ "$verdict" != ok ]; then
    if [ -z "$reply" ]; then
      echo "$tool failed: no reply from the server" >&2
    else
      echo "$tool failed: $(printf '%s\n' "$reply" | jq -sc '.[0] | .error // .result.content[0].text // "unexpected reply"' 2>/dev/null)" >&2
    fi
    exit 1
  fi
}

types="adr rfc rule guide doc spec research evidence scenario task-type cpat prd idea plan rnd journey mrd brd urd brs strs syrs srs"

for t in $types; do
  call create_document "$(jq -cn --arg t "$t" '{type:$t, filename:("acme-"+$t), title:("Acme "+$t+" example")}')"
done

# A spec created with a surface argument documents the v0.15.13 behavior: the
# argument is ignored and no surface key reaches the file.
call create_document '{"type":"spec","filename":"acme-spec-with-surface-argument","title":"Acme spec created with a surface argument","surface":"cli"}'

# Each relation kind appears once.
rel() {
  call add_relation "$(jq -cn --arg s "$1" --arg t "$2" --arg k "$3" '{source:$s, target:$t, type:$k}')"
}
rel acme-spec.spec.md acme-adr.adr.md implements
rel acme-rfc.rfc.md acme-adr.adr.md extends
rel acme-plan.plan.md acme-spec.spec.md depends_on
rel acme-evidence.evidence.md acme-research.research.md supports
rel acme-cpat.cpat.md acme-rule.rule.md contradicts
rel acme-prd.prd.md acme-idea.idea.md supersedes
rel acme-doc.doc.md acme-guide.guide.md related

rm -rf "$out"
mkdir -p "$out"
cp -R "$root/.archcore/." "$out/"
