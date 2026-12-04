package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

type candidatesEnvelope struct {
	Truncated      bool               `json:"truncated"`
	Index          []searchIndexEntry `json:"index"`
	Candidates     []searchIndexEntry `json:"candidates"`
	CandidatesMore int                `json:"candidates_more"`
	Results        []struct {
		Path string `json:"path"`
	} `json:"results"`
}

func searchCandidates(t *testing.T, base string, args map[string]any) candidatesEnvelope {
	t.Helper()
	var env candidatesEnvelope
	if err := json.Unmarshal([]byte(searchText(t, callSearch(t, base, args))), &env); err != nil {
		t.Fatal(err)
	}
	return env
}

func TestSearchDocuments_FullModeNamesRankedRowsAfterThePage(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	for i := range 25 {
		writeDoc(t, base, "knowledge", fmt.Sprintf("doc-%02d.rule.md", i),
			fmt.Sprintf("---\ntitle: Doc %02d\nstatus: accepted\n---\n\nneedle %d\n", i, i))
	}
	// the oracle is the handler's own ranking, read through snippets mode
	ranked := searchCandidates(t, base, map[string]any{"content": "needle", "limit": 50}).Index
	if len(ranked) != 25 {
		t.Fatalf("snippets ranked %d rows, want 25", len(ranked))
	}

	env := searchCandidates(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 2})
	if len(env.Results) != 2 || len(env.Index) != 2 {
		t.Fatalf("page holds %d results and %d index rows, want 2 and 2", len(env.Results), len(env.Index))
	}
	for i, c := range env.Candidates {
		if want := ranked[i+2].Path; c.Path != want {
			t.Errorf("candidate %d is %s, want %s: candidates are the ranked rows after the page", i, c.Path, want)
		}
	}
	if len(env.Candidates) != searchCandidateCap || env.CandidatesMore != 25-2-searchCandidateCap {
		t.Errorf("candidates %d + more %d, want %d + %d", len(env.Candidates), env.CandidatesMore, searchCandidateCap, 25-2-searchCandidateCap)
	}

	if env := searchCandidates(t, base, map[string]any{"content": "needle"}); env.Candidates != nil {
		t.Errorf("snippets mode carries %d candidates, want none", len(env.Candidates))
	}
}

// longTitleFixture holds n "needle" documents with titles of titleBytes and
// 2,000-byte bodies, so that full-mode rows compete with candidates for bytes.
func longTitleFixture(t *testing.T, n, titleBytes int) string {
	t.Helper()
	base := setupTestArchcore(t)
	for i := range n {
		writeDoc(t, base, "knowledge", fmt.Sprintf("doc-%02d.rule.md", i),
			fmt.Sprintf("---\ntitle: T%02d %s\nstatus: accepted\n---\n\nneedle %s\n", i, strings.Repeat("t", titleBytes), strings.Repeat("b", 2000)))
	}
	return base
}

func TestSearchDocuments_CandidatesCountEveryRankedRowOffThePage(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	for i := range 45 {
		writeDoc(t, base, "knowledge", fmt.Sprintf("doc-%02d.rule.md", i),
			fmt.Sprintf("---\ntitle: Doc %02d\nstatus: accepted\n---\n\nneedle\n", i))
	}
	ranked := searchCandidates(t, base, map[string]any{"content": "needle", "limit": 50}).Index
	env := searchCandidates(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 20})
	if len(env.Results) != 20 || len(env.Candidates) != 20 || env.CandidatesMore != 5 {
		t.Fatalf("results %d, candidates %d, more %d; want 20, 20, 5", len(env.Results), len(env.Candidates), env.CandidatesMore)
	}
	if !slices.Equal(env.Candidates, ranked[20:40]) {
		t.Errorf("candidates are not ranks 21-40: %v", env.Candidates)
	}
}

func TestSearchDocuments_CandidatesLeaveThePageToSourceRepresentation(t *testing.T) {
	t.Parallel()
	base, localArch, globalArch := twoSourceFixture(t)
	// the score fixes local-0 below its local peers: a tie would fall to mtime, which two writes can share on Linux
	writeFixtureDoc(t, localArch, "local-0.rule.md", "Local 0", "needle needle\n")
	for i := 1; i < 5; i++ {
		writeFixtureDoc(t, localArch, fmt.Sprintf("local-%d.rule.md", i), fmt.Sprintf("Local %d", i), "needle needle needle\n")
	}
	// same file name in both sources: the local twin is a candidate while the global copy is on the page
	writeFixtureDoc(t, globalArch, "local-0.rule.md", "Org Copy", "needle\n")

	env := searchCandidates(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 2})
	onPage := map[searchIndexEntry]bool{}
	for _, e := range env.Index {
		onPage[e] = true
	}
	if !slices.ContainsFunc(env.Index, func(e searchIndexEntry) bool { return e.SourceID == "org" }) {
		t.Fatalf("the global row was not swapped onto the page: %v", env.Index)
	}
	for _, c := range env.Candidates {
		if onPage[c] {
			t.Errorf("candidate %v repeats a page row", c)
		}
	}
	if got := len(env.Candidates) + env.CandidatesMore; got != 6-2 {
		t.Errorf("candidates + more = %d, want 4: the displaced local row and the rest", got)
	}
	if !slices.ContainsFunc(env.Candidates, func(e searchIndexEntry) bool { return e.Path == ".archcore/local-0.rule.md" && e.SourceID == "local" }) {
		t.Errorf("the local twin of the page's global row is missing from candidates: %v", env.Candidates)
	}
}

func TestSearchDocuments_CandidatesAbsentWithoutRowsPastThePage(t *testing.T) {
	t.Parallel()
	base := envelopeFixture(t)
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"page holds every match", map[string]any{"content": "needle", "mode": "full", "limit": 20}},
		{"empty page with near misses", map[string]any{"content": "needle zephyrite", "mode": "full"}},
		{"snippets", map[string]any{"content": "needle", "limit": 1}},
		{"for_path", map[string]any{"for_path": "src/payments/x.go", "mode": "full"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			text := searchText(t, callSearch(t, base, tc.args))
			for _, key := range topLevelKeys(t, text) {
				if key == "candidates" || key == "candidates_more" {
					t.Errorf("response carries %s: %s", key, text)
				}
			}
		})
	}
}

func TestSearchDocuments_CandidatesAreByteIdentical(t *testing.T) {
	t.Parallel()
	base := longTitleFixture(t, 30, 200)
	args := map[string]any{"content": "needle", "mode": "full", "limit": 5}
	if a, b := searchText(t, callSearch(t, base, args)), searchText(t, callSearch(t, base, args)); a != b {
		t.Error("two identical calls returned different bytes")
	}
}

func TestSearchDocuments_CandidatesNeverCostARow(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ titleBytes, limit int }{
		{titleBytes: 670, limit: 20},
		{titleBytes: 200, limit: 20},
		{titleBytes: 670, limit: 3},
	} {
		t.Run(fmt.Sprintf("title %d limit %d", tc.titleBytes, tc.limit), func(t *testing.T) {
			t.Parallel()
			// the oracle holds only the page's worth of documents, so it has no candidates;
			// computing it here keeps the row count free of byte-tuned constants
			want := searchCandidates(t, longTitleFixture(t, tc.limit, tc.titleBytes), map[string]any{"content": "needle", "mode": "full", "limit": tc.limit})
			if want.Candidates != nil || want.CandidatesMore != 0 {
				t.Fatalf("the oracle carries candidates: %v + %d", want.Candidates, want.CandidatesMore)
			}
			base := longTitleFixture(t, 60, tc.titleBytes)
			text := searchText(t, callSearch(t, base, map[string]any{"content": "needle", "mode": "full", "limit": tc.limit}))
			var env candidatesEnvelope
			if err := json.Unmarshal([]byte(text), &env); err != nil {
				t.Fatal(err)
			}
			if len(env.Results) != len(want.Results) || env.Truncated != want.Truncated {
				t.Errorf("results %d truncated %v, want %d %v as without candidates", len(env.Results), env.Truncated, len(want.Results), want.Truncated)
			}
			if got := len(env.Candidates) + env.CandidatesMore; got != 60-tc.limit {
				t.Errorf("candidates + more = %d, want %d", got, 60-tc.limit)
			}
			if len(text) > searchResponseByteBudget {
				t.Errorf("response is %d bytes, over the budget", len(text))
			}
			raw, err := json.Marshal(env.Candidates)
			if err != nil {
				t.Fatal(err)
			}
			if len(raw) > searchCandidateByteBudget {
				t.Errorf("candidates take %d bytes, over %d", len(raw), searchCandidateByteBudget)
			}
		})
	}
}

// TestSearchDocuments_CandidatesLeaveOneByOneBeforeARow: the rows fit alone
// but not beside every candidate, so fitCandidates drops candidates from the
// tail and keeps the rest (search-documents.spec §14.4, §14.6).
func TestSearchDocuments_CandidatesLeaveOneByOneBeforeARow(t *testing.T) {
	t.Parallel()
	base := longTitleFixture(t, 40, 250)
	byteCapped := searchCandidates(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 12})
	env := searchCandidates(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 18})
	if len(env.Results) != 18 || env.Truncated {
		t.Fatalf("results %d truncated %v, want 18 false: a candidate must leave before a row", len(env.Results), env.Truncated)
	}
	if n := len(env.Candidates); n == 0 || n >= len(byteCapped.Candidates) {
		t.Errorf("kept %d candidates, want between 1 and %d: the budget drops them one at a time", n, len(byteCapped.Candidates)-1)
	}
	if got := len(env.Candidates) + env.CandidatesMore; got != 40-18 {
		t.Errorf("candidates + more = %d, want %d", got, 40-18)
	}
}

// TestSearchDocuments_CandidatesKeepTheSingleRowBodyFloor: a one-row page is
// kept by force, so the row count alone cannot show that candidates cost its
// body the floor (search-documents.spec §14.4).
func TestSearchDocuments_CandidatesKeepTheSingleRowBodyFloor(t *testing.T) {
	t.Parallel()
	base := setupTestArchcore(t)
	writeDoc(t, base, "knowledge", "big.rule.md", fmt.Sprintf("---\ntitle: Big %s\nstatus: accepted\n---\n\n%s %s\n",
		strings.Repeat("t", 18600), strings.Repeat("needle ", 30), strings.Repeat("b", 3000)))
	for i := range 20 {
		writeDoc(t, base, "knowledge", fmt.Sprintf("doc-%02d.rule.md", i),
			fmt.Sprintf("---\ntitle: Doc %02d\nstatus: accepted\n---\n\nneedle\n", i))
	}
	text := searchText(t, callSearch(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 1}))
	var env struct {
		Candidates     []searchIndexEntry `json:"candidates"`
		CandidatesMore int                `json:"candidates_more"`
		Results        []struct {
			Body string `json:"body"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(text), &env); err != nil {
		t.Fatal(err)
	}
	if len(env.Results) != 1 || len(env.Results[0].Body) < searchBodyFloorBytes {
		t.Fatalf("the single row's body is %d bytes, want at least the %d-byte floor", len(env.Results[0].Body), searchBodyFloorBytes)
	}
	if len(env.Candidates) == searchCandidateCap || len(env.Candidates)+env.CandidatesMore != 20 {
		t.Errorf("candidates %d + more %d, want a cut below %d that still counts 20", len(env.Candidates), env.CandidatesMore, searchCandidateCap)
	}
	if len(text) > searchResponseByteBudget {
		t.Errorf("response is %d bytes, over the budget", len(text))
	}
}

// TestSearchDocuments_CandidatesMoreStandsAlone: a first candidate wider than
// the candidate ceiling empties candidates, and only the count remains (§14.8).
func TestSearchDocuments_CandidatesMoreStandsAlone(t *testing.T) {
	t.Parallel()
	base := longTitleFixture(t, 4, searchCandidateByteBudget+100)
	text := searchText(t, callSearch(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 1}))
	want := []string{"coverage", "hits", "truncated", "index", "candidates_more", "results"}
	if got := topLevelKeys(t, text); !slices.Equal(got, want) {
		t.Errorf("keys arrive as %v, want %v", got, want)
	}
	if env := searchCandidates(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 1}); env.CandidatesMore != 3 {
		t.Errorf("candidates_more = %d, want 3", env.CandidatesMore)
	}
}

func TestSearchDocuments_CandidateCutLeavesTruncatedFalse(t *testing.T) {
	t.Parallel()
	base := longTitleFixture(t, 30, 670)
	env := searchCandidates(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 3})
	if env.Truncated || len(env.Candidates) == searchCandidateCap {
		t.Fatalf("truncated %v with %d candidates; want false and a byte cut below %d", env.Truncated, len(env.Candidates), searchCandidateCap)
	}
	if got := len(env.Candidates) + env.CandidatesMore; got != 27 {
		t.Errorf("candidates + more = %d, want 27", got)
	}
}

func TestSearchDocuments_CandidatesMoreFollowsCandidates(t *testing.T) {
	t.Parallel()
	base := longTitleFixture(t, 30, 10)
	text := searchText(t, callSearch(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 3}))
	want := []string{"coverage", "hits", "truncated", "index", "candidates", "candidates_more", "results"}
	if got := topLevelKeys(t, text); !slices.Equal(got, want) {
		t.Errorf("keys arrive as %v, want %v", got, want)
	}
}

func TestReadToolsAskToStayLoaded(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		want bool
		meta map[string]any
	}{
		{"search_documents", true, metaOf(NewSearchDocumentsTool().Meta)},
		{"get_document", true, metaOf(NewGetDocumentTool().Meta)},
		{"create_document", false, metaOf(NewCreateDocumentTool().Meta)},
		{"list_documents", false, metaOf(NewListDocumentsTool().Meta)},
	} {
		if got := tc.meta["anthropic/alwaysLoad"] == true; got != tc.want {
			t.Errorf("%s: anthropic/alwaysLoad = %v, want %v", tc.name, got, tc.want)
		}
	}
	raw, err := json.Marshal(NewSearchDocumentsTool())
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Meta map[string]any `json:"_meta"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil || wire.Meta["anthropic/alwaysLoad"] != true {
		t.Errorf("search_documents on the wire carries _meta %v, want anthropic/alwaysLoad: true", wire.Meta)
	}
}

func metaOf(m *mcp.Meta) map[string]any {
	if m == nil {
		return nil
	}
	return m.AdditionalFields
}

// TestCapCandidates pins the 4,096-byte ceiling on the encoded array
// (search-documents.spec §14.3).
func TestCapCandidates(t *testing.T) {
	t.Parallel()
	exact := make([]searchIndexEntry, 4)
	for i := range exact {
		exact[i] = searchIndexEntry{Path: fmt.Sprintf(".archcore/c-%d.doc.md", i), Title: strings.Repeat("t", 900), SourceID: "local"}
	}
	raw, err := json.Marshal(exact)
	if err != nil {
		t.Fatal(err)
	}
	exact[3].Title += strings.Repeat("t", searchCandidateByteBudget-len(raw))
	over := slices.Clone(exact)
	over[3].Title += "t"
	for _, tc := range []struct {
		name     string
		in       []searchIndexEntry
		wantKept int
	}{
		{"fits to the byte", exact, 4},
		{"one byte over drops the last", over, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			kept, cut, err := capCandidates(tc.in)
			if err != nil {
				t.Fatal(err)
			}
			if len(kept) != tc.wantKept || cut != len(tc.in)-tc.wantKept {
				t.Errorf("kept %d cut %d, want %d %d", len(kept), cut, tc.wantKept, len(tc.in)-tc.wantKept)
			}
			if raw, _ := json.Marshal(kept); len(raw) > searchCandidateByteBudget {
				t.Errorf("kept candidates encode to %d bytes", len(raw))
			}
		})
	}
}

// TestSearchDocuments_CandidatesKeyThePageBySource: two nested global
// sources mount one file under one path; the twin off the page is still a
// candidate (search-documents.spec §14.2).
func TestSearchDocuments_CandidatesKeyThePageBySource(t *testing.T) {
	t.Parallel()
	base, _, globalArchs := manySourceFixture(t, "org")
	nested := filepath.Join(globalArchs["org"], "team")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	settings := `{"sync":"none","globals":[{"id":"org","path":"../org/.archcore"},{"id":"team","path":"../org/.archcore/team"}]}`
	if err := os.WriteFile(filepath.Join(base, ".archcore", "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFixtureDoc(t, nested, "shared.adr.md", "Shared", "needle\n")

	env := searchCandidates(t, base, map[string]any{"content": "needle", "mode": "full", "limit": 1})
	if len(env.Index) != 1 || len(env.Candidates) != 1 {
		t.Fatalf("page %v, candidates %v; want one row each", env.Index, env.Candidates)
	}
	page, twin := env.Index[0], env.Candidates[0]
	if twin.Path != page.Path || twin.SourceID == page.SourceID {
		t.Errorf("candidate %v is not the other source's twin of page row %v", twin, page)
	}
}
