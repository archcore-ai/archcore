SHELL := /bin/sh
REPO_ROOT := $(shell pwd)
WORKSPACE_ROOT := $(abspath ..)
PLUGIN_ROOT := $(REPO_ROOT)/plugins/archcore
PLUGIN_REL := plugins/archcore
BIN_SCRIPTS := $(PLUGIN_REL)/bin/session-start $(PLUGIN_REL)/bin/pre-tool-use $(PLUGIN_REL)/bin/post-tool-use $(PLUGIN_REL)/bin/detect-host $(PLUGIN_REL)/bin/cli-gte $(PLUGIN_REL)/bin/check-references
LIB_SCRIPTS := $(PLUGIN_REL)/bin/lib/normalize-stdin.sh $(PLUGIN_REL)/bin/lib/plugin-cache-guard.sh
ALL_SCRIPTS := $(BIN_SCRIPTS) $(LIB_SCRIPTS)
TEST_SH_SCRIPTS := test/behavioral/gate-bench.sh test/behavioral/review-bench.sh test/behavioral/document-bench.sh test/behavioral/import-bench.sh test/behavioral/skill-bench.sh
TEST_BASH_SCRIPTS := test/helpers/mcp.bash
ARCHCORE_BIN ?= archcore
# Marketplace catalogs stay at repo root; plugin manifests/hooks/mcp live under plugins/archcore/.
JSON_FILES := .agents/plugins/marketplace.json .claude-plugin/marketplace.json .cursor-plugin/marketplace.json \
              $(PLUGIN_REL)/.claude-plugin/plugin.json $(PLUGIN_REL)/.cursor-plugin/plugin.json \
              $(PLUGIN_REL)/.codex-plugin/plugin.json $(PLUGIN_REL)/.plugin/plugin.json $(PLUGIN_REL)/.codex.mcp.json \
              $(PLUGIN_REL)/hooks/hooks.json $(PLUGIN_REL)/hooks/cursor.hooks.json $(PLUGIN_REL)/hooks/codex.hooks.json \
              $(PLUGIN_REL)/hooks/copilot.hooks.json \
              $(PLUGIN_REL)/.claude.mcp.json docs/cursor.mcp.example.json

.PHONY: test test-mod test-opencode test-unit test-structure test-integration test-gate-bench test-review-bench test-document-bench test-import-bench test-skill-bench test-writer-fanout-bench test-edits-bench test-delivery-bench test-matrix-bench test-record-bench test-upkeep-bench test-research-agent test-codex-smoke test-copilot-smoke lint check-json check-perms verify all

all: check-json check-perms lint test

test:
	@command -v bats >/dev/null 2>&1 || { echo "bats-core not found. Install: brew install bats-core"; exit 1; }
	@$(MAKE) --no-print-directory test-opencode
	@PLUGIN_ROOT=$(PLUGIN_ROOT) REPO_ROOT=$(REPO_ROOT) bats test/unit/ test/structure/
	@$(MAKE) --no-print-directory test-mod

# The OpenCode bridge (plugins/opencode/) is TypeScript tested with bun test
# (stack-and-tooling.rule, items 21-22). The pack step runs first, so the
# structure tests in test/structure/opencode-package.bats find its output.
# CI installs Bun, so a missing bun there is a broken runner, not a skip.
test-opencode:
	@if ! command -v bun >/dev/null 2>&1; then \
	  if [ -n "$$CI" ]; then echo "bun not found on a CI runner; the OpenCode bridge tests cannot run"; exit 1; fi; \
	  echo "bun not found, skipping the OpenCode bridge tests"; \
	else \
	  cd plugins/opencode && sh scripts/pack.sh >/dev/null && bun test; \
	fi

# The next-step mod (plugins/archcore/hooks/next-step.tsx) runs in the Claude Code mod runtime;
# its tests run under `claude plugin test` (stack-and-tooling.rule, the Claude Code mod exception).
# One recipe line: each line runs in its own shell, so an `exit 0` on a line of its own
# would not skip the lines after it.
test-mod:
	@if ! command -v claude >/dev/null 2>&1; then \
	  echo "claude not found, skipping the mod tests"; \
	else \
	  report=$$(claude plugin validate $(PLUGIN_ROOT) --json) || { echo "$$report"; exit 1; }; \
	  warnings=$$(echo "$$report" | jq -c '[.. | objects | .warnings? // empty | .[] | select(.path != "bin")]'); \
	  [ "$$warnings" = "[]" ] || { echo "plugin validate warnings: $$warnings"; exit 1; }; \
	  cd $(PLUGIN_ROOT) && claude plugin test .; \
	fi

test-unit:
	@command -v bats >/dev/null 2>&1 || { echo "bats-core not found. Install: brew install bats-core"; exit 1; }
	@PLUGIN_ROOT=$(PLUGIN_ROOT) REPO_ROOT=$(REPO_ROOT) bats test/unit/

test-structure:
	@command -v bats >/dev/null 2>&1 || { echo "bats-core not found. Install: brew install bats-core"; exit 1; }
	@PLUGIN_ROOT=$(PLUGIN_ROOT) REPO_ROOT=$(REPO_ROOT) bats test/structure/

# Requires the installed CLI. No host account or model calls are needed.
test-integration:
	@command -v "$(ARCHCORE_BIN)" >/dev/null 2>&1 || { echo "Install Archcore CLI >= 0.8.4 or set ARCHCORE_BIN"; exit 1; }
	@ARCHCORE_BIN="$(ARCHCORE_BIN)" PLUGIN_ROOT=$(PLUGIN_ROOT) REPO_ROOT=$(REPO_ROOT) bats test/integration/research-vocabulary.bats test/integration/actor-subject-vocabulary.bats test/integration/search-response-shape.bats test/integration/cursor-post-tool-use.bats test/integration/cross-project.bats test/integration/spec-surface.bats

# LLM-in-the-loop sdd.design gate bench (questions, gate state, persistence) — spends model tokens; on demand only, never CI.
test-gate-bench:
	@sh test/behavioral/gate-bench.sh

# LLM-in-the-loop review durable-context bench (created, updated, omitted, questions, plan) — spends model tokens; on demand only, never CI.
test-review-bench:
	@sh test/behavioral/review-bench.sh

# LLM-in-the-loop document-entry bench — spends model tokens; on demand only, never CI.
test-document-bench:
	@sh test/behavioral/document-bench.sh

# LLM-in-the-loop init-entry bench (route, size tier, triage verdict) — spends model tokens; on demand only, never CI.
test-import-bench:
	@sh test/behavioral/import-bench.sh

# LLM-in-the-loop host skill-selection bench — loads the plugin into claude -p; on demand only, never CI.
test-skill-bench:
	@sh test/behavioral/skill-bench.sh

# LLM-in-the-loop writer fan-out bench — spends model tokens; on demand only, never CI. Usage: make test-writer-fanout-bench HOST=claude VARIANT=A
test-writer-fanout-bench:
	@python3 test/behavioral/writer-fanout-bench.py $(HOST) $(VARIANT)

# LLM-in-the-loop update bench for update_document edits — spends model tokens; on demand only, never CI. Usage: make test-edits-bench HOST=claude
test-edits-bench:
	@python3 test/behavioral/edits-bench.py $(HOST)

# LLM-in-the-loop matrix bench (artifacts, questions, entry, plan disposition) — spends model tokens; on demand only, never CI. Usage: make test-matrix-bench [MATRIX_BENCH_SET=holdout|experience] [MATRIX_BENCH_MODEL=claude-haiku-5-5] [MATRIX_BENCH_REPS=3]
test-matrix-bench:
	@python3 test/behavioral/matrix-bench.py run --set $(or $(MATRIX_BENCH_SET),cases)

# LLM-in-the-loop record bench (document type, status, plan form of what the user said) — spends model tokens; on demand only, never CI. Usage: make test-record-bench [RECORD_BENCH_ENTRY=command]
test-record-bench:
	@python3 test/behavioral/record-bench.py run --entry $(or $(RECORD_BENCH_ENTRY),plain)

# LLM-in-the-loop upkeep bench (documents a code change made wrong: corrected, asked about, or left) — spends model tokens; on demand only, never CI. Usage: make test-upkeep-bench [UPKEEP_BENCH_ARGS="--ref REF --model M --reps N"]
test-upkeep-bench:
	@python3 test/behavioral/upkeep-bench.py run $(UPKEEP_BENCH_ARGS)

# Delivery bench: which documents reach an edit's file context. No model calls; read-only MCP calls against ARCHCORE_BIN.
test-delivery-bench:
	@python3 test/behavioral/delivery-bench.py --repo $(WORKSPACE_ROOT) --cli-bin "$(ARCHCORE_BIN)"

# Live model + MCP behavior, explicitly requested and never part of CI.
test-research-agent:
	@command -v "$(ARCHCORE_BIN)" >/dev/null 2>&1 || { echo "Install Archcore CLI >= 0.8.4 or set ARCHCORE_BIN"; exit 1; }
	@ARCHCORE_BIN="$(ARCHCORE_BIN)" PLUGIN_ROOT=$(PLUGIN_ROOT) REPO_ROOT=$(REPO_ROOT) bats test/integration/research-agent.bats

test-codex-smoke:
	@command -v bats >/dev/null 2>&1 || { echo "bats-core not found. Install: brew install bats-core"; exit 1; }
	@PLUGIN_ROOT=$(PLUGIN_ROOT) REPO_ROOT=$(REPO_ROOT) bats test/integration/codex-plugin-smoke.bats

test-copilot-smoke:
	@command -v bats >/dev/null 2>&1 || { echo "bats-core not found. Install: brew install bats-core"; exit 1; }
	@PLUGIN_ROOT=$(PLUGIN_ROOT) REPO_ROOT=$(REPO_ROOT) bats test/integration/copilot-plugin-smoke.bats

lint:
	@command -v shellcheck >/dev/null 2>&1 || { echo "shellcheck not found, skipping"; exit 0; }
	@cd $(PLUGIN_ROOT)/bin && shellcheck -s sh -x $(addprefix $(REPO_ROOT)/,$(ALL_SCRIPTS))
	@shellcheck -s sh $(TEST_SH_SCRIPTS) $(WORKSPACE_ROOT)/scripts/export-plugin.sh $(WORKSPACE_ROOT)/scripts/build-legacy-corpus.sh $(WORKSPACE_ROOT)/scripts/old-plugin-integration.sh plugins/opencode/scripts/pack.sh
	@shellcheck -s bash $(TEST_BASH_SCRIPTS)
	@echo "ShellCheck: all clean"

check-json:
	@fail=0; for f in $(JSON_FILES); do \
	  jq . < "$$f" > /dev/null 2>&1 || { echo "FAIL: $$f is not valid JSON"; fail=1; }; \
	done; \
	[ $$fail -eq 0 ] && echo "JSON: all valid" || exit 1

check-perms:
	@fail=0; for f in $(BIN_SCRIPTS); do \
	  [ -x "$$f" ] || { echo "FAIL: $$f not executable"; fail=1; }; \
	done; \
	[ $$fail -eq 0 ] && echo "Permissions: all OK" || exit 1

verify: all test-integration
	@echo "All checks passed"
