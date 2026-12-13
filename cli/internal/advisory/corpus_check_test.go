package advisory

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"archcore-cli/internal/docs"
	"archcore-cli/internal/testsupport"
)

// TestCheckCorpus_SettlesEachKind pins corpus-check.spec: every kind reports its
// seeded defect and stays silent on the look-alike beside it.
func TestCheckCorpus_SettlesEachKind(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/api/handler.go", "package api\n\n// see checkout-flow.spec and missing-doc.rule\nfunc ServeOrder() {}\n\nconst label = \"Оформить заказ\"\n\nfunc renderCartTotal() {\n\tvalue := computeTotalPrice(order)\n\treturn formatCurrency(value)\n}\n")
	writeAt(t, base, "src/api/data.ts", "const x = data.plan; // Foo.spec.ts; the plan; feed spec §3\n")
	writeAt(t, base, "src/api/README.md", "Contract: `.archcore/audio-gate.spec.md`.\n")
	writeAt(t, base, "src/api/promo.go", "package api\n\n// The contract is promo-banner.spec.\nimport _ \"./promo-gone.spec.ts\"\n")
	writeAt(t, base, "src/app/(shop)/page.tsx", "export default 1\n")
	writeArchcoreDoc(t, base, "promo-banner.spec.md", "---\ntitle: Promo\nstatus: draft\n---\n\nThe banner shows a promo.\n")
	writeArchcoreDoc(t, base, "short.doc.md", "---\ntitle: Short\nstatus: accepted\n---\n\n"+
		"```go\nvalue := computeTotalPrice(order)\nreturn formatCurrency(value)\nfunc renderCartTotal() {\n}\nx++\ny--\nz = 1\n```\n")
	writeArchcoreDoc(t, base, "feed.spec.md", "---\ntitle: Feed\nstatus: draft\n---\n\nThe feed lists cards.\n")
	writeArchcoreDoc(t, base, "audio-gate.spec.md", "---\ntitle: Gate\nstatus: draft\n---\n\nThe gate asks for sign-in.\n")
	writeArchcoreDoc(t, base, "layout.rule.md", "---\ntitle: Layout\nstatus: accepted\n---\n\n"+
		"1. The author MUST edit `src/api/*.py`, `src/*`, and `src/api/*.go`; the screen MUST call `DrawLedger`.\n"+
		"2. The screen MUST NOT call `LegacyDrawCall`.\n3. Errors MUST be named `XxxFailure`.\n")
	writeArchcoreDoc(t, base, "checkout-flow.spec.md", "---\ntitle: Checkout\nstatus: draft\n---\n\n"+
		"The button reads «Оформить заказ» and the banner reads «Входящие».\n"+
		"1. The «Корзина» screen MUST NOT show a «+» button.\n"+
		"`ServeOrder` handles it; `RenderCart` draws it. `isLegacyMode` was removed.\n"+
		"See `src/api/handler.go` and `src/api/gone.go` and `src/api/handler.go:12`.\n"+
		"The page `src/app/(shop)/page.tsx` replaced `src/app/(shop)/cart.tsx`.\n"+
		"The checkout MUST call `src/app/(shop)/pay.tsx`.\n")
	writeArchcoreDoc(t, base, "cart.doc.md", "---\ntitle: Cart\nstatus: accepted\n---\n\n"+
		"```go\nvalue := computeTotalPrice(order)\nreturn formatCurrency(value)\nfunc renderCartTotal() {\n```\n"+
		"The robot reads the cache but never writes it, so a crawler cannot poison an entry for people.\n")
	writeArchcoreDoc(t, base, "cache.rule.md", "---\ntitle: Cache\nstatus: accepted\n---\n\n"+
		"1. The robot reads the cache but never writes it, so a crawler cannot poison an entry for people.\n")
	gitCommit(t, base, "seed")

	got, err := CheckCorpusFor(context.Background(), base, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[CheckKind]string{
		CheckUnresolvedPath: "src/api/gone.go",
		"route-group":       "src/app/(shop)/pay.tsx",
		"sentence-end":      ".archcore/promo-banner.spec.md",
		// The unmatched glob, the loose citation, and the README citation.
		"glob":                 "src/api/*.py",
		"loose":                ".archcore/feed.spec.md",
		"readme":               ".archcore/audio-gate.spec.md",
		CheckLineAnchor:        "src/api/handler.go:12",
		CheckMissingIdentifier: "DrawLedger",
		"identifier":           "RenderCart",
		CheckMissingString:     "Входящие",
		"forbidden-on-screen":  "Корзина",
		CheckDraftCitedByCode:  ".archcore/checkout-flow.spec.md",
		CheckDanglingCodeCite:  "missing-doc.rule",
		CheckDuplicateText:     ".archcore/cache.rule.md",
		CheckRestatedCode:      ".archcore/cart.doc.md",
	}
	seen := map[CheckKind][]string{}
	for _, f := range got.Findings {
		seen[f.Kind] = append(seen[f.Kind], f.Subject+f.Doc)
		switch {
		case f.Kind == CheckMissingIdentifier && f.Subject == "ServeOrder",
			f.Kind == CheckMissingString && f.Subject == "Оформить заказ",
			f.Kind == CheckDanglingCodeCite && f.Subject != "missing-doc.rule",
			f.Kind == CheckUnresolvedPath && (f.Subject == "src/api/handler.go" || f.Subject == "src/app/(shop)/page.tsx"),
			f.Kind == CheckRestatedCode && f.Doc == ".archcore/short.doc.md",
			f.Kind == CheckUnresolvedPath && (f.Subject == "src/api/*.go" || f.Subject == "src/*"),
			f.Kind == CheckDanglingCodeCite && strings.HasPrefix(f.Subject, "the."),
			f.Kind == CheckMissingIdentifier && (f.Subject == "LegacyDrawCall" || f.Subject == "XxxFailure"):
			t.Errorf("look-alike reported: %+v", f)
		case f.Kind == CheckMissingString && f.Subject == "Входящие" && !strings.Contains(f.Line, "banner reads"):
			t.Errorf("a finding must carry its cited line: %+v", f)
		case f.Kind == CheckMissingIdentifier && f.Subject == "isLegacyMode" && !f.Historical,
			f.Kind == CheckUnresolvedPath && f.Subject == "src/app/(shop)/cart.tsx" && !f.Historical:
			t.Errorf("a removal line must be marked historical: %+v", f)
		case f.Kind == CheckUnresolvedPath && f.Subject == "src/app/(shop)/pay.tsx" && f.Historical:
			t.Errorf("a live path claim was marked historical: %+v", f)
		}
	}
	alias := map[CheckKind]CheckKind{"glob": CheckUnresolvedPath, "loose": CheckDraftCitedByCode, "readme": CheckDraftCitedByCode, "identifier": CheckMissingIdentifier, "route-group": CheckUnresolvedPath, "sentence-end": CheckDraftCitedByCode, "forbidden-on-screen": CheckMissingString}
	for kind, subject := range want {
		found := false
		for _, s := range seen[cmp.Or(alias[kind], kind)] {
			found = found || strings.Contains(s, subject)
		}
		if !found {
			t.Errorf("%s: want a finding on %q, got %v", kind, subject, seen[kind])
		}
	}
}

// TestCheckCorpus_AcceptedNormativeLeads pins the order a reader who stops early
// relies on: a live normative claim of an accepted document comes first.
func TestCheckCorpus_AcceptedNormativeLeads(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/a.go", "package a\n")
	writeArchcoreDoc(t, base, "a-draft.spec.md", "---\ntitle: A\nstatus: draft\n---\n\n1. The screen MUST call `DraftOnlyCall`.\n")
	writeArchcoreDoc(t, base, "b-prose.spec.md", "---\ntitle: B\nstatus: accepted\n---\n\nThe screen calls `ProseOnlyCall`.\n")
	writeArchcoreDoc(t, base, "c-bound.spec.md", "---\ntitle: C\nstatus: accepted\n---\n\nThe screen draws `BoundCall`.\n\n1. The screen MUST call `BoundCall`.\n")
	gitCommit(t, base, "seed")
	got, err := CheckCorpusFor(context.Background(), base, nil)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, f := range got.Findings {
		if f.Kind == CheckMissingIdentifier {
			order = append(order, f.Subject)
		}
	}
	if strings.Join(order, ",") != "BoundCall,ProseOnlyCall,DraftOnlyCall" {
		t.Errorf("order = %v, want accepted normative, accepted prose, draft", order)
	}
}

// TestCheckCorpus_MovedPathNamesItsTarget pins the evidence of a cited path that
// a commit renamed: the reviewer fixes the citation without a search.
func TestCheckCorpus_MovedPathNamesItsTarget(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/old_name.go", "package src\n\nfunc Keep() {}\n")
	gitCommit(t, base, "add")
	if err := os.Rename(filepath.Join(base, "src", "old_name.go"), filepath.Join(base, "src", "new_name.go")); err != nil {
		t.Fatal(err)
	}
	gitCommit(t, base, "move")
	writeArchcoreDoc(t, base, "a.spec.md", "---\ntitle: A\nstatus: accepted\n---\n\nSee `src/old_name.go`.\n")
	gitCommit(t, base, "doc")

	got, err := CheckCorpusFor(context.Background(), base, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Findings {
		if f.Kind == CheckUnresolvedPath && f.Subject == "src/old_name.go" {
			if !strings.HasSuffix(f.Evidence, " moved to src/new_name.go") {
				t.Errorf("evidence = %q, want the moved-to path", f.Evidence)
			}
			return
		}
	}
	t.Errorf("no unresolved_path finding on the moved path: %+v", got.Findings)
}

// TestCheckCorpus_OutsideGitSkipsWithReason pins the advisory read of the tracked
// files: outside a work tree, every kind that needs them is skipped with a
// reason, and the others still run.
func TestCheckCorpus_OutsideGitSkipsWithReason(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeArchcoreDoc(t, base, "a.spec.md", "---\ntitle: A\nstatus: accepted\n---\n\nSee `src/a.go:12`.\n")

	got, err := CheckCorpusFor(context.Background(), base, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []CheckKind{CheckUnresolvedPath, CheckMissingIdentifier, CheckMissingString, CheckDraftCitedByCode, CheckDanglingCodeCite, CheckRestatedCode} {
		if got.Skipped[k] == "" {
			t.Errorf("%s: want a skip reason, got %v", k, got.Skipped)
		}
	}
	if got.Totals[CheckLineAnchor] != 1 {
		t.Errorf("line_anchor must still run outside git: %+v", got)
	}
}

func linesOf(n int) string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = fmt.Sprintf("Line %d.", i+1)
	}
	return strings.Join(lines, "\n")
}

// TestCheckOversize pins corpus-check.spec#35: a body past the cap of its type
// is one oversize finding, at the cap it is none, and an uncapped type is none.
func TestCheckOversize(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeArchcoreDoc(t, base, "at-cap.spec.md", "---\ntitle: A\nstatus: draft\n---\n\n"+linesOf(120)+"\n")
	writeArchcoreDoc(t, base, "past-cap.spec.md", "---\ntitle: B\nstatus: draft\n---\n\n"+linesOf(121)+"\n")
	writeArchcoreDoc(t, base, "long.plan.md", "---\ntitle: C\nstatus: draft\n---\n\n"+linesOf(500)+"\n")
	writeArchcoreDoc(t, base, "gone.spec.md", "---\ntitle: D\nstatus: rejected\n---\n\n"+linesOf(200)+"\n")
	gitCommit(t, base, "seed")

	var got []CheckFinding
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckOversize {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0].Doc != ".archcore/past-cap.spec.md" || got[0].Count != 121 || got[0].Evidence != "cap 120" {
		t.Errorf("oversize = %+v, want one on past-cap.spec.md with count 121 and cap 120", got)
	}
}

// TestCheckJournal pins corpus-check.spec#36: a revision paragraph is one journal
// finding with the hit count and the first hit; a fenced look-alike, a plan, and
// a spec without surface are none.
func TestCheckJournal(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	revision := "Revision 2026-12-01: the cap moved to 120.\n\nRevision 2026-12-05: the cap moved back.\n"
	writeArchcoreDoc(t, base, "dated.rule.md", "---\ntitle: A\nstatus: accepted\n---\n\nThe author MUST cite.\n\n"+revision)
	writeArchcoreDoc(t, base, "fenced.rule.md", "---\ntitle: B\nstatus: accepted\n---\n\nThe author MUST cite.\n\n```text\n"+revision+"```\n")
	writeArchcoreDoc(t, base, "dated.plan.md", "---\ntitle: C\nstatus: draft\n---\n\n"+revision)
	writeArchcoreDoc(t, base, "legacy.spec.md", "---\ntitle: D\nstatus: draft\n---\n\n"+revision)
	writeArchcoreDoc(t, base, "surfaced.spec.md", "---\ntitle: E\nstatus: draft\nsurface: behavior\n---\n\n"+revision)
	gitCommit(t, base, "seed")

	got := map[string]CheckFinding{}
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckJournal {
			got[f.Doc] = f
		}
	}
	if len(got) != 2 {
		t.Errorf("journal findings = %+v, want dated.rule.md and surfaced.spec.md only", got)
	}
	for _, doc := range []string{".archcore/dated.rule.md", ".archcore/surfaced.spec.md"} {
		f := got[doc]
		if f.Count != 2 || !strings.Contains(f.Line, "revision or dated decision") {
			t.Errorf("%s: finding = %+v, want count 2 and the first hit in line", doc, f)
		}
	}
}

// TestCheckCorpus_PathEvidenceCallsGitOncePerPathAndCommit pins
// corpus-check.spec#38: the evidence of every unresolved path comes from one
// log -1 per path and one diff-tree per distinct newest commit, keeps the
// moved-to form, and never lists a full diff.
func TestCheckCorpus_PathEvidenceCallsGitOncePerPathAndCommit(t *testing.T) {
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	base := stalenessRepo(t)
	writeAt(t, base, "src/a.go", "package src\n\nfunc KeepAlpha() {}\n")
	writeAt(t, base, "src/b.go", "package src\n\nfunc KeepBravo() {}\n")
	writeAt(t, base, "src/c.go", "package src\n\nfunc KeepCharlie() {}\n")
	gitCommit(t, base, "add")
	testsupport.RunGit(t, base, "mv", "src/a.go", "src/alpha.go")
	testsupport.RunGit(t, base, "rm", "-q", "src/b.go")
	gitCommit(t, base, "move")
	writeArchcoreDoc(t, base, "a.spec.md", "---\ntitle: A\nstatus: accepted\n---\n\nSee `src/a.go`, `src/b.go`, and `src/never.go`.\n")
	gitCommit(t, base, "doc")

	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	wrapper := "#!/bin/sh\necho \"$*\" >> '" + calls + "'\nexec '" + realGit + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	evidence := map[string]string{}
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckUnresolvedPath {
			evidence[f.Subject] = f.Evidence
		}
	}
	if !strings.HasSuffix(evidence["src/a.go"], " moved to src/alpha.go") || strings.Contains(evidence["src/b.go"], "moved") ||
		evidence["src/b.go"] == "never-tracked" || evidence["src/never.go"] != "never-tracked" {
		t.Errorf("evidence = %q, want a move, a commit, and never-tracked", evidence)
	}
	log, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	logs, diffs := strings.Count(string(log), " log -1 "), strings.Count(string(log), " diff-tree ")
	if logs != 3 || diffs != 1 || strings.Contains(string(log), "--full-diff") || strings.Contains(string(log), " show ") {
		t.Errorf("git log -1 calls = %d, diff-tree calls = %d, want 3 and 1, no show and no --full-diff:\n%s", logs, diffs, log)
	}
}

// TestCheckCorpus_MovedDirectoryNamesItsTarget pins corpus-check.spec#3 for a
// directory: a cited directory moved as a whole names its new directory.
func TestCheckCorpus_MovedDirectoryNamesItsTarget(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/old/a.go", "package old\n\nfunc KeepAlpha() {}\n")
	writeAt(t, base, "src/old/b.go", "package old\n\nfunc KeepBravo() {}\n")
	gitCommit(t, base, "add")
	testsupport.RunGit(t, base, "mv", "src/old", "src/next")
	gitCommit(t, base, "move")
	writeArchcoreDoc(t, base, "a.spec.md", "---\ntitle: A\nstatus: accepted\n---\n\nThe handlers live in `src/old/`.\n")
	gitCommit(t, base, "doc")

	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckUnresolvedPath && f.Subject == "src/old/" {
			if !strings.HasSuffix(f.Evidence, " moved to src/next/") {
				t.Errorf("evidence = %q, want the moved-to directory", f.Evidence)
			}
			return
		}
	}
	t.Errorf("no unresolved_path finding on the moved directory")
}

// TestReadScanned_SkipsFilesPastTheCap pins the size cap of the scan after the
// per-file stat moved onto the open descriptor.
func TestReadScanned_SkipsFilesPastTheCap(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	at := filepath.Join(dir, "at-cap.go")
	past := filepath.Join(dir, "past-cap.go")
	if err := os.WriteFile(at, make([]byte, maxScannedFileBytes), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(past, make([]byte, maxScannedFileBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if data, ok := readScanned(at); !ok || len(data) != maxScannedFileBytes {
		t.Errorf("at the cap: ok = %v, len = %d, want the whole file", ok, len(data))
	}
	if _, ok := readScanned(past); ok {
		t.Errorf("past the cap: the file was read")
	}
	if _, ok := readScanned(filepath.Join(dir, "missing.go")); ok {
		t.Errorf("a missing file was read")
	}
}

// TestCheckCorpus_IdentifierInFenceIsNotACitation pins corpus-check.spec#39: an
// identifier or «string» inside a fenced or indented example claims nothing;
// the same token in prose still does.
func TestCheckCorpus_IdentifierInFenceIsNotACitation(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/a.go", "package src\n")
	writeArchcoreDoc(t, base, "a.spec.md", "---\ntitle: A\nstatus: accepted\n---\n\n"+
		"The handler calls `ProseOnlyCall`.\n\n"+
		"```go\n// `FencedExampleCall` and «Fenced label»\n```\n\n"+
		"    `IndentedBlockCall`\n\n"+
		"- item\n\n  ~~~\n  `NestedFenceCall`\n  ~~~\n\n"+
		"The button reads «Prose label».\n")
	gitCommit(t, base, "seed")

	var got []string
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckMissingIdentifier || f.Kind == CheckMissingString {
			got = append(got, f.Subject)
		}
	}
	slices.Sort(got)
	if want := []string{"Prose label", "ProseOnlyCall"}; !slices.Equal(got, want) {
		t.Errorf("claims = %q, want %q", got, want)
	}
}

// TestCheckCorpus_ProhibitedStringIsNotMissing pins corpus-check.spec#40: a
// «string» quoted after a negated keyword is not missing; the screen named
// before the keyword on the same line still is.
func TestCheckCorpus_ProhibitedStringIsNotMissing(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/a.go", "package src\n")
	writeArchcoreDoc(t, base, "a.spec.md", "---\ntitle: A\nstatus: accepted\n---\n\n"+
		"1. The «Корзина» screen MUST NOT show a «Купить сейчас» button.\n"+
		"2. The «Оплата» screen MUST show «Оплатить».\n")
	gitCommit(t, base, "seed")

	var got []string
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckMissingString {
			got = append(got, f.Subject)
		}
	}
	slices.Sort(got)
	if want := []string{"Корзина", "Оплата", "Оплатить"}; !slices.Equal(got, want) {
		t.Errorf("missing strings = %q, want %q", got, want)
	}
}

// R4-03: a label quoted both before and after the prohibition keyword is still
// claimed by its place before it (corpus-check.spec#10, #40).
func TestCheckCorpus_ForbiddenLabelKeepsTheScreenOfTheSameName(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/a.go", "package src\n")
	writeArchcoreDoc(t, base, "a.spec.md", "---\ntitle: A\nstatus: accepted\n---\n\n"+
		"1. The «Delete» screen MUST NOT show a «Delete» button.\n"+
		"2. The «Home» screen MUST NOT show a «Remove» button.\n")
	gitCommit(t, base, "seed")

	var got []string
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckMissingString {
			got = append(got, f.Subject)
		}
	}
	slices.Sort(got)
	if want := []string{"Delete", "Home"}; !slices.Equal(got, want) {
		t.Errorf("missing strings = %q, want %q", got, want)
	}
}

// TestCheckCorpus_DuplicateInFenceIsIgnored pins corpus-check.spec#41-42: text
// shared only inside code blocks is no duplicate, and a pair's count is the
// number of distinct shared passages, not of overlapping eight-word runs.
func TestCheckCorpus_DuplicateInFenceIsIgnored(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	passage := "The robot reads the cache but never writes it, so a crawler cannot poison an entry for people."
	second := "Every release tag carries the archive checksums and the signed manifest that the installer verifies first."
	fenced := "```text\n" + passage + "\n```\n"
	writeArchcoreDoc(t, base, "a.rule.md", "---\ntitle: A\nstatus: accepted\n---\n\n"+passage+"\n\nUnrelated words here.\n\n"+second+"\n")
	writeArchcoreDoc(t, base, "b.doc.md", "---\ntitle: B\nstatus: accepted\n---\n\n"+passage+"\n\nOther words there.\n\n"+second+"\n")
	writeArchcoreDoc(t, base, "c.doc.md", "---\ntitle: C\nstatus: accepted\n---\n\nIntro.\n\n"+fenced)
	writeArchcoreDoc(t, base, "d.guide.md", "---\ntitle: D\nstatus: accepted\n---\n\nSteps.\n\n"+fenced)
	gitCommit(t, base, "seed")

	var got []CheckFinding
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckDuplicateText {
			got = append(got, f)
		}
	}
	if len(got) != 1 || got[0].Doc != ".archcore/a.rule.md" || got[0].Other != ".archcore/b.doc.md" || got[0].Count != 2 {
		t.Errorf("duplicates = %+v, want one a/b pair with two passages", got)
	}
}

// TestCheckCorpus_DuplicateTextSuggestsOwner pins corpus-check.spec#43: a
// duplicate_text pair names the document whose type keeps the text, rule over
// adr over spec over doc, and names none when the types do not decide.
func TestCheckCorpus_DuplicateTextSuggestsOwner(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	passages := []string{
		"The robot reads the cache but never writes it, so a crawler cannot poison an entry for people.",
		"Every release tag carries the archive checksums and the signed manifest that the installer verifies first.",
		"A session that loses its socket retries twice with a fixed delay and then reports the outage once.",
	}
	shared := func(n int) string { return passages[n-1] + "\n" }
	doc := func(title, body string) string { return "---\ntitle: " + title + "\nstatus: accepted\n---\n\n" + body }
	writeArchcoreDoc(t, base, "a.doc.md", doc("A", shared(1)))
	writeArchcoreDoc(t, base, "b.rule.md", doc("B", shared(1)))
	writeArchcoreDoc(t, base, "c.guide.md", doc("C", shared(2)))
	writeArchcoreDoc(t, base, "d.spec.md", doc("D", shared(2)))
	writeArchcoreDoc(t, base, "e.guide.md", doc("E", shared(3)))
	writeArchcoreDoc(t, base, "f.idea.md", doc("F", shared(3)))
	gitCommit(t, base, "seed")

	got := map[string]string{}
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckDuplicateText {
			got[f.Doc+" "+f.Other] = f.Owner
		}
	}
	want := map[string]string{
		".archcore/a.doc.md .archcore/b.rule.md":   ".archcore/b.rule.md",
		".archcore/c.guide.md .archcore/d.spec.md": ".archcore/d.spec.md",
		".archcore/e.guide.md .archcore/f.idea.md": "",
	}
	if !maps.Equal(got, want) {
		t.Errorf("owners = %q, want %q", got, want)
	}
}

// TestCodeTokens_MatchesThePattern pins that the byte tokenizer yields what the
// identifier pattern it replaced finds.
func TestCodeTokens_MatchesThePattern(t *testing.T) {
	t.Parallel()
	re := regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)
	for _, content := range []string{
		"func Handle9(a_b int) { return 9abc + _x1 }",
		"9lives __init__ ÿname a.b.c x-y Привет z",
		"", "_", "a", "1", "tail_",
	} {
		got := slices.Collect(codeTokens(content))
		if want := re.FindAllString(content, -1); !slices.Equal(got, want) {
			t.Errorf("codeTokens(%q) = %q, want %q", content, got, want)
		}
	}
}

// TestScanCode_OrderIsDeterministic pins the merge of the scan pool: the same
// tree gives the same sets and the same sorted file lists on every run.
func TestScanCode_OrderIsDeterministic(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	var tracked []string
	for i := range 64 {
		rel := fmt.Sprintf("src/p%d/f%02d.go", i%4, i)
		writeAt(t, base, rel, fmt.Sprintf("package p\n// contract: feed-cards.spec and the feed-cards spec\nfunc Handle%02d() {}\n", i))
		tracked = append(tracked, rel)
	}
	wanted := map[string][]citedToken{"Handle07": nil, "Missing": nil}
	first := scanCode(base, tracked, wanted, []string{"func Handle63"})
	if len(first.citations["feed-cards.spec"]) != 64 || !slices.IsSorted(first.citations["feed-cards.spec"]) ||
		!first.identifiers["Handle07"] || first.identifiers["Missing"] || !first.substrings["func Handle63"] {
		t.Fatalf("scan = %+v, want 64 sorted citing files, Handle07, and the substring", first)
	}
	for range 10 {
		if got := scanCode(base, tracked, wanted, []string{"func Handle63"}); !reflect.DeepEqual(got, first) {
			t.Fatalf("a second scan differs:\n%+v\n%+v", got, first)
		}
	}
}

// TestCheckJournal_DatedEntries pins corpus-check.spec#44: two or more dated
// entries make a journal in any type but a plan, a spec without surface
// included; one dated line, a bare "On <date>", a status line, a label
// without its author, and a fenced look-alike do not.
func TestCheckJournal_DatedEntries(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	head := func(extra string) string {
		return "---\ntitle: T\nstatus: accepted\n" + extra + "---\n\nThe service MUST retry.\n\n"
	}
	writeArchcoreDoc(t, base, "log.spec.md", head("")+
		"Updated on 2026-11-02 to add the retry cap.\n\n## Changed 2026-11-19: the cap moved\n\nSession of 2026-12-01, the owner asked for jitter.\n")
	writeArchcoreDoc(t, base, "labels.adr.md", head("")+
		"## Decision\n\n- Rule 1 (owner, 2026-11-05): retry twice.\n- Rule 2 (owner, 2026-11-08): fixed delay.\n")
	writeArchcoreDoc(t, base, "milestones.doc.md", head("")+
		"## Milestones\n\n- M1 (2026-11-05): beta.\n- M2 (2026-11-08): release.\n- M3 (owner, 2026-11-09: \"late\"): cut.\n")
	writeArchcoreDoc(t, base, "ru.rule.md", head("")+"Обновлено 2026-11-02: лимит.\n\nИзменено от 2026-11-09: снова.\n")
	writeArchcoreDoc(t, base, "once.adr.md", head("")+"Updated on 2026-11-02 after the review.\n\nAccepted by the owner, 2026-11-03.\n")
	writeArchcoreDoc(t, base, "status.adr.md", head("")+"## Status update\n\nThe status was updated on 2026-11-02.\n\nOn 2026-11-04 the run took 9 s.\n\nOn 2026-11-05 the run took 8 s.\n")
	writeArchcoreDoc(t, base, "fenced.doc.md", head("")+"```text\nUpdated on 2026-11-02.\n\nUpdated on 2026-11-03.\n```\n")
	writeArchcoreDoc(t, base, "log.plan.md", "---\ntitle: P\nstatus: draft\n---\n\nUpdated on 2026-11-02.\n\nUpdated on 2026-11-03.\n")
	gitCommit(t, base, "seed")

	got := map[string]int{}
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckJournal {
			got[f.Doc] = f.Count
			if !strings.HasPrefix(f.Line, "line ") {
				t.Errorf("%s: line = %q, want the first hit", f.Doc, f.Line)
			}
		}
	}
	want := map[string]int{".archcore/log.spec.md": 3, ".archcore/labels.adr.md": 2, ".archcore/ru.rule.md": 2}
	if !maps.Equal(got, want) {
		t.Errorf("journals = %v, want %v", got, want)
	}
}

// R1-09: corpus-check.spec#42 counts the distinct maximal shared passages of
// the document that has more of them, so every case holds in both filename
// orders.
func TestCheckCorpus_DuplicateCountIsMaximalSharedPassages(t *testing.T) {
	t.Parallel()
	doc := func(paragraphs ...string) string {
		return "---\ntitle: D\nstatus: accepted\n---\n\n" + strings.Join(paragraphs, ".\n\n") + ".\n"
	}
	w := strings.Fields("alpha bravo charlie delta echo foxtrot golf hotel india juliet")
	words := func(from, to int) string { return strings.Join(w[from:to], " ") }
	passage := "The robot reads the cache but never writes it, so a crawler cannot poison an entry for the people who use it"
	inner := "red blue green gold white pink black gray one two three four red blue green gold white pink black gray"
	cases := []struct {
		name string
		a, b string
		want int
	}{
		// review: a passage one document repeats is one passage.
		{"repeated in one", doc(passage, "unrelated words between the two copies here", passage), doc(passage), 1},
		{"repeated in both", doc(passage, "unrelated words between the two copies here", passage), doc(passage, "other words between the copies there", passage), 1},
		// review-3: three eight-word excerpts apart in one document are three.
		{"excerpts apart", doc(words(0, 10)), doc(words(0, 8), "zulu", words(1, 9), "yankee", words(2, 10)), 3},
		// review-4: two overlapping nine-word excerpts apart in one are two.
		{"overlap apart", doc(words(0, 10)), doc(words(0, 9), "zulu", words(1, 10)), 2},
		// review-5: one copied paragraph that repeats its own first run is one.
		{"internal repeat", doc(inner), doc(inner), 1},
	}
	for _, tc := range cases {
		for _, names := range [][2]string{{"a.doc.md", "b.doc.md"}, {"b.doc.md", "a.doc.md"}} {
			base := stalenessRepo(t)
			writeArchcoreDoc(t, base, names[0], tc.a)
			writeArchcoreDoc(t, base, names[1], tc.b)
			gitCommit(t, base, "seed")
			var counts []int
			for _, f := range checkCorpus(t, base).Findings {
				if f.Kind == CheckDuplicateText {
					counts = append(counts, f.Count)
				}
			}
			if len(counts) != 1 || counts[0] != tc.want {
				t.Errorf("%s, first in %s: counts = %v, want one finding with count %d", tc.name, names[0], counts, tc.want)
			}
		}
	}
}

// R5-03: two documents of the same three words, 90,000 words each, are one
// passage, counted in one pass per document, not per pair of occurrences.
func TestCheckRun_DuplicatesStayLinearOnRepeatedProse(t *testing.T) {
	// Measure the two-second limit without competing with this package's parallel tests.
	text := []string{strings.Repeat("ash birch cedar ", 30000)}
	live := []docs.Document{{Path: ".archcore/a.doc.md"}, {Path: ".archcore/b.doc.md"}}
	c := &checkRun{out: CorpusCheck{Totals: map[CheckKind]int{}}}
	began := time.Now()
	c.duplicates(live, map[string][]string{live[0].Path: text, live[1].Path: text})
	if took := time.Since(began); took > 2*time.Second {
		t.Errorf("duplicates took %v, want under 2s", took)
	}
	if len(c.out.Findings) != 1 || c.out.Findings[0].Count != 1 {
		t.Errorf("findings = %+v, want one with count 1", c.out.Findings)
	}
}
