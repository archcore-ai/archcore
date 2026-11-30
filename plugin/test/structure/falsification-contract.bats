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
  done
  grep -Fq 'falsificationLabels' "$CLI_ROOT/internal/advisory/precision.go" || { fail "advisory label list renamed"; return 1; }
  grep -Eq 'falsificationLabels += \[\]string\{"Threshold", "Segment", "Behavior", "Timeframe"\}' "$CLI_ROOT/internal/advisory/precision.go" || { fail "advisory label list differs from the contract"; return 1; }
  grep -Fq '(Threshold|Segment|Behavior|Timeframe)\**' "$CLI_ROOT/internal/advisory/precision.go" || { fail "advisory label pattern differs from the contract"; return 1; }
  grep -Fq 'SectionFalsification' "$CLI_ROOT/templates/precision.go" || { fail "precision.go lacks SectionFalsification"; return 1; }
}

@test "the contract states the digit rule and leaves the section optional for an idea" {
  local text
  text=$(tr '\n' ' ' < "$CONTRACT" | tr -s ' ')
  [[ "$text" == *'`Threshold:` and `Timeframe:` MUST contain a digit.'* ]] || { fail "contract lacks the digit rule"; return 1; }
  [[ "$text" == *'IF a value is unknown, THEN the composing skill MUST write a `[… REQUIRED]` placeholder.'* ]] || { fail "contract lets a model invent a value"; return 1; }
  [[ "$text" == *'An `idea` MAY carry the same section.'* ]] || { fail "contract does not keep the section optional for an idea"; return 1; }
}

@test "the code that implements Falsification cites its ADR" {
  local at
  while IFS='|' read -r file symbol; do
    at=$(grep -B4 -E "$symbol" "$CLI_ROOT/$file")
    [[ "$at" == *'prd-falsification-section.adr'* ]] || { fail "$file: $symbol does not cite prd-falsification-section.adr"; return 1; }
  done <<'SYMBOLS'
internal/advisory/precision.go|^func falsificationFindings
internal/advisory/precision.go|falsificationLabels +=
templates/precision.go|SectionFalsification = SectionRule
templates/templates.go|^func generatePRDTemplate
SYMBOLS
}
