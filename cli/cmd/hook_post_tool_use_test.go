package cmd

import (
	"fmt"
	"strings"
	"testing"

	"archcore-cli/internal/wiring"
)

// Case names mirror check-cascade.bats, validate-archcore.bats and
// check-precision.bats in the plugin.

func mcpPayload(tool, docPath string) *hookPayload {
	return decodeHookPayload(strings.NewReader(
		fmt.Sprintf(`{"tool_name":%q,"tool_input":{"path":%q}}`, tool, docPath)))
}

// TestPostToolUse_NeverDenies: the tool has already run. A deny here would be a
// confusing non-zero exit that blocks nothing.
func TestPostToolUse_NeverDenies(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeArchcoreDoc(t, base, "knowledge/a.adr.md", "---\ntitle: \"A\"\nstatus: draft\n---\n\nShort.\n")

	dec := postToolUseHandler(bg(), postReq(t, base, "mcp__archcore__update_document", ".archcore/knowledge/a.adr.md"))

	if dec.deny {
		t.Error("post-write check produced a deny")
	}
}

// TestPostToolUse_IgnoresForeignTools: an unrelated tool call is not ours to
// comment on.
func TestPostToolUse_IgnoresForeignTools(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)

	for _, tool := range []string{"Write", "mcp__other__create_document", "Bash"} {
		t.Run(tool, func(t *testing.T) {
			dec := postToolUseHandler(bg(), postReq(t, base, tool, ".archcore/knowledge/a.adr.md"))
			if dec.context != "" {
				t.Errorf("produced context %q, want none", dec.context)
			}
		})
	}
}

// TestPostToolUse_ReachesThroughEveryMCPNaming: one server, four spellings.
func TestPostToolUse_ReachesThroughEveryMCPNaming(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeArchcoreDoc(t, base, "knowledge/a.adr.md", "---\ntitle: \"A\"\nstatus: draft\n---\n\nToo short to pass.\n")

	for _, tool := range []string{
		"mcp__archcore__create_document",
		"mcp__plugin_archcore_archcore__create_document",
		"archcore-create_document",
		"mcp_archcore_create_document",
	} {
		t.Run(tool, func(t *testing.T) {
			dec := postToolUseHandler(bg(), postReq(t, base, tool, ".archcore/knowledge/a.adr.md"))
			if !strings.Contains(dec.context, "Precision") {
				t.Errorf("did not reach the precision check; context=%q", dec.context)
			}
		})
	}
}

func TestCascadeAdvisory(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		tool     string
		relation string
		wantText string
	}{
		{name: "implements is reported", tool: "mcp__archcore__update_document", relation: "implements", wantText: "impl.plan.md"},
		{name: "depends_on is reported", tool: "mcp__archcore__update_document", relation: "depends_on", wantText: "impl.plan.md"},
		{name: "extends is reported", tool: "mcp__archcore__update_document", relation: "extends", wantText: "impl.plan.md"},
		{name: "supports is ignored", tool: "mcp__archcore__update_document", relation: "supports"},
		{name: "contradicts is ignored", tool: "mcp__archcore__update_document", relation: "contradicts"},
		{name: "supersedes is ignored", tool: "mcp__archcore__update_document", relation: "supersedes"},
		{name: "related is ignored", tool: "mcp__archcore__update_document", relation: "related"},
		{name: "create_document does not cascade", tool: "mcp__archcore__create_document", relation: "implements"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := setupArchcoreDir(t)
			manifest := fmt.Sprintf(
				`{"version":1,"files":{},"relations":[{"source":"impl.plan.md","target":"base.adr.md","type":%q}]}`,
				tt.relation)
			writeArchcoreDoc(t, base, ".sync-state.json", manifest)

			got := cascadeAdvisory(base, tt.tool, ".archcore/base.adr.md")

			if tt.wantText == "" {
				if got != "" {
					t.Errorf("cascadeAdvisory = %q, want empty", got)
				}
				return
			}
			if !strings.Contains(got, tt.wantText) {
				t.Errorf("cascadeAdvisory missing %q:\n%s", tt.wantText, got)
			}
			// The plugin's palette is being redesigned; the CLI must not name a
			// command it does not own.
			if strings.Contains(got, "/archcore:") {
				t.Errorf("cascade names a plugin command:\n%s", got)
			}
		})
	}
}

func TestCascadeAdvisory_SilentWithoutManifest(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	if got := cascadeAdvisory(base, "mcp__archcore__update_document", ".archcore/a.adr.md"); got != "" {
		t.Errorf("cascadeAdvisory = %q, want empty", got)
	}
}

// TestValidationAdvisory_CapsAndCounts: five findings, then a count. A wall of
// issues reads as noise.
func TestValidationAdvisory_CapsAndCounts(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	for i := range 8 {
		writeArchcoreDoc(t, base, fmt.Sprintf("knowledge/bad-%d.adr.md", i), "no frontmatter at all\n")
	}

	got := validationAdvisory(base)

	// The literal, not maxValidationIssues: comparing rendered output against the
	// constant follows it wherever it moves, so changing the budget failed nothing.
	const budget = 5
	if n := strings.Count(got, "\n  - "); n != budget {
		t.Errorf("listed %d issues, want the %d-issue budget:\n%s", n, budget, got)
	}
	if !strings.Contains(got, "more — run archcore doctor") {
		t.Errorf("truncated list should name the remainder:\n%s", got)
	}
}

func TestValidationAdvisory_SilentWhenClean(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeArchcoreDoc(t, base, "knowledge/ok.adr.md", "---\ntitle: \"OK\"\nstatus: draft\n---\n\nBody.\n")

	if got := validationAdvisory(base); got != "" {
		t.Errorf("validationAdvisory = %q, want empty on a clean base", got)
	}
}

// TestCascadeAdvisory_ScenarioDependsOnSpec pins
// scenario-and-journey-advisory-canon.spec constraint 2: a spec edit reaches the
// scenario that illustrates it through the unchanged depends_on cascade.
func TestCascadeAdvisory_ScenarioDependsOnSpec(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeArchcoreDoc(t, base, ".sync-state.json",
		`{"version":1,"files":{},"relations":[{"source":"refund.scenario.md","target":"refund.spec.md","type":"depends_on"}]}`)

	got := cascadeAdvisory(base, "mcp__archcore__update_document", ".archcore/refund.spec.md")

	if !strings.Contains(got, "refund.scenario.md") {
		t.Errorf("cascade does not reach the scenario:\n%s", got)
	}
}

func TestCursorPostToolUseProjectAndPlugin(t *testing.T) {
	dir := t.TempDir()
	prev := toolStampDir
	toolStampDir = func() string { return dir }
	t.Cleanup(func() { toolStampDir = prev })

	base := setupArchcoreDir(t)
	writeArchcoreDoc(t, base, "knowledge/bad.adr.md", "no frontmatter at all\n")
	call := func(name, server, generation, content, id string) bool {
		raw := fmt.Sprintf(`{"conversation_id":"conv","generation_id":%q,"hook_event_name":"afterMCPExecution",
			"tool_name":%q,"mcp_server_name":%q,"tool_use_id":%q,
			"tool_input":{"path":"knowledge/bad.adr.md","content":%q},"result_json":"{}","duration":12}`,
			generation, name, server, id, content)
		req := hookRequest{baseDir: base, dialect: dialectByID(t, "cursor"), event: eventPostToolUse,
			payload: decodeHookPayload(strings.NewReader(raw))}
		return postToolUseHandler(bg(), req).context != ""
	}
	const bare, qualified = "update_document", "mcp__archcore__update_document"
	if call(bare, "archcore", "legacy", "a", "") || !call(qualified, "archcore", "legacy", "a", "") {
		t.Fatal("without project wiring only the qualified launcher call should report")
	}
	if !call(qualified, "archcore", "legacy", "a", "") {
		t.Fatal("a plugin-only call without a tool ID must still fail open")
	}
	if err := wiring.InstallCursorHooks(base); err != nil {
		t.Fatal(err)
	}
	for _, server := range []string{"", "notion"} {
		if call(bare, server, "g1", "a", "") {
			t.Fatalf("reported on an unowned tool from %q", server)
		}
	}
	if !call(bare, "archcore", "g1", "a", "") || call(qualified, "archcore", "g1", "a", "") {
		t.Fatal("project first: expected one advisory")
	}
	if !call(qualified, "archcore", "g1", "b", "") || call(bare, "archcore", "g1", "b", "") {
		t.Fatal("launcher first: another write in the same generation needs its own advisory")
	}
	if !call(bare, "archcore", "g2", "b", "") {
		t.Fatal("new generation suppressed")
	}
	for _, id := range []string{"a", "b"} {
		if !call(bare, "archcore", "g2", "b", id) || call(qualified, "archcore", "g2", "b", id) {
			t.Fatalf("explicit call ID %q should take precedence", id)
		}
	}
}

// TestPostToolUse_AdvisesAfterCreate: a create call names no path, the server
// answers with it. Without the response the advice after a create never printed.
func TestPostToolUse_AdvisesAfterCreate(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeArchcoreDoc(t, base, "knowledge/a.adr.md", "---\ntitle: \"A\"\nstatus: draft\n---\n\nShort.\n")

	raw := `{"tool_name":"mcp__archcore__create_document","tool_input":{"type":"adr","filename":"a","title":"A"},` +
		`"tool_response":[{"type":"text","text":"{\"path\":\".archcore/knowledge/a.adr.md\"}"}]}`
	req := hookRequest{baseDir: base, dialect: hookDialects[0], event: eventPostToolUse, payload: decodeHookPayload(strings.NewReader(raw))}

	if dec := postToolUseHandler(bg(), req); !strings.Contains(dec.context, "missing section") {
		t.Errorf("context = %q, want the missing sections of the created document", dec.context)
	}
}
