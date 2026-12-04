#!/usr/bin/env bats
# Structure test: a CLI below 0.10.2 cannot self-update, so no skill or README
# line may offer `archcore update` without the installer beside it.

setup() {
  load '../helpers/common'
  common_setup
}

@test "every archcore update hint names the installer" {
  local hits bad
  hits=$(grep -rn 'archcore update' "$PLUGIN_ROOT/skills" "$REPO_ROOT/README.md")
  [ -n "$hits" ] || fail "no hint found — the scan paths are wrong"
  bad=$(printf '%s\n' "$hits" | grep -vE 'install\.sh|docs\.archcore\.ai/start/install') || true
  [ -z "$bad" ] || fail "hints without the installer:
$bad"
}
