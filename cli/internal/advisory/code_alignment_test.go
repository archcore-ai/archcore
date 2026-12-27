package advisory

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"archcore-cli/internal/docs"
	"archcore-cli/internal/testsupport"
	"archcore-cli/templates"
)

// Case names mirror test/unit/check-code-alignment.bats in the plugin.

func writeAlignmentDoc(t *testing.T, base, relPath, title, body string) {
	t.Helper()
	full := filepath.Join(base, ".archcore", filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("---\ntitle: %q\nstatus: accepted\n---\n\n%s\n", title, body)
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCodeAlignment_SilentCases(t *testing.T) {
	tests := []struct {
		name     string
		filePath string
		setup    func(t *testing.T, base string)
		env      map[string]string
	}{
		{name: "no file_path", filePath: ""},
		{name: "non-source-root path", filePath: "docs/readme.md"},
		{name: ".archcore/*.md path", filePath: ".archcore/knowledge/a.adr.md"},
		{name: "a file named like a root but not inside one", filePath: "src"},
		{
			name:     "escape hatch disables injection",
			filePath: "src/api/handlers.go",
			setup: func(t *testing.T, base string) {
				writeAlignmentDoc(t, base, "knowledge/api.rule.md", "API Rule", "Applies to src/api/ handlers.")
			},
			env: map[string]string{"ARCHCORE_DISABLE_INJECTION": "1"},
		},
		{
			name:     "source edit with no matching docs",
			filePath: "src/api/handlers.go",
			setup: func(t *testing.T, base string) {
				writeAlignmentDoc(t, base, "knowledge/unrelated.spec.md", "Unrelated", "Nothing about that tree.")
			},
		},
		{
			name:     "types outside the allowlist are ignored",
			filePath: "src/api/handlers.go",
			setup: func(t *testing.T, base string) {
				writeAlignmentDoc(t, base, "vision/roadmap.plan.md", "Roadmap", "Touches src/api/ eventually.")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := setupArchcoreDir(t)
			if tt.setup != nil {
				tt.setup(t, base)
			}
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if got := CodeAlignment(base, tt.filePath); got != "" {
				t.Errorf("CodeAlignment = %q, want empty", got)
			}
		})
	}
}

func TestCodeAlignment_InjectsMatchingDocs(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeAlignmentDoc(t, base, "knowledge/api.rule.md", "API Handler Rule", "Everything under src/api/ returns an envelope.")

	got := CodeAlignment(base, "src/api/handlers.go")

	for _, want := range []string{"[Archcore Context] Read these before editing src/api/handlers.go:", "rule: API Handler Rule", "[.archcore/knowledge/api.rule.md]"} {
		if !strings.Contains(got, want) {
			t.Errorf("advisory missing %q:\n%s", want, got)
		}
	}
}

// TestCodeAlignment_LongerPrefixWins: a document about the exact package must
// outrank one about the whole tree, or the specific advice is never seen.
func TestCodeAlignment_LongerPrefixWins(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeAlignmentDoc(t, base, "knowledge/broad.rule.md", "Broad", "Applies across src/.")
	writeAlignmentDoc(t, base, "knowledge/narrow.rule.md", "Narrow", "Applies to src/api/handlers/ only.")

	got := CodeAlignment(base, "src/api/handlers/users.go")

	narrow := strings.Index(got, "Narrow")
	broad := strings.Index(got, "Broad")
	if narrow < 0 || broad < 0 {
		t.Fatalf("expected both documents:\n%s", got)
	}
	if narrow > broad {
		t.Errorf("the more specific document ranked below the broader one:\n%s", got)
	}
}

// TestCodeAlignment_TypePriority: at equal specificity a rule constrains an
// edit more than a guide does.
func TestCodeAlignment_TypePriority(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeAlignmentDoc(t, base, "knowledge/z.guide.md", "Some Guide", "Working in src/api/.")
	writeAlignmentDoc(t, base, "knowledge/a.rule.md", "Some Rule", "Working in src/api/.")

	got := CodeAlignment(base, "src/api/handlers.go")

	// Presence first: strings.Index returns -1 for an absent document, and
	// "-1 > 0" is false — so comparing indices alone passes just as happily when
	// rules stopped being injected at all.
	rule := strings.Index(got, "Some Rule")
	guide := strings.Index(got, "Some Guide")
	if rule < 0 || guide < 0 {
		t.Fatalf("expected both documents:\n%s", got)
	}
	if rule > guide {
		t.Errorf("guide outranked rule at equal specificity:\n%s", got)
	}
}

// TestCodeAlignment_SourceRootsAreNormalized: config validation accepts "./src"
// and "src/", but document paths are slash-separated and unprefixed. Those roots
// used to validate cleanly and then match nothing, so the advisory went silent
// for a settings.json that looked correct and reported no error. Normalization
// at load makes the accepted set and the matching set the same set.
//
// The Windows separator is normalized by the same filepath.ToSlash and is not
// tabled here: on Unix a backslash is an ordinary filename character, so
// converting it would break a directory legitimately named that way.
func TestCodeAlignment_SourceRootsAreNormalized(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		root string // as written in settings.json
		file string // an edit that must produce an injection
	}{
		{name: "bare", root: "backend", file: "backend/api/h.go"},
		{name: "dot-slash prefixed", root: "./backend", file: "backend/api/h.go"},
		{name: "trailing slash", root: "backend/", file: "backend/api/h.go"},
		{name: "dot-slash and trailing slash", root: "./backend/", file: "backend/api/h.go"},
		{name: "nested root", root: "./backend/api/", file: "backend/api/h.go"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := setupArchcoreDir(t)
			settings := `{"sync":"none","codeAlignment":{"sourceRoots":["` + tt.root + `"]}}`
			if err := os.WriteFile(filepath.Join(base, ".archcore", "settings.json"), []byte(settings), 0o644); err != nil {
				t.Fatal(err)
			}
			writeAlignmentDoc(t, base, "knowledge/be.rule.md", "Backend Rule", "Applies to backend/api/ code.")

			if got := CodeAlignment(base, tt.file); !strings.Contains(got, "Backend Rule") {
				t.Errorf("root %q produced no injection for %s:\n%s", tt.root, tt.file, got)
			}
		})
	}
}

// TestCodeAlignment_MatchedCapStatesRemainder pins file-context-resolution.spec
// behavior 10: the cut rows are counted and the call that returns them is named.
func TestCodeAlignment_MatchedCapStatesRemainder(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	for i := range 8 {
		writeAlignmentDoc(t, base, fmt.Sprintf("knowledge/r-%d.adr.md", i), fmt.Sprintf("Decision %d", i), "Applies to src/api/ code.")
	}

	got := CodeAlignment(base, "src/api/handlers.go")

	if n := strings.Count(got, "\n- "); n != MaxContextMatched {
		t.Errorf("injected %d documents, want %d:\n%s", n, MaxContextMatched, got)
	}
	if !strings.Contains(got, `… and 3 more — search_documents(path_ref="src/api/handlers.go")`) {
		t.Errorf("remainder line missing:\n%s", got)
	}
}

// TestCodeAlignment_SourceRootsOverride pins that settings.json replaces the
// defaults rather than extending them.
func TestCodeAlignment_SourceRootsOverride(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	settings := `{"sync":"none","codeAlignment":{"sourceRoots":["backend"]}}`
	if err := os.WriteFile(filepath.Join(base, ".archcore", "settings.json"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	writeAlignmentDoc(t, base, "knowledge/be.rule.md", "Backend Rule", "Applies to backend/api/ code.")
	writeAlignmentDoc(t, base, "knowledge/fe.adr.md", "Src Decision", "Applies to src/api/ code.")
	// Both name a real directory; only the rule's scope ignores the roots.
	mkdirs(t, base, "backend/api", "src/api")

	if got := CodeAlignment(base, "backend/api/h.go"); !strings.Contains(got, "Backend Rule") {
		t.Errorf("declared root produced no injection:\n%s", got)
	}
	if got := CodeAlignment(base, "src/api/h.go"); got != "" {
		t.Errorf("a default root survived the override:\n%s", got)
	}
}

// TestCodeAlignment_RejectedExcluded: a refused decision is not a constraint.
func TestCodeAlignment_RejectedExcluded(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	full := filepath.Join(base, ".archcore", "knowledge", "old.rule.md")
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\ntitle: \"Refused Rule\"\nstatus: rejected\n---\n\nApplies to src/api/ code.\n"
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := CodeAlignment(base, "src/api/h.go"); got != "" {
		t.Errorf("a rejected document was injected:\n%s", got)
	}
}

func TestCodeAlignment_ExcludesResearchVocabulary(t *testing.T) {
	t.Parallel()
	for _, typ := range []string{"research", "evidence"} {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			base := setupArchcoreDir(t)
			writeAlignmentDoc(t, base, "world."+typ+".md", "World", "Applies to src/api/ handlers.")
			writeAlignmentDoc(t, base, "local.rule.md", "Local API Rule", "Applies to src/api/ handlers.")
			got := CodeAlignment(base, "src/api/handlers.go")
			if !strings.Contains(got, "local.rule.md") || strings.Contains(got, "world."+typ+".md") {
				t.Errorf("CodeAlignment = %q; want local rule only", got)
			}
		})
	}
}

// TestCodeAlignment_ScenarioRankedBetweenSpecAndGuide pins
// scenario-and-journey-advisory-canon.spec §6: a scenario reaches the edit
// through its Anchors line, below the spec it illustrates and above a guide.
func TestCodeAlignment_ScenarioRankedBetweenSpecAndGuide(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeAlignmentDoc(t, base, "knowledge/a.guide.md", "Some Guide", "Working in src/api/.")
	writeAlignmentDoc(t, base, "knowledge/b.scenario.md", "Some Scenario", "Anchors: src/api/")
	writeAlignmentDoc(t, base, "knowledge/c.spec.md", "Some Spec", "Working in src/api/.")

	got := CodeAlignment(base, "src/api/handlers.go")

	spec := strings.Index(got, "Some Spec")
	scenario := strings.Index(got, "Some Scenario")
	guide := strings.Index(got, "Some Guide")
	if spec < 0 || scenario < 0 || guide < 0 {
		t.Fatalf("expected all three documents:\n%s", got)
	}
	if !(spec < scenario && scenario < guide) {
		t.Errorf("order is not spec, scenario, guide:\n%s", got)
	}
}

func TestCodeAlignment_ExcludesJourney(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeAlignmentDoc(t, base, "path.journey.md", "Path", "Applies to src/api/ handlers.")
	writeAlignmentDoc(t, base, "local.rule.md", "Local API Rule", "Applies to src/api/ handlers.")
	got := CodeAlignment(base, "src/api/handlers.go")
	if !strings.Contains(got, "local.rule.md") || strings.Contains(got, "path.journey.md") {
		t.Errorf("CodeAlignment = %q; want local rule only", got)
	}
}

func mkdirs(t *testing.T, base string, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(base, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func writeStatusDoc(t *testing.T, base, relPath, title, status, body string) {
	t.Helper()
	writeArchcoreDoc(t, base, relPath, fmt.Sprintf("---\ntitle: %q\nstatus: %s\n---\n\n%s\n", title, status, body))
}

// TestResolveFileContext_Ranking pins file-context-resolution.spec behaviors
// 1–7: reason, depth, status, type, mentions, then path.
func TestResolveFileContext_Ranking(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		file   string
		setup  func(t *testing.T, base string)
		want   []string // matched paths, in order
		reason ContextReason
	}{
		{
			name: "a doc naming the file outranks a rule naming its directory",
			file: "src/app/_components/PageShell.tsx",
			setup: func(t *testing.T, base string) {
				writeAlignmentDoc(t, base, "a.rule.md", "Dir Rule", "Applies to src/app/_components/ code.")
				writeAlignmentDoc(t, base, "z.doc.md", "Seam", "PageShell.tsx renders the shell.")
			},
			want:   []string{".archcore/z.doc.md"},
			reason: ReasonFile,
		},
		{
			name: "a full path outranks a bare file name",
			file: "src/app/PageShell.tsx",
			setup: func(t *testing.T, base string) {
				writeAlignmentDoc(t, base, "a.rule.md", "Name", "PageShell.tsx only.")
				writeAlignmentDoc(t, base, "b.doc.md", "Path", "See src/app/PageShell.tsx.")
			},
			want:   []string{".archcore/b.doc.md", ".archcore/a.rule.md"},
			reason: ReasonFile,
		},
		{
			name: "accepted outranks draft at equal match",
			file: "src/api/h.go",
			setup: func(t *testing.T, base string) {
				writeStatusDoc(t, base, "a.spec.md", "Draft", "draft", "Covers src/api/.")
				writeStatusDoc(t, base, "b.spec.md", "Accepted", "accepted", "Covers src/api/.")
			},
			want:   []string{".archcore/b.spec.md", ".archcore/a.spec.md"},
			reason: ReasonDirectory,
		},
		{
			name: "more mentions outrank fewer at equal type",
			file: "src/api/h.go",
			setup: func(t *testing.T, base string) {
				writeAlignmentDoc(t, base, "a.adr.md", "Once", "Covers src/api/.")
				writeAlignmentDoc(t, base, "b.adr.md", "Twice", "Covers src/api/ and src/api/ again.")
			},
			want:   []string{".archcore/b.adr.md", ".archcore/a.adr.md"},
			reason: ReasonDirectory,
		},
		{
			name: "a doc ranks below a guide",
			file: "src/api/h.go",
			setup: func(t *testing.T, base string) {
				writeAlignmentDoc(t, base, "a.doc.md", "Doc", "Covers src/api/.")
				writeAlignmentDoc(t, base, "b.guide.md", "Guide", "Covers src/api/.")
			},
			want:   []string{".archcore/b.guide.md", ".archcore/a.doc.md"},
			reason: ReasonDirectory,
		},
		{
			name: "a generic file name does not count as naming the file",
			file: "src/app/page.tsx",
			setup: func(t *testing.T, base string) {
				writeAlignmentDoc(t, base, "a.doc.md", "Other Page", "Another page.tsx elsewhere.")
			},
			want: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := setupArchcoreDir(t)
			tt.setup(t, base)

			fc, err := ResolveFileContext(base, tt.file)
			if err != nil {
				t.Fatalf("ResolveFileContext: %v", err)
			}
			var got []string
			for _, row := range fc.Matched {
				got = append(got, row.Doc.Path)
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("matched = %v, want %v", got, tt.want)
			}
			if len(fc.Matched) > 0 && fc.Matched[0].Reason != tt.reason {
				t.Errorf("first reason = %q, want %q", fc.Matched[0].Reason, tt.reason)
			}
		})
	}
}

// TestResolveFileContext_GeneralRules pins pathless-rules-are-general.adr and
// behaviors 7 and 24: a rule or cpat of either status and an accepted adr naming
// no path of this project; accepted rows first, then a rule before an adr.
func TestResolveFileContext_GeneralRules(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	mkdirs(t, base, "lib/shared")
	writeAlignmentDoc(t, base, "guard.rule.md", "Guard Clauses", "Return early.")
	writeAlignmentDoc(t, base, "tests.rule.md", "Test Titles", "Use @testing-library/react in component tests.")
	writeAlignmentDoc(t, base, "scoped.rule.md", "Scoped", "Only for lib/shared/ helpers.")
	writeAlignmentDoc(t, base, "naming.cpat.md", "Naming Change", "Handlers are named handle*.")
	writeAlignmentDoc(t, base, "why.adr.md", "Decision", "No path here.")
	writeStatusDoc(t, base, "draft.rule.md", "Draft Rule", "draft", "No path here.")
	writeStatusDoc(t, base, "draft.adr.md", "Draft Decision", "draft", "No path here.")
	writeAlignmentDoc(t, base, "scoped.adr.md", "Scoped Decision", "Only for lib/shared/ helpers.")

	fc, err := ResolveFileContext(base, "src/api/h.go")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range fc.General {
		got = append(got, row.Doc.Path)
	}
	want := []string{".archcore/guard.rule.md", ".archcore/tests.rule.md", ".archcore/naming.cpat.md", ".archcore/why.adr.md", ".archcore/draft.rule.md"}
	if !slices.Equal(got, want) {
		t.Errorf("general = %v, want %v", got, want)
	}
}

// TestCodeAlignment_DraftRules: a draft rule reaches the edit marked as a draft,
// after the accepted rows of the same scope, and the remainder call returns it.
func TestCodeAlignment_DraftRules(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeStatusDoc(t, base, "a-glob.rule.md", "Glob Draft", "draft", "Applies to `src/**/*.go`.")
	writeStatusDoc(t, base, "a-kind.rule.md", "Kind Draft", "draft", "Name them `*.gen.go`.")
	writeStatusDoc(t, base, "a-none.rule.md", "No Status", "", "Return early.")
	writeStatusDoc(t, base, "a-refused.rule.md", "Refused", "rejected", "Return late.")
	writeAlignmentDoc(t, base, "b-guard.rule.md", "Guard", "Return early.")

	got := CodeAlignment(base, "src/api/h.gen.go")

	last := -1
	for _, want := range []string{
		"Kind Draft [.archcore/a-kind.rule.md] [draft]\n", "Rules that apply to this file:\n",
		"Glob Draft [.archcore/a-glob.rule.md] [draft]\n", "Guard [.archcore/b-guard.rule.md]\n",
		"No Status [.archcore/a-none.rule.md] [draft]\n",
	} {
		at := strings.Index(got, want)
		if at <= last {
			t.Fatalf("%q missing or out of order:\n%s", want, got)
		}
		last = at
	}
	if strings.Contains(got, "Refused") {
		t.Errorf("a rejected rule reached the edit:\n%s", got)
	}
}

func TestMoreGeneralCall(t *testing.T) {
	t.Parallel()
	row := func(kind templates.DocumentType, status templates.DocStatus) ContextRow {
		return ContextRow{Doc: docs.Document{Type: kind, Status: status}}
	}
	accepted, draft := row(templates.TypeRule, templates.StatusAccepted), row(templates.TypeRule, templates.StatusDraft)
	adr := row(templates.TypeADR, templates.StatusAccepted)
	tests := []struct {
		name    string
		omitted []ContextRow
		want    string
	}{
		{"accepted rules", []ContextRow{accepted}, `list_documents(types=["rule","cpat"], status="accepted")`},
		{"an adr", []ContextRow{accepted, adr}, `list_documents(types=["rule","cpat","adr"], status="accepted")`},
		{"a draft rule", []ContextRow{accepted, draft}, `list_documents(types=["rule","cpat"])`},
		{"an adr and a draft rule", []ContextRow{adr, draft}, `list_documents(types=["rule","cpat","adr"])`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := MoreGeneralCall(tt.omitted); got != tt.want {
				t.Errorf("MoreGeneralCall = %s, want %s", got, tt.want)
			}
		})
	}
}

// TestCodeAlignment_OutsideSourceRoots pins behavior 11: a root config file
// still gets the documents naming it and the general rules.
func TestCodeAlignment_OutsideSourceRoots(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeAlignmentDoc(t, base, "vitest.doc.md", "Vitest Config", "Settings live in vitest.config.mjs.")
	writeAlignmentDoc(t, base, "guard.rule.md", "Guard Clauses", "Return early.")

	got := CodeAlignment(base, "vitest.config.mjs")

	for _, want := range []string{"Vitest Config", "Rules that apply to this file:", "Guard Clauses"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
}

// TestCodeAlignment_StaysInsideTheRuneBudget pins the hook constraint: long
// titles drop general rows first, and the remainder is stated.
func TestCodeAlignment_StaysInsideTheRuneBudget(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	long := strings.Repeat("Очень длинный заголовок правила ", 6)
	for i := range 12 {
		writeAlignmentDoc(t, base, fmt.Sprintf("g-%02d.rule.md", i), fmt.Sprintf("%s %d", long, i), "Return early.")
	}
	for i := range 5 {
		writeAlignmentDoc(t, base, fmt.Sprintf("m-%d.rule.md", i), fmt.Sprintf("%s m%d", long, i), "Applies to src/api/ code.")
	}

	got := CodeAlignment(base, "src/api/h.go")

	if n := len([]rune(got)); n > maxAlignmentRunes {
		t.Errorf("hook text holds %d runes, cap %d", n, maxAlignmentRunes)
	}
	if !strings.Contains(got, `list_documents(types=["rule","cpat"], status="accepted")`) {
		t.Errorf("general remainder line missing:\n%s", got)
	}
}

// TestResolveFileContext_Kind: an accepted rule or cpat naming the file's
// compound extension governs every file of that kind, between file and
// directory matches.
func TestCountStandalone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		content string
		want    int
	}{
		{"Name tests *.test.tsx", 1},
		{"Use `.test.tsx` files", 1},
		{".test.tsx at the start", 1},
		{"See `Form.test.tsx`", 0},
		{"`a-b.test.tsx` and `*.test.tsx`", 1},
		{"no extension here", 0},
		{"Use `.test.tsxx` files", 0},
	}
	for _, tt := range tests {
		if got := countStandalone(tt.content, ".test.tsx"); got != tt.want {
			t.Errorf("countStandalone(%q) = %d, want %d", tt.content, got, tt.want)
		}
	}
}

func TestCountPathMentions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		content string
		want    int
	}{
		{"Edit src/index.ts carefully", 1},
		{"See `@src/index.ts`.", 1},
		{"See ./src/index.ts", 1},
		{"src/index.ts", 1},
		{"Edit packages/web/src/index.ts", 0},
		{"Edit lib.src/index.ts", 0},
		{"Edit src/index.tsx", 0},
		{"Edit ../src/index.ts", 0},
	}
	for _, tt := range tests {
		if got := countPathMentions(tt.content, "src/index.ts"); got != tt.want {
			t.Errorf("countPathMentions(%q) = %d, want %d", tt.content, got, tt.want)
		}
	}
	if got := countPathMentions("Under packages/web/src/ only", "src/"); got != 0 {
		t.Errorf("a nested directory counted as src/: %d", got)
	}
	if got := countPathMentions("Under src/api/ only", "src/"); got != 1 {
		t.Errorf("a directory token followed by a path did not count: %d", got)
	}
}

func TestResolveFileContext_Kind(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		file string
		want map[string]ContextReason // path -> reason; absent paths must not be matched
	}{
		{
			name: "a test file gets the rule naming .test.tsx as kind",
			file: "src/components/Foo/Foo.test.tsx",
			want: map[string]ContextReason{".archcore/tests.rule.md": ReasonKind},
		},
		{
			name: "a plain component file does not",
			file: "src/components/Foo/Foo.tsx",
			want: map[string]ContextReason{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := setupArchcoreDir(t)
			mkdirs(t, base, "src/components")
			writeAlignmentDoc(t, base, "tests.rule.md", "Test Files", "Name tests *.test.tsx next to their sources.")
			writeAlignmentDoc(t, base, "tests.adr.md", "Test Decision", "We chose *.test.tsx files.")
			writeAlignmentDoc(t, base, "promo.rule.md", "Promo Flow", "Covered by `PromoForm.test.tsx` and `PromoQuery.test.tsx`.")
			writeAlignmentDoc(t, base, "dir.rule.md", "Components", "Applies to src/components/Foo/ code.")

			fc, err := ResolveFileContext(base, tt.file)
			if err != nil {
				t.Fatal(err)
			}
			got := make(map[string]ContextReason)
			var order []ContextReason
			for _, row := range fc.Matched {
				got[row.Doc.Path] = row.Reason
				order = append(order, row.Reason)
			}
			if !maps.Equal(got, tt.want) {
				t.Errorf("matched = %v, want %v", got, tt.want)
			}
			if !slices.IsSortedFunc(order, func(a, b ContextReason) int { return reasonRank[a] - reasonRank[b] }) {
				t.Errorf("reasons out of order: %v", order)
			}
		})
	}
}

func TestResolveFileContext_RefusesPathsItCannotServe(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	tests := []struct {
		name string
		path string
		want error
	}{
		{name: "relative escape", path: "../other/x.go", want: ErrOutsideProject},
		{name: "absolute outside", path: filepath.Join(filepath.Dir(base), "x.go"), want: ErrOutsideProject},
		{name: "archcore document", path: ".archcore/a.rule.md", want: ErrArchcoreDocPath},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ResolveFileContext(base, tt.path); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// TestResolveFileContext_LocalGeneralRulesLead pins behavior 17: ten global
// pathless rules sort before local ones by path, and must not hide them.
func TestResolveFileContext_LocalGeneralRulesLead(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	base := filepath.Join(root, "project")
	mkdirs(t, root, "project/.archcore", "org/.archcore")
	testsupport.WriteFile(t, base, ".archcore/settings.json",
		`{"sync":"none","globals":[{"id":"org","path":"../org/.archcore"}]}`)
	for i := range 10 {
		testsupport.WriteFile(t, root, fmt.Sprintf("org/.archcore/g%02d.rule.md", i),
			fmt.Sprintf("---\ntitle: \"Global %d\"\nstatus: accepted\n---\n\nNo path here.\n", i))
	}
	writeAlignmentDoc(t, base, "local-a.rule.md", "Local A", "No path here.")
	writeAlignmentDoc(t, base, "local-b.rule.md", "Local B", "No path here.")

	fc, err := ResolveFileContext(base, "src/api/h.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(fc.General) != 12 {
		t.Fatalf("general rows = %d, want 12", len(fc.General))
	}
	for i, row := range fc.General[:2] {
		if !row.Doc.IsLocal() {
			t.Errorf("general[%d] = %s, want a local rule", i, row.Doc.Path)
		}
	}
}

// TestResolveFileContext_SharedBaseName pins behavior 19 and failure 5 of
// file-context-resolution.spec.
func TestResolveFileContext_SharedBaseName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		git     bool
		tracked []string
		file    string
		doc     string
		want    int
	}{
		{name: "a name two tracked files share matches only by path", git: true,
			tracked: []string{"a/settings.json", "b/settings.json"}, file: "a/settings.json", want: 0},
		{name: "a new file sharing a tracked name matches only by path", git: true,
			tracked: []string{"b/settings.json"}, file: "a/settings.json", want: 0},
		{name: "a name one tracked file carries still matches", git: true,
			tracked: []string{"a/settings.json", "b/other.json"}, file: "a/settings.json", want: 1},
		{name: "a project outside git keeps the generic-stem rule only", git: false,
			tracked: []string{"a/settings.json", "b/settings.json"}, file: "a/settings.json", want: 1},
		{name: "a longer name does not name the file", git: false,
			tracked: []string{"a/sync_settings.json"}, file: "a/settings.json", doc: "Each sync_settings.json holds the mode.", want: 0},
		{name: "a dotted name does not name the file", git: false,
			tracked: []string{"a/settings.json"}, file: "a/settings.json", doc: "The .settings.json file is separate.", want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := setupArchcoreDir(t)
			body := cmp.Or(tt.doc, "Each settings.json holds the sync mode.")
			writeAlignmentDoc(t, base, "s.doc.md", "Settings", body)
			for _, p := range tt.tracked {
				writeAt(t, base, p, "{}")
			}
			if tt.git {
				testsupport.NewGitRepo(t, base)
				gitCommit(t, base, "initial")
			}

			fc, err := ResolveFileContext(base, tt.file)
			if err != nil {
				t.Fatal(err)
			}
			if len(fc.Matched) != tt.want {
				t.Errorf("matched rows = %d, want %d", len(fc.Matched), tt.want)
			}
		})
	}
}

// TestResolveFileContext_SharedNameRule pins behavior 20: an accepted rule on a
// shared base name reaches every file of that name; a draft rule and a decision do not.
func TestResolveFileContext_SharedNameRule(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeAlignmentDoc(t, base, "format.rule.md", "Settings Format", "Every settings.json declares sync first.")
	writeAlignmentDoc(t, base, "one.adr.md", "One Settings", "This settings.json sets sync to none.")
	writeStatusDoc(t, base, "draft.rule.md", "Draft Format", "draft", "Every settings.json sorts its keys.")
	for _, p := range []string{"a/settings.json", "b/settings.json"} {
		writeAt(t, base, p, "{}")
	}
	testsupport.NewGitRepo(t, base)
	gitCommit(t, base, "initial")

	fc, err := ResolveFileContext(base, "a/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(fc.Matched) != 1 || fc.Matched[0].Doc.Path != ".archcore/format.rule.md" || fc.Matched[0].Reason != ReasonKind {
		t.Fatalf("matched = %+v, want only format.rule.md with reason kind", fc.Matched)
	}
}

func TestWriteContextRow_NamesTheSource(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	writeContextRow(&b, ContextRow{Doc: docs.Document{
		Type: "rule", Title: "Org Logging", Path: "../org/.archcore/logging.rule.md",
		Status: "accepted", SourceKind: docs.SourceKindGlobal, SourceID: "org",
	}})
	if got, want := b.String(), "- rule: Org Logging [../org/.archcore/logging.rule.md] [source:org]\n"; got != want {
		t.Errorf("row = %q, want %q", got, want)
	}
}

// TestResolveFileContext_RuleScope pins file-context-resolution.spec §21–22: a
// rule's own glob or directory scope reaches the file outside every source root,
// and a higher directory counts only when a document names it as itself.
func TestResolveFileContext_RuleScope(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		file    string
		body    string
		reason  ContextReason
		general bool
	}{
		{name: "a ** glob outside the source roots", file: "Apps/Notes/Home/HomeView.swift", body: "Binds `Apps/Notes/**/*.swift`.", reason: ReasonKind, general: true},
		{name: "a one-star glob stays in its segment", file: "Server/api/sync.go", body: "Binds `Server/*.go`."},
		{name: "a one-star glob in its own directory", file: "Server/sync.go", body: "Binds `Server/*.go`.", reason: ReasonKind, general: true},
		{name: "a directory named as itself", file: "Server/api/sync.go", body: "Binds `Server/` code.", reason: ReasonDirectory, general: true},
		{name: "a directory without its slash", file: "Apps/Notes/HomeView.swift", body: "Binds `Apps/Notes` code.", reason: ReasonDirectory, general: true},
		{name: "a path through a higher directory is a sibling", file: "src/features/Book/server/load.ts", body: "See `src/features/Promo/Sale.tsx`."},
		{name: "a one-segment word is not a directory", file: "Server/sync.go", body: "The Server answers."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			base := setupArchcoreDir(t)
			mkdirs(t, base, "Apps/Notes/Home", "Server/api", "src/features/Book/server", "src/features/Promo")
			writeAlignmentDoc(t, base, "scope.rule.md", "Scope", tt.body)

			fc, err := ResolveFileContext(base, tt.file)
			if err != nil {
				t.Fatal(err)
			}
			if len(fc.Matched) != 0 {
				t.Errorf("matched = %v, want none", fc.Matched)
			}
			var got []ContextRow
			for _, row := range fc.General {
				if row.Doc.Path == ".archcore/scope.rule.md" && row.Reason != ReasonGeneral {
					got = append(got, row)
				}
			}
			if tt.general != (len(got) == 1) || len(got) == 1 && got[0].Reason != tt.reason {
				t.Errorf("scoped rows = %+v, want reason %q present=%v", got, tt.reason, tt.general)
			}
		})
	}
}

func TestResolveFileContext_NarrowestScopeLeads(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	mkdirs(t, base, "Apps/Notes")
	writeAlignmentDoc(t, base, "a-broad.rule.md", "Broad", "Binds `Apps/**`.")
	writeAlignmentDoc(t, base, "b-narrow.rule.md", "Narrow", "Binds `Apps/Notes/**/*.swift`.")
	writeAlignmentDoc(t, base, "c-pathless.rule.md", "Pathless", "Return early.")

	fc, err := ResolveFileContext(base, "Apps/Notes/HomeView.swift")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, row := range fc.General {
		got = append(got, row.Doc.Path)
	}
	want := []string{".archcore/b-narrow.rule.md", ".archcore/a-broad.rule.md", ".archcore/c-pathless.rule.md"}
	if !slices.Equal(got, want) {
		t.Errorf("rules part = %v, want %v", got, want)
	}
}

// TestResolveFileContext_PathlessADRsAreSurfaced pins the D4 amendment of
// pathless-rules-are-general.adr: an accepted adr that names no path reaches the
// hook and for_path as a general row.
func TestResolveFileContext_PathlessADRsAreSurfaced(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeAlignmentDoc(t, base, "proof.adr.md", "Proof-Tracked Plans", "A checked task carries its proof.")

	got := CodeAlignment(base, "src/docs/plan_progress.go")

	for _, want := range []string{"Rules that apply to this file:", "- adr: Proof-Tracked Plans [.archcore/proof.adr.md]"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
}

// TestResolveFileContext_PathlessADRsDoNotDisplaceRules: with more general rows
// than the cap, the cut drops every adr before any rule, and the remainder call
// names adr so the agent can list what was cut.
func TestResolveFileContext_PathlessADRsDoNotDisplaceRules(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	for i := range 3 {
		writeAlignmentDoc(t, base, fmt.Sprintf("a-%d.adr.md", i), fmt.Sprintf("Decision %d", i), "No path here.")
	}
	for i := range MaxContextGeneral {
		writeAlignmentDoc(t, base, fmt.Sprintf("z-%02d.rule.md", i), fmt.Sprintf("Rule %d", i), "Return early.")
	}

	fc, err := ResolveFileContext(base, "src/api/h.go")
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range fc.General[:MaxContextGeneral] {
		if row.Doc.Type != "rule" {
			t.Errorf("general row %d is %s %s; every rule must rank before an adr", i, row.Doc.Type, row.Doc.Path)
		}
	}
	got := CodeAlignment(base, "src/api/h.go")
	if strings.Contains(got, "Decision 0") {
		t.Errorf("an adr displaced a rule under the cap:\n%s", got)
	}
	if !strings.Contains(got, `… and 3 more — list_documents(types=["rule","cpat","adr"], status="accepted")`) {
		t.Errorf("the remainder line does not name the cut adrs:\n%s", got)
	}
}
