#!/usr/bin/env bats
# Structure test: `archcore update` may not reach the new releases from a CLI
# below 0.10.2, so no skill or README line may offer it without the installer.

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
