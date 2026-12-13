package wiring

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

// The values in this file are what a host filters and budgets on. None of them
// is exercised by installing — a wrong matcher means the host never starts the
// process, and a wrong timeout means it kills one that would have finished.

// TestMCPDocumentTools_CoversEveryNaming: one MCP server reaches a host under
// four names. The in-process fold (cmd.foldToolName) normalizes them after the
// process starts; this matcher decides whether it starts at all, so a spelling
// missing here is a check that silently never runs.
//
// The fold carries a fifth name, OpenCode's "archcore_<tool>". It is absent
// here on purpose: OpenCode is wired by a TypeScript bridge rather than by this
// matcher, so the only effect of adding it would be to rewrite five other
// hosts' configs. See the comment on mcpDocumentTools.
func TestMCPDocumentTools_CoversEveryNaming(t *testing.T) {
	t.Parallel()
	re := regexp.MustCompile("^(" + mcpDocumentTools + ")$")

	prefixes := []string{
		"mcp__archcore__",
		"mcp__plugin_archcore_archcore__",
		"mcp_archcore_",
		"archcore-",
	}
	writeTools := []string{
		"create_document", "update_document", "remove_document",
		"add_relation", "remove_relation",
	}
	for _, prefix := range prefixes {
		for _, tool := range writeTools {
			name := prefix + tool
			t.Run(name, func(t *testing.T) {
				if !re.MatchString(name) {
					t.Errorf("%q does not match the installed matcher", name)
				}
			})
		}
	}

	// Read tools and foreign servers must not match: the post-write checks scan
	// the corpus, so matching a read costs a full scan per call.
	for _, name := range []string{
		"mcp__archcore__get_document",
		"mcp__archcore__list_documents",
		"mcp__archcore__search_documents",
		"mcp__archcore__list_relations",
		"mcp__other__create_document",
		"Write",
	} {
		t.Run("excludes "+name, func(t *testing.T) {
			if re.MatchString(name) {
				t.Errorf("%q matched the document-tool matcher", name)
			}
		})
	}
}

// TestGeminiHooks_TimeoutIsMilliseconds: Gemini is the one host that does not
// measure hook timeouts in seconds. Writing seconds there gives the hook a
// budget a thousand times too small, and nothing about the config looks wrong.
func TestGeminiHooks_TimeoutIsMilliseconds(t *testing.T) {
	base := setupArchcoreDir(t)
	if err := InstallGeminiCLIHooks(base); err != nil {
		t.Fatal(err)
	}

	got := compactFile(t, configPathFor(base, ".gemini/settings.json"))

	for _, want := range []string{
		`"command":"archcore hooks gemini-cli session-start","timeout":3000`,
		`"command":"archcore hooks gemini-cli pre-tool-use","timeout":1000`,
		`"command":"archcore hooks gemini-cli post-tool-use","timeout":3000`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
}

// TestCopilotHooks_TimeoutIsSeconds is the counterpart: everywhere else the
// unit is seconds, and the pre-write budget is deliberately the short one.
func TestCopilotHooks_TimeoutIsSeconds(t *testing.T) {
	base := setupArchcoreDir(t)
	if err := InstallCopilotHooks(base); err != nil {
		t.Fatal(err)
	}

	got := compactFile(t, configPathFor(base, ".github/hooks/archcore.json"))

	for _, want := range []string{
		`"bash":"archcore hooks copilot session-start","timeoutSec":3`,
		`"timeoutSec":1`, // pre-tool-use blocks the user, so it is the short one
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
}

func TestGeminiBeforeToolMatcher(t *testing.T) {
	base := setupArchcoreDir(t)
	path := seedConfig(t, base, ".gemini/settings.json", `{"hooks":{"BeforeTool":[{"matcher":"write_file","hooks":[{"type":"command","command":"archcore hooks gemini-cli pre-tool-use"}]}]}}`)
	if err := InstallGeminiCLIHooks(base); err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Hooks struct{ BeforeTool []hookMatcherGroup }
	}
	if err := json.Unmarshal([]byte(compactFile(t, path)), &cfg); err != nil {
		t.Fatal(err)
	}
	groups := cfg.Hooks.BeforeTool
	if len(groups) != 1 || len(groups[0].Hooks) != 1 || groups[0].Hooks[0].Command != "archcore hooks gemini-cli pre-tool-use" {
		t.Fatalf("unexpected installed hooks: %+v", groups)
	}
	re := regexp.MustCompile(groups[0].Matcher)
	for name, want := range map[string]bool{"write_file": true, "replace": true, "read_file": false, "mcp_other_replace": false} {
		if re.MatchString(name) != want {
			t.Errorf("matcher %q for %s, want %v", re, name, want)
		}
	}
}

func TestGeminiMixedLegacyGroupRunsEachCommandOnce(t *testing.T) {
	base := setupArchcoreDir(t)
	const mixed = `{"matcher":"write_file","hooks":[{"command":"archcore hooks gemini-cli pre-tool-use","timeout":1500},{"command":"custom"}]}`
	path := seedConfig(t, base, ".gemini/settings.json", `{"hooks":{"BeforeTool":[`+mixed+`]}}`)
	for range 2 {
		if err := InstallGeminiCLIHooks(base); err != nil {
			t.Fatal(err)
		}
		data := compactFile(t, path)
		if !strings.Contains(data, mixed) {
			t.Fatalf("changed mixed group: %s", data)
		}
		var cfg struct {
			Hooks struct{ BeforeTool []hookMatcherGroup }
		}
		if err := json.Unmarshal([]byte(data), &cfg); err != nil {
			t.Fatal(err)
		}
		groups := cfg.Hooks.BeforeTool
		if len(groups) != 2 || groups[1].Matcher != "^replace$" || len(groups[1].Hooks) != 1 ||
			groups[1].Hooks[0].Command != "archcore hooks gemini-cli pre-tool-use" {
			t.Fatalf("expected one additional replace hook: %+v", groups)
		}
	}
}
