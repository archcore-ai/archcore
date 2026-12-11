package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func acceptedDoc(title, body string) string {
	return fmt.Sprintf("---\ntitle: %q\nstatus: accepted\n---\n\n%s\n", title, body)
}

type forPathRow struct {
	Path   string `json:"path"`
	Type   string `json:"type"`
	Reason string `json:"reason"`
}

type forPathResponse struct {
	Truncated bool `json:"truncated"`
	Omitted   *struct {
		Matched     int    `json:"matched"`
		MoreMatched string `json:"more_matched"`
		General     int    `json:"general"`
		MoreGeneral string `json:"more_general"`
	} `json:"omitted"`
	Results []forPathRow `json:"results"`
}

func searchForPath(t *testing.T, base string, args map[string]any) (forPathResponse, string) {
	t.Helper()
	result, err := callTool(HandleSearchDocuments(StaticRoot(base)), args)
	if err != nil {
		t.Fatal(err)
	}
	text := resultText(t, result)
	if result.IsError {
		return forPathResponse{}, text
	}
	var resp forPathResponse
	if err := json.Unmarshal([]byte(text), &resp); err != nil {
		t.Fatalf("decoding %s: %v", text, err)
	}
	return resp, text
}

// TestSearchForPath_Refusals pins search-documents.spec §1.2, §1.11, §1.12, and
// file-context-resolution.spec failure rule 3.
func TestSearchForPath_Refusals(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{name: "with path_ref", args: map[string]any{"for_path": "src/a.go", "path_ref": "src/"}, want: "for_path cannot be combined with path_ref or content"},
		{name: "with content", args: map[string]any{"for_path": "src/a.go", "content": "x"}, want: "for_path cannot be combined with path_ref or content"},
		{name: "outside the project", args: map[string]any{"for_path": "../elsewhere/a.go"}, want: "for_path must name a file inside the project"},
		{name: "a document", args: map[string]any{"for_path": ".archcore/a.rule.md"}, want: "not an .archcore document"},
		{name: "with a negative limit", args: map[string]any{"for_path": "src/a.go", "limit": -1}, want: "limit must be non-negative"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, text := searchForPath(t, base, tt.args)
			if !strings.Contains(text, tt.want) {
				t.Errorf("result = %q, want it to contain %q", text, tt.want)
			}
			if strings.Contains(text, base) {
				t.Errorf("the error discloses the absolute project path: %q", text)
			}
		})
	}
}

func TestSearchForPath_RowsCarryReasonAndFullPaths(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	writeDoc(t, base, "web", "seam.doc.md", acceptedDoc("Seam", "PageShell.tsx renders the shell."))
	writeDoc(t, base, "web", "dir.rule.md", acceptedDoc("Dir Rule", "Applies to src/app/ code."))
	writeDoc(t, base, "", "guard.rule.md", acceptedDoc("Guard", "Return early."))

	resp, text := searchForPath(t, base, map[string]any{"for_path": "src/app/PageShell.tsx"})

	want := []forPathRow{
		{Path: ".archcore/web/seam.doc.md", Type: "doc", Reason: "file"},
		{Path: ".archcore/web/dir.rule.md", Type: "rule", Reason: "directory"},
		{Path: ".archcore/guard.rule.md", Type: "rule", Reason: "general"},
	}
	if len(resp.Results) != len(want) {
		t.Fatalf("results = %+v, want %+v\n%s", resp.Results, want, text)
	}
	for i := range want {
		if resp.Results[i] != want[i] {
			t.Errorf("row %d = %+v, want %+v", i, resp.Results[i], want[i])
		}
	}
	if resp.Omitted != nil {
		t.Errorf("omitted = %+v, want absent", resp.Omitted)
	}

	// for_path keeps its own caps: limit does not cut the rows.
	limited, text := searchForPath(t, base, map[string]any{"for_path": "src/app/PageShell.tsx", "limit": 1})
	if len(limited.Results) != len(want) {
		t.Errorf("with limit 1: %d rows, want %d\n%s", len(limited.Results), len(want), text)
	}
}

// TestSearchForPath_ThroughASymlinkOfTheRoot: an absolute for_path spelled
// through a symlink of the served root — /tmp against /private/tmp on macOS —
// is a file inside the project (host-probe-protocol.spec run of 2026-10-30).
func TestSearchForPath_ThroughASymlinkOfTheRoot(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	writeDoc(t, base, "", "guard.rule.md", acceptedDoc("Guard", "Return early."))
	link := filepath.Join(t.TempDir(), "project-link")
	if err := os.Symlink(base, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, served := range []string{base, link} {
		other := link
		if served == link {
			other = base
		}
		resp, text := searchForPath(t, served, map[string]any{"for_path": filepath.Join(other, "src", "a.go")})
		if len(resp.Results) != 1 || resp.Results[0].Path != ".archcore/guard.rule.md" {
			t.Errorf("served %q, for_path through %q: %s; want the guard rule", served, other, text)
		}
	}
}

// TestSearchForPath_FiltersAndCaps pins §1.14 and behavior 10 of the file
// context spec: filters narrow the rows, caps state the rest.
func TestSearchForPath_FiltersAndCaps(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	for i := range 7 {
		writeDoc(t, base, "", fmt.Sprintf("m-%d.rule.md", i), acceptedDoc(fmt.Sprintf("Matched %d", i), "Applies to src/api/ code."))
	}
	for i := range 12 {
		writeDoc(t, base, "", fmt.Sprintf("g-%02d.rule.md", i), acceptedDoc(fmt.Sprintf("General %d", i), "Return early."))
	}
	writeDoc(t, base, "", "a.adr.md", acceptedDoc("Decision", "Applies to src/api/ code."))

	resp, text := searchForPath(t, base, map[string]any{"for_path": "src/api/h.go"})
	if resp.Omitted == nil || resp.Omitted.Matched != 0 || resp.Omitted.General != 9 {
		t.Fatalf("omitted = %+v, want 0 matched and 9 general\n%s", resp.Omitted, text)
	}
	for _, r := range resp.Results[1:8] {
		if !strings.HasPrefix(r.Path, ".archcore/m-") || r.Reason != "directory" {
			t.Errorf("a scoped rule must lead the pathless ones: %+v", r)
		}
	}
	if resp.Omitted.MoreMatched != "" || !strings.Contains(resp.Omitted.MoreGeneral, "list_documents") {
		t.Errorf("omitted calls = %+v", resp.Omitted)
	}
	if len(text) > forPathByteBudget {
		t.Errorf("response holds %d bytes, budget %d", len(text), forPathByteBudget)
	}

	resp, _ = searchForPath(t, base, map[string]any{"for_path": "src/api/h.go", "types": []any{"adr"}})
	if len(resp.Results) != 1 || resp.Results[0].Path != ".archcore/a.adr.md" {
		t.Errorf("types filter rows = %+v, want the adr only", resp.Results)
	}
}

func TestSearchForPath_StaysInsideTheByteBudget(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	long := strings.Repeat("Очень длинный заголовок правила ", 8)
	for i := range 12 {
		writeDoc(t, base, "", fmt.Sprintf("g-%02d.rule.md", i), acceptedDoc(fmt.Sprintf("%s %d", long, i), "Return early."))
	}

	resp, text := searchForPath(t, base, map[string]any{"for_path": "src/api/h.go"})

	if len(text) > forPathByteBudget {
		t.Errorf("response holds %d bytes, budget %d", len(text), forPathByteBudget)
	}
	if !resp.Truncated || resp.Omitted == nil || resp.Omitted.General == 0 {
		t.Errorf("a budget cut must set truncated and count the omitted rows: %+v", resp.Omitted)
	}
}

// TestFileContextRowsCarrySizeAndOutline pins file-context-resolution.spec
// clause 23: a for_path row names its body size and H2 outline, and only
// for_path rows carry them.
func TestFileContextRowsCarrySizeAndOutline(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	var b strings.Builder
	b.WriteString("Applies to src/app/ code.\n")
	for i := range 10 {
		fmt.Fprintf(&b, "\n## Heading %d\n\ntext\n", i)
	}
	b.WriteString("\n## " + strings.Repeat("ж", 50) + "\n")
	b.WriteString("\n```md\n## fenced\n```\n")
	body := b.String()
	writeDoc(t, base, "web", "dir.rule.md", acceptedDoc("Dir Rule", body))

	result, err := callTool(HandleSearchDocuments(StaticRoot(base)), map[string]any{"for_path": "src/app/a.go"})
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Results []struct {
			Size        int      `json:"size"`
			Outline     []string `json:"outline"`
			OutlineMore int      `json:"outline_more"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(resultText(t, result)), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) != 1 {
		t.Fatalf("results = %+v, want one row", resp.Results)
	}
	row := resp.Results[0]
	if row.Size != len(body)+1 {
		t.Errorf("size = %d, want %d (body bytes without frontmatter)", row.Size, len(body)+1)
	}
	want := []string{"Heading 0", "Heading 1", "Heading 2", "Heading 3", "Heading 4", "Heading 5", "Heading 6", "Heading 7"}
	if strings.Join(row.Outline, "|") != strings.Join(want, "|") {
		t.Errorf("outline = %q, want %q", row.Outline, want)
	}
	if row.OutlineMore != 3 {
		t.Errorf("outline_more = %d, want 3 (two headings past the cap plus the long one)", row.OutlineMore)
	}

	content, err := callTool(HandleSearchDocuments(StaticRoot(base)), map[string]any{"content": "Heading"})
	if err != nil {
		t.Fatal(err)
	}
	if text := resultText(t, content); strings.Contains(text, `"size"`) || strings.Contains(text, `"outline"`) {
		t.Errorf("a content search row must not carry size or outline: %s", text)
	}
}

func TestRowOutline_CutsLongHeadings(t *testing.T) {
	t.Parallel()
	outline, more := rowOutline("## " + strings.Repeat("ж", 50) + "\n")
	if more != 0 || len(outline) != 1 || len([]rune(outline[0])) != outlineHeadingRunes || !strings.HasSuffix(outline[0], "…") {
		t.Errorf("outline = %q, more = %d", outline, more)
	}
}

func TestSearchForPath_OutlineStaysInsideTheByteBudget(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	var b strings.Builder
	b.WriteString("Applies to src/api/ code.\n")
	for i := range 8 {
		fmt.Fprintf(&b, "\n## %s %d\n", strings.Repeat("Заголовок ", 6), i)
	}
	for i := range 15 {
		writeDoc(t, base, "api", fmt.Sprintf("d-%02d.rule.md", i), acceptedDoc(fmt.Sprintf("Rule %d", i), b.String()))
	}

	resp, text := searchForPath(t, base, map[string]any{"for_path": "src/api/h.go"})
	if len(text) > forPathByteBudget {
		t.Errorf("response holds %d bytes, budget %d", len(text), forPathByteBudget)
	}
	if len(resp.Results) == 0 {
		t.Error("the budget cut every row")
	}
}

// file-context-resolution.spec clause 23: every for_path row carries size,
// outline and outline_more, also when they are zero or empty.
func TestFileContextRowsAlwaysCarryTheThreeKeys(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	writeDoc(t, base, "web", "one.rule.md", acceptedDoc("One", "Applies to src/app/ code.\n\n## Only\n\ntext\n"))
	writeDoc(t, base, "web", "empty.rule.md", "---\ntitle: Empty\nstatus: accepted\n---\n")
	writeDoc(t, base, "web", "zz.rule.md", acceptedDoc("Zz", "Applies to src/app/ code.\n"))

	result, err := callTool(HandleSearchDocuments(StaticRoot(base)), map[string]any{"for_path": "src/app/a.go"})
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Results []map[string]json.RawMessage `json:"results"`
	}
	if err := json.Unmarshal([]byte(resultText(t, result)), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) == 0 {
		t.Fatal("no rows")
	}
	for _, row := range resp.Results {
		for _, key := range []string{"size", "outline", "outline_more"} {
			if _, ok := row[key]; !ok {
				t.Errorf("row %s lacks %q", row["path"], key)
			}
		}
		if string(row["outline"]) == "null" {
			t.Errorf("row %s outline is null, want []", row["path"])
		}
	}
}

// R1-03: an outline entry passed back verbatim selects its section, also when
// the heading was cut and another heading shares the cut prefix.
func TestOutlineEntrySelectsItsSectionInGetDocument(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	long := strings.Repeat("Долгий заголовок ", 4)
	body := "Applies to src/app/ code.\n\n## " + long + "первый\n\none\n\n## " + long + "второй\n\ntwo\n\n## Other\n\nthree\n"
	writeDoc(t, base, "web", "long.rule.md", acceptedDoc("Long", body))

	result, err := callTool(HandleSearchDocuments(StaticRoot(base)), map[string]any{"for_path": "src/app/a.go"})
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Results []struct {
			Path    string   `json:"path"`
			Outline []string `json:"outline"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(resultText(t, result)), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Results) != 1 || len(resp.Results[0].Outline) != 3 {
		t.Fatalf("rows = %+v", resp.Results)
	}
	text := getDocumentText(t, base, map[string]any{
		"path":     resp.Results[0].Path,
		"sections": []any{resp.Results[0].Outline[0]},
	})
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["sections_missing"]; ok {
		t.Fatalf("outline entry %q reported missing: %v", resp.Results[0].Outline[0], payload["sections_missing"])
	}
	content, _ := payload["content"].(string)
	if !strings.Contains(content, "one") || !strings.Contains(content, "two") || strings.Contains(content, "three") {
		t.Errorf("a cut entry must select every heading with its prefix and nothing else: %q", content)
	}
}
