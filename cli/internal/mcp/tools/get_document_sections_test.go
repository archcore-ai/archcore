package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

const sectionedADR = "---\ntitle: My ADR\nstatus: accepted\n---\n\nPreamble.\n\n## Context\n\nWhy.\n\n```md\n## Decision\nfenced, not a heading\n```\n\n## Decision\n\nWhat.\n\n## Consequences\n\nThen.\n"

func getDocumentText(t *testing.T, base string, args map[string]any) string {
	t.Helper()
	result, err := callTool(HandleGetDocument(StaticRoot(base)), args)
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("unexpected error: %v", result.Content)
	}
	return result.Content[0].(mcp.TextContent).Text
}

func TestGetDocumentSections(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	writeDoc(t, base, "knowledge", "my-adr.adr.md", sectionedADR)

	text := getDocumentText(t, base, map[string]any{
		"path":     ".archcore/knowledge/my-adr.adr.md",
		"sections": []any{"Consequences", "context"},
	})
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatal(err)
	}
	want := "---\ntitle: My ADR\nstatus: accepted\n---\n\n## Context\n\nWhy.\n\n```md\n## Decision\nfenced, not a heading\n```\n\n## Consequences\n\nThen.\n"
	if payload["content"] != want {
		t.Errorf("content = %q, want %q", payload["content"], want)
	}
	if payload["title"] != "My ADR" || payload["status"] != "accepted" {
		t.Errorf("frontmatter fields lost: %v", payload)
	}
	if _, ok := payload["sections_missing"]; ok {
		t.Error("sections_missing must be absent when every section is found")
	}
}

func TestGetDocumentSections_SectionsIgnoreHeadingsInFences(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	writeDoc(t, base, "knowledge", "my-adr.adr.md", sectionedADR)

	text := getDocumentText(t, base, map[string]any{
		"path":     ".archcore/knowledge/my-adr.adr.md",
		"sections": []any{"Decision"},
	})
	var doc struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(doc.Content, "fenced, not a heading") || !strings.Contains(doc.Content, "What.") {
		t.Errorf("content = %q, want only the real Decision section", doc.Content)
	}
}

func TestGetDocumentSections_UnknownSectionIsReported(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	writeDoc(t, base, "knowledge", "my-adr.adr.md", sectionedADR)

	text := getDocumentText(t, base, map[string]any{
		"path":     ".archcore/knowledge/my-adr.adr.md",
		"sections": []any{"Rationale", "Decision"},
	})
	var doc struct {
		Content         string   `json:"content"`
		SectionsMissing []string `json:"sections_missing"`
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(doc.SectionsMissing, []string{"Rationale"}) {
		t.Errorf("sections_missing = %v, want [Rationale]", doc.SectionsMissing)
	}
	if !strings.Contains(doc.Content, "## Decision\n\nWhat.") {
		t.Errorf("content = %q, want the Decision section", doc.Content)
	}
}

// Released clients never send sections; their reply must not change by a byte.
func TestHandleGetDocument_NoSectionsIsByteIdentical(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	writeDoc(t, base, "knowledge", "my-adr.adr.md", sectionedADR)
	mtime := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(base, ".archcore", "knowledge", "my-adr.adr.md"), mtime, mtime); err != nil {
		t.Fatal(err)
	}
	content, err := json.Marshal(sectionedADR)
	if err != nil {
		t.Fatal(err)
	}
	stamp, err := json.Marshal(mtime.Local())
	if err != nil {
		t.Fatal(err)
	}
	golden := `{"path":".archcore/knowledge/my-adr.adr.md","category":"knowledge","type":"adr","title":"My ADR","status":"accepted","mtime":` +
		string(stamp) + `,"content":` + string(content) + `,"source_id":"local","source_kind":"local"}`

	for _, args := range []map[string]any{
		{"path": ".archcore/knowledge/my-adr.adr.md"},
		{"path": ".archcore/knowledge/my-adr.adr.md", "sections": []any{}},
	} {
		if got := getDocumentText(t, base, args); got != golden {
			t.Errorf("args %v:\n got %s\nwant %s", args, got, golden)
		}
	}
}

// R1-08: a reply with sections is marked partial, so it is never taken as a
// whole body for update_document; a reply without sections has no marker.
func TestGetDocumentSections_ReplyIsMarkedPartial(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	writeDoc(t, base, "knowledge", "my-adr.adr.md", sectionedADR)

	var payload map[string]any
	text := getDocumentText(t, base, map[string]any{"path": ".archcore/knowledge/my-adr.adr.md", "sections": []any{"Decision"}})
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["partial"] != true {
		t.Errorf("partial = %v, want true", payload["partial"])
	}
	desc := NewGetDocumentTool().Description
	if !strings.Contains(desc, "partial") || !strings.Contains(desc, "update_document") {
		t.Errorf("description must say a sectioned read cannot feed update_document content:\n%s", desc)
	}
}
