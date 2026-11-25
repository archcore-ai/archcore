#!/usr/bin/env bats
# The prd Falsification section: plugin contract and CLI template agree on the labels.

setup() {
  load '../helpers/common'
  common_setup
  CONTRACT="$PLUGIN_ROOT/skills/_shared/prd-contract.md"
  CLI_ROOT="$BATS_TEST_DIRNAME/../../../cli"
}

@test "prd-contract lists Falsification as mandatory section 5 with the four labels" {
  grep -Eq '^5\. \*\*Falsification\*\*' "$CONTRACT" || { fail "item 5 is not Falsification"; return 1; }
  local label
  for label in Threshold Segment Behavior Timeframe; do
    grep -Fq "\`$label:\`" "$CONTRACT" || { fail "contract lacks label $label"; return 1; }
  done
}

@test "the ownership table has the Falsification row" {
  grep -Eq '^\| The condition that would prove the outcome wrong \| `prd` \| Falsification \|' "$CONTRACT" || { fail "ownership row missing"; return 1; }
}

@test "the CLI prd template carries the same labels" {
  local label
  for label in Threshold Segment Behavior Timeframe; do
    grep -Fq "$label:" "$CLI_ROOT/templates/templates.go" || { fail "template lacks $label"; return 1; }
    grep -Fq "$label" "$CLI_ROOT/internal/advisory/precision.go" || { fail "advisory lacks $label"; return 1; }
  done
  grep -Fq 'SectionFalsification' "$CLI_ROOT/templates/precision.go" || { fail "precision.go lacks SectionFalsification"; return 1; }
}
