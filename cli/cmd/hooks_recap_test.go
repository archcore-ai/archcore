package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"archcore-cli/internal/docs"
	"archcore-cli/internal/testsupport"
)

// writeRecapDoc writes a document with an explicit status and modification time.
func writeRecapDoc(t *testing.T, base, relPath, title, status string, age time.Duration) {
	t.Helper()
	full := filepath.Join(base, ".archcore", filepath.FromSlash(relPath))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf("---\ntitle: %q\nstatus: %s\n---\n\nBody.\n", title, status)
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	if err := os.Chtimes(full, when, when); err != nil {
		t.Fatal(err)
	}
}

// TestSessionRecap_BudgetMatchesTheSpec asserts the contract value itself.
//
// Every other budget test compares rendered output against maxRecapDocs, so they
// follow the constant wherever it is moved: changing 24 to 25 fails nothing, and
// only an order-of-magnitude drift trips the scale tests. The specified number
// is a contract with the hosts (session-start-context.spec, requirement 1), so a
// change to it has to be a deliberate edit here, not a silent one there.
func TestSessionRecap_BudgetMatchesTheSpec(t *testing.T) {
	t.Parallel()
	const specified = 24 // session-start-context.spec, requirement 1
	if maxRecapDocs != specified {
		t.Errorf("maxRecapDocs = %d, but the spec fixes the recap budget at %d — update the spec with the code, or revert",
			maxRecapDocs, specified)
	}
}

// TestBuildSessionContext_BudgetHoldsAtScale is the point of the recap: session
// cost must be a function of the budget, not of corpus size. The listing this
// replaced grew one line per document, so a large repository spent thousands of
// characters of every session on a directory dump.
func TestBuildSessionContext_BudgetHoldsAtScale(t *testing.T) {
	t.Parallel()

	build := func(n int) string {
		base := setupArchcoreDir(t)
		for i := range n {
			status, age := "draft", time.Duration(i)*time.Minute
			if i%2 == 0 {
				status = "accepted"
			}
			writeRecapDoc(t, base, fmt.Sprintf("knowledge/doc-%04d.adr.md", i), fmt.Sprintf("Doc %d", i), status, age)
		}
		ctx, _ := buildSessionContext(bg(), base)
		return ctx
	}

	small, large := build(300), build(3000)

	// Only the CORPUS counters differ in width between the two corpora.
	const counterSlack = 40
	if diff := len(large) - len(small); diff > counterSlack || diff < -counterSlack {
		t.Errorf("context grew by %d characters from 300 to 3000 documents, want at most %d", diff, counterSlack)
	}

	for _, ctx := range []string{small, large} {
		if got := countRecapLines(ctx); got > maxRecapDocs {
			t.Errorf("recap rendered %d document lines, want at most %d", got, maxRecapDocs)
		}
	}
}

// TestBuildSessionContext_ExcludesRejected pins the push-side rule. A rejected
// document is a road already refused: pushing it reads as guidance. Its
// existence still has to be visible, and its tags are still project vocabulary.
func TestBuildSessionContext_ExcludesRejected(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeRecapDoc(t, base, "knowledge/live.adr.md", "Live Decision", "accepted", time.Hour)
	writeRecapDoc(t, base, "knowledge/refused.adr.md", "Refused Decision", "rejected", time.Hour)

	// Give the rejected document a tag no live document carries.
	refused := filepath.Join(base, ".archcore", "knowledge", "refused.adr.md")
	body := "---\ntitle: \"Refused Decision\"\nstatus: rejected\ntags:\n  - \"deadend\"\n---\n\nBody.\n"
	if err := os.WriteFile(refused, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, count := buildSessionContext(bg(), base)

	if strings.Contains(ctx, "refused.adr.md") {
		t.Errorf("rejected document appeared in a recap block; ctx=%q", ctx)
	}
	if !strings.Contains(ctx, "rejected 1") {
		t.Errorf("rejected count missing from CORPUS; ctx=%q", ctx)
	}
	if !strings.Contains(ctx, "live.adr.md") {
		t.Errorf("live document missing from recap; ctx=%q", ctx)
	}
	if !strings.Contains(ctx, "deadend") {
		t.Errorf("tag carried only by a rejected document should stay in the vocabulary; ctx=%q", ctx)
	}
	if count.local != 2 {
		t.Errorf("doc count = %d, want 2 — the banner reports what the project holds", count.local)
	}
}

// TestBuildSessionContext_NoBranchOutsideGit: an absent line beats one that
// says "unknown".
func TestBuildSessionContext_NoBranchOutsideGit(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeRecapDoc(t, base, "knowledge/a.adr.md", "A", "draft", time.Minute)

	ctx, _ := buildSessionContext(bg(), base)

	if strings.Contains(ctx, "BRANCH:") {
		t.Errorf("non-git directory should render no BRANCH line; ctx=%q", ctx)
	}
}

// TestBuildSessionContext_TruncationIsNamed: a truncated list must not read as
// a complete one.
func TestBuildSessionContext_TruncationIsNamed(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	for i := range 40 {
		writeRecapDoc(t, base, fmt.Sprintf("knowledge/d-%02d.adr.md", i), fmt.Sprintf("D %d", i), "draft", time.Duration(i)*time.Minute)
	}

	ctx, _ := buildSessionContext(bg(), base)

	if !strings.Contains(ctx, "more — list_documents(") {
		t.Errorf("truncated block should name what was dropped and how to reach it; ctx=%q", ctx)
	}
}

// TestBuildSessionContext_OrdersByCommitTime: a checkout gives every document
// one mtime, so the recap orders and dates by the last commit and trusts an
// mtime only for an uncommitted change.
func TestBuildSessionContext_OrdersByCommitTime(t *testing.T) {
	t.Parallel()
	base := testsupport.NewGitRepo(t, setupArchcoreDir(t))
	testsupport.WriteFile(t, base, ".gitignore", ".archcore/private/\n")
	writeRecapDoc(t, base, "private/once-tracked.adr.md", "Once Tracked", "accepted", 2*time.Hour)
	testsupport.RunGit(t, base, "add", "-f", ".archcore/private/once-tracked.adr.md")
	writeRecapDoc(t, base, "z-old.spec.md", "Old", "draft", 0)
	writeRecapDoc(t, base, "z-old-accepted.adr.md", "Old Accepted", "accepted", 0)
	writeRecapDoc(t, base, "z-edited.adr.md", "Edited", "accepted", 0)
	testsupport.GitCommit(t, base, "first")
	writeRecapDoc(t, base, "a-new.plan.md", "New", "draft", time.Hour)
	testsupport.RunGit(t, base, "rm", "-q", "--cached", ".archcore/private/once-tracked.adr.md")
	testsupport.GitCommit(t, base, "second")
	writeRecapDoc(t, base, "m-uncommitted.rule.md", "Uncommitted", "draft", 2*time.Hour)
	writeRecapDoc(t, base, "z-edited.adr.md", "Edited Now", "accepted", 0)
	writeRecapDoc(t, base, "private/ignored.adr.md", "Ignored", "accepted", time.Hour)

	ctx, _ := buildSessionContext(bg(), base)

	want := `
IN PROGRESS (draft, newest first):
  - .archcore/m-uncommitted.rule.md — "Uncommitted"
  - .archcore/a-new.plan.md — "New"
  - .archcore/z-old.spec.md — "Old"

RECENTLY ACCEPTED (last 30 days):
  - .archcore/z-edited.adr.md — "Edited Now"
  - .archcore/private/ignored.adr.md — "Ignored"
  - .archcore/private/once-tracked.adr.md — "Once Tracked"
`
	if !strings.Contains(ctx, want) {
		t.Errorf("recap order differs, want %s\nctx=%s", want, ctx)
	}
}

// TestBuildSessionContext_CountsIdeasAndResearch: they take no budget line and
// stay in the count of the rest.
func TestBuildSessionContext_CountsIdeasAndResearch(t *testing.T) {
	t.Parallel()
	base := setupArchcoreDir(t)
	writeRecapDoc(t, base, "a.idea.md", "Idea", "draft", 0)
	writeRecapDoc(t, base, "b.research.md", "Research", "draft", 0)
	writeRecapDoc(t, base, "c.adr.md", "Decision", "draft", time.Hour)
	writeRecapDoc(t, base, "d.research.md", "Closed Research", "accepted", 0)

	ctx, _ := buildSessionContext(bg(), base)

	want := `
IN PROGRESS (draft, newest first):
  - .archcore/c.adr.md — "Decision"
  … and 2 more — list_documents(status="draft")

RECENTLY ACCEPTED (last 30 days):
  … and 1 more — list_documents(status="accepted")
`
	if !strings.Contains(ctx, want) {
		t.Errorf("want %s\nctx=%s", want, ctx)
	}
}

// countRecapLines counts rendered document lines across both recap blocks.
func countRecapLines(ctx string) int {
	n := 0
	for line := range strings.SplitSeq(ctx, "\n") {
		if strings.HasPrefix(line, "  - .archcore/") {
			n++
		}
	}
	return n
}

// TestDatedByGit_SharesOneBudget: each git call stays under its own limit, and
// their sum passes datingBudget.
func TestDatedByGit_SharesOneBudget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the slow git is a POSIX script")
	}
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	base := testsupport.NewGitRepo(t, setupArchcoreDir(t))
	writeRecapDoc(t, base, "old.adr.md", "Old", "accepted", 48*time.Hour)
	testsupport.GitCommit(t, base, "first")
	bin := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\nsleep 0.2\nexec '%s' \"$@\"\n", real)
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// macOS scans a new script on its first run, which alone outlasts a call.
	testsupport.RunGit(t, base, "status")
	mtime := time.Now().Add(-48 * time.Hour)

	got := datedByGit(bg(), base, []docs.Document{{Path: "old.adr.md", ModTime: mtime}})

	if !got[0].ModTime.Equal(mtime) {
		t.Errorf("ModTime = %v, want the mtime %v once the calls outlast the budget", got[0].ModTime, mtime)
	}
}
