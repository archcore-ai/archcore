package advisory

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"archcore-cli/internal/docs"
	"archcore-cli/internal/testsupport"
	"archcore-cli/templates"
)

func specDoc(body string) string {
	return "---\ntitle: A\nstatus: accepted\n---\n\n" + body + "\n"
}

func checkCorpus(t *testing.T, base string) CorpusCheck {
	t.Helper()
	got, err := CheckCorpusFor(context.Background(), base, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// state names what decides the new findings, so a failed assertion shows
// whether git failed (base.error, skipped, incomplete) or the comparison did.
func state(got CorpusCheck) string {
	return fmt.Sprintf("base = %+v, skipped = %v, incomplete = %v, totals = %v", got.Base, got.Skipped, got.Incomplete, got.Totals)
}

func newSubjects(got CorpusCheck) []string {
	var out []string
	for _, f := range got.Findings {
		if f.New {
			out = append(out, string(f.Kind)+" "+f.Subject+f.Doc)
		}
	}
	slices.Sort(out)
	return out
}

func TestCheckCorpus_MachinePath(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeArchcoreDoc(t, base, "a.spec.md", specDoc(
		"The log is in `/Users/example/logs/run.txt`; see [the cache](/home/example/cache).\n"+
			"Look-alikes: `https://acme.example/Users/example/x`, `~/.acme/config`, `/private/var/…`, `/private/tmp`, `/users/example/x`,\n"+
			"`/Users/<u>/x`, `/Users/{u}/x`, `/Users/$USER/x`, `/Users/example/.../x`, `/Users/example`.\n\n"+
			"```sh\ncat `/tmp/fenced/file`\n```\n\n~~~\n@/tmp/fenced/other\n~~~\n\n"+
			"Also @/var/folders/ab/cd and `C:\\Users\\example`."))

	var got []string
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckMachinePath {
			got = append(got, f.Subject)
			if f.Line == "" {
				t.Errorf("a finding must carry its cited line: %+v", f)
			}
		}
	}
	slices.Sort(got)
	want := []string{"/Users/example/logs/run.txt", "/home/example/cache", "/var/folders/ab/cd", `C:\Users\example`}
	if !slices.Equal(got, want) {
		t.Errorf("machine paths = %q, want %q", got, want)
	}
}

func TestCheckCorpus_FinishedPlan(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	plan := func(status, tasks string) string {
		return "---\ntitle: P\nstatus: " + status + "\n---\n\n## Tasks\n\n" + tasks + "\n\n## Acceptance Criteria\n\n- [ ] shipped\n"
	}
	done := "1. [x] T1 Do it\n   - proof: go test @ 0123abc"
	writeArchcoreDoc(t, base, "done.plan.md", plan("draft", done))
	writeArchcoreDoc(t, base, "accepted.plan.md", plan("accepted", done))
	writeArchcoreDoc(t, base, "accepted-open.plan.md", plan("accepted", done+"\n2. [ ] T2 Do more\n   - proof: —"))
	writeArchcoreDoc(t, base, "rejected.plan.md", plan("rejected", done))
	writeArchcoreDoc(t, base, "legacy.plan.md", plan("draft", "- [x] did it"))
	writeArchcoreDoc(t, base, "legacy-half.plan.md", plan("draft", "- [x] did it\n- [ ] not yet"))
	writeArchcoreDoc(t, base, "legacy-none.plan.md", plan("draft", "Do things."))
	writeArchcoreDoc(t, base, "legacy-fenced.plan.md", plan("draft", "```\n- [x] did it\n```"))
	writeArchcoreDoc(t, base, "legacy-accepted.plan.md", plan("accepted", "- [x] did it"))
	writeArchcoreDoc(t, base, "open.plan.md", plan("draft", done+"\n2. [ ] T2 Do more\n   - proof: —"))
	writeArchcoreDoc(t, base, "claimed.plan.md", plan("draft", "1. [x] T1 Do it\n   - proof: —"))
	writeArchcoreDoc(t, base, "fenced.plan.md", plan("draft", "```\n"+done+"\n```"))

	var got []string
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckFinishedPlan {
			got = append(got, f.Doc)
		}
	}
	if want := []string{".archcore/accepted.plan.md", ".archcore/legacy-accepted.plan.md", ".archcore/done.plan.md", ".archcore/legacy.plan.md"}; !slices.Equal(got, want) {
		t.Errorf("finished plans = %q, want %q", got, want)
	}
}

// TestCheckCorpus_FinishedPlanLanded pins corpus-check.spec#25: a legacy plan
// whose Declared Delta targets all exist is reported only when the merge base
// holds the plan too, so it is never new, and a branch that adds a plan with
// its targets, or revises a landed plan to add targets, is not reported.
func TestCheckCorpus_FinishedPlanLanded(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	plan := func(delta string) string {
		return "---\ntitle: P\nstatus: draft\n---\n\n## Tasks\n\n- [ ] later\n\n## Declared Delta\n\n" + delta + "\n"
	}
	writeArchcoreDoc(t, base, "made.spec.md", specDoc("Made."))
	writeArchcoreDoc(t, base, "landed.plan.md", plan("- create: `made.spec` → the contract."))
	writeArchcoreDoc(t, base, "pending.plan.md", plan("- create: `never-made.spec` → the contract."))
	writeArchcoreDoc(t, base, "mixed.plan.md", plan("- create: `made.spec` → x.\n- adds: `never-made.spec` → y."))
	writeArchcoreDoc(t, base, "amends.plan.md", plan("- amend: `made.spec` → clause 1."))
	gitCommit(t, base, "seed")
	testsupport.GitPublish(t, base)

	landed := func(got CorpusCheck) []string {
		var docs []string
		for _, f := range got.Findings {
			if f.Kind == CheckFinishedPlan {
				docs = append(docs, f.Doc+fmt.Sprint(f.New))
			}
		}
		return docs
	}
	if got := checkCorpus(t, base); !slices.Equal(landed(got), []string{".archcore/landed.plan.mdfalse"}) || got.Totals[CheckFinishedPlan] != 1 {
		t.Fatalf("base branch: %v, %s", landed(got), state(got))
	}

	testsupport.RunGit(t, base, "checkout", "-b", "work")
	writeArchcoreDoc(t, base, "same-branch.plan.md", plan("- create: `same-branch-made.spec` → the contract."))
	writeArchcoreDoc(t, base, "same-branch-made.spec.md", specDoc("Made together."))
	gitCommit(t, base, "branch")
	got := checkCorpus(t, base)
	if want := []string{".archcore/landed.plan.mdfalse"}; !slices.Equal(landed(got), want) || got.Totals[CheckFinishedPlan] != 1 {
		t.Errorf("work branch: %v, want %v; %s", landed(got), want, state(got))
	}
	if len(got.Blocking) != 0 {
		t.Errorf("a landed plan blocked the gate: %v", got.Blocking)
	}
	writeArchcoreDoc(t, base, "landed.plan.md", plan("- create: `made.spec` → the contract.\n- create: `revised-made.spec` → more."))
	writeArchcoreDoc(t, base, "revised-made.spec.md", specDoc("Made on the branch."))
	gitCommit(t, base, "revise")
	if got := checkCorpus(t, base); len(landed(got)) != 0 || got.Totals[CheckFinishedPlan] != 0 {
		t.Errorf("revised plan: %v, want none; %s", landed(got), state(got))
	}
}

// TestCheckCorpus_FinishedPlanLandedInventory pins corpus-check.spec#25a for the
// plan bytes and the target inventory: a frontmatter-only revision on the branch
// is a revised plan, and a bare or unreadable target withholds completion.
func TestCheckCorpus_FinishedPlanLandedInventory(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	plan := func(title, delta string) string {
		return "---\ntitle: " + title + "\nstatus: draft\n---\n\n## Tasks\n\n- [ ] later\n\n## Declared Delta\n\n" + delta + "\n"
	}
	writeArchcoreDoc(t, base, "made.spec.md", specDoc("Made."))
	writeArchcoreDoc(t, base, "landed.plan.md", plan("P", "- create: `made.spec` → the contract."))
	writeArchcoreDoc(t, base, "bare.plan.md", plan("P", "- create: `made.spec` → x.\n- adds: never-made.spec → y."))
	gitCommit(t, base, "seed")
	testsupport.GitPublish(t, base)
	testsupport.RunGit(t, base, "checkout", "-b", "work")

	count := func() int { return checkCorpus(t, base).Totals[CheckFinishedPlan] }
	if got := count(); got != 1 {
		t.Fatalf("base state: %d landed findings, want 1 (the bare-name plan must stay pending)", got)
	}
	writeArchcoreDoc(t, base, "landed.plan.md", plan("Retitled", "- create: `made.spec` → the contract."))
	gitCommit(t, base, "retitle")
	if got := count(); got != 0 {
		t.Errorf("frontmatter-only revision: %d landed findings, want 0", got)
	}
}

// TestCheckCorpus_FinishedPlanFenceAndTargets pins that a plan example inside a
// longer or other-character fence is not a task, and that a target list names
// every document.
func TestCheckCorpus_FinishedPlanFenceAndTargets(t *testing.T) {
	t.Parallel()
	example := "---\ntitle: P\nstatus: draft\n---\n\n## Tasks\n\n- [ ] later\n\n```\n~~~\n- [x] example\n```\n"
	if docs.PlanFinished(stripFrontmatter(example)) {
		t.Error("a checked box in an example after a tilde line counts as a task")
	}
	// A delimiter indented 4+ spaces is fence content: the example box stays an example
	// and the real unchecked task after it keeps the plan unfinished.
	indented := "## Tasks\n\n```\n    ```\n- [x] example\n```\n\n- [ ] real task\n"
	if docs.PlanFinished(indented) {
		t.Error("an indented delimiter closed the fence and the example box counted")
	}
	// A fenced example nested in a list item is not a task, and neither is one in a block quote.
	if docs.PlanFinished("## Tasks\n\n1. Write the plan.\n\n   ```\n   - [x] example\n   ```\n") {
		t.Error("a fenced example nested in a list item counted as a task")
	}
	mask := docs.CodeMask(strings.Split("> ```\n> - [x] example\n> ```\nafter", "\n"))
	if !mask[1] || mask[3] {
		t.Errorf("block quote fence mask = %v, want the example line inside and the line after outside", mask)
	}
	all := map[string]docs.Document{"made.spec": {}}
	plan := func(delta string) docs.Document {
		return docs.Document{Slug: "p", Type: templates.TypePlan, Content: "## Declared Delta\n\n" + delta + "\n"}
	}
	if !deltaTargetsExist(plan("- create: made.spec"), all) {
		t.Error("a single bare target that exists was not read")
	}
	if deltaTargetsExist(plan("- create: made.spec,missing.spec"), all) {
		t.Error("a target list with a missing document completed")
	}
	for _, delta := range []string{"- create: made.spec, missing.spec", "- create: made.spec; missing.spec"} {
		if deltaTargetsExist(plan(delta), all) {
			t.Errorf("a spaced target list with a missing document completed: %s", delta)
		}
	}
	if deltaTargetsExist(plan("- create: `made.spec`, `missing.spec` → x"), all) {
		t.Error("a backticked target list with a missing document completed")
	}
	if !deltaTargetsExist(plan("- create: `made.spec` → also `x.go`"), all) {
		t.Error("a code reference in the description counted as a target")
	}
	if deltaTargetsExist(plan("```\n~~~\n- create: made.spec\n```"), all) {
		t.Error("a fenced example counted as a target")
	}
}

// TestCheckCorpus_FinishedPlanLandedSamePlanName pins that the plan bytes are
// read by document path, so two plans with one basename compare separately.
func TestCheckCorpus_FinishedPlanLandedSamePlanName(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	plan := func(title string) string {
		return "---\ntitle: " + title + "\nstatus: draft\n---\n\n## Tasks\n\n- [ ] later\n\n## Declared Delta\n\n- create: `made.spec` → x.\n"
	}
	writeArchcoreDoc(t, base, "made.spec.md", specDoc("Made."))
	writeArchcoreDoc(t, base, "a/release.plan.md", plan("A"))
	writeArchcoreDoc(t, base, "b/release.plan.md", plan("B"))
	gitCommit(t, base, "seed")
	testsupport.GitPublish(t, base)
	testsupport.RunGit(t, base, "checkout", "-b", "work")
	writeArchcoreDoc(t, base, "b/release.plan.md", plan("B retitled"))
	gitCommit(t, base, "retitle b")
	var landed []string
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckFinishedPlan {
			landed = append(landed, f.Doc)
		}
	}
	if want := []string{".archcore/a/release.plan.md"}; !slices.Equal(landed, want) {
		t.Errorf("landed plans = %v, want %v", landed, want)
	}
}

// TestCheckCorpus_NewFindings pins what the branch added: an old finding stays
// old, a grown count and a deleted cited file are new, and an untracked document
// counts. The repository index, HEAD, and worktree list stay as they were.
func TestCheckCorpus_NewFindings(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, ".gitignore", "build/\n")
	writeAt(t, base, "src/kept.go", "package src\n")
	writeAt(t, base, "src/doomed.go", "package src\n")
	writeAt(t, base, "build/out.js", "1\n")
	writeArchcoreDoc(t, base, "old.spec.md", specDoc("See `src/gone.go`, `build/missing.js`, `src/doomed.go`, and `src/kept.go:1`."))
	writeArchcoreDoc(t, base, "grow.spec.md", specDoc("See `src/kept.go:1`."))
	gitCommit(t, base, "seed")
	testsupport.GitPublish(t, base)

	onMain := checkCorpus(t, base)
	if got := newSubjects(onMain); len(got) != 0 || onMain.Base.Error != "" || onMain.Base.Commit == "" || len(onMain.Blocking) != 0 {
		t.Fatalf("clean base branch: new = %q, base = %+v", got, onMain.Base)
	}

	testsupport.RunGit(t, base, "checkout", "-b", "work")
	if err := os.Remove(filepath.Join(base, "src", "doomed.go")); err != nil {
		t.Fatal(err)
	}
	writeArchcoreDoc(t, base, "grow.spec.md", specDoc("See `src/kept.go:1` and `src/kept.go:2`."))
	gitCommit(t, base, "branch")
	writeArchcoreDoc(t, base, "untracked.spec.md", specDoc("See `/tmp/acme/log`."))
	writeAt(t, base, "src/staged.go", "package src\n")
	testsupport.RunGit(t, base, "add", "src/staged.go")
	index, err := os.ReadFile(filepath.Join(base, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}

	got := checkCorpus(t, base)
	want := []string{
		"line_anchor src/kept.go:1.archcore/grow.spec.md",
		"machine_path /tmp/acme/log.archcore/untracked.spec.md",
		"unresolved_path src/doomed.go.archcore/old.spec.md",
	}
	if subjects := newSubjects(got); !slices.Equal(subjects, want) || got.Base.Error != "" {
		t.Errorf("new = %q, want %q; %s", subjects, want, state(got))
	}
	if got.Blocking[CheckLineAnchor] != 1 || got.Blocking[CheckMachinePath] != 1 || got.Blocking[CheckUnresolvedPath] != 1 {
		t.Errorf("blocking = %v; %s", got.Blocking, state(got))
	}
	after, err := os.ReadFile(filepath.Join(base, ".git", "index"))
	if err != nil || !bytes.Equal(index, after) {
		t.Errorf("the repository index changed (err %v)", err)
	}
}

// TestCheckCorpus_NewFindingPastTheCap pins that a new finding survives the cap
// it would miss in check order.
func TestCheckCorpus_NewFindingPastTheCap(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	var body strings.Builder
	for i := range MaxFindingsPerKind + 5 {
		fmt.Fprintf(&body, "See `/tmp/acme/%02d`.\n", i)
	}
	writeArchcoreDoc(t, base, "a.spec.md", specDoc(body.String()))
	gitCommit(t, base, "seed")
	testsupport.RunGit(t, base, "checkout", "-b", "work")
	writeArchcoreDoc(t, base, "z.idea.md", "---\ntitle: Z\nstatus: draft\n---\n\nSee `/tmp/acme/new`.\n")

	got := checkCorpus(t, base)
	if len(got.Findings) == 0 || got.Findings[0].Subject != "/tmp/acme/new" || !got.Findings[0].New {
		t.Fatalf("first finding = %+v, want the new one", got.Findings)
	}
	if got.NewTotals[CheckMachinePath] != 1 || got.Omitted[CheckMachinePath] != 6 {
		t.Errorf("new_totals = %v, omitted = %v", got.NewTotals, got.Omitted)
	}
}

// TestCheckCorpus_ClosestBase pins the base choice for a branch off dev while
// main is ahead of dev by a merge commit, and for a project in a subdirectory.
func TestCheckCorpus_ClosestBase(t *testing.T) {
	t.Parallel()
	root := testsupport.NewGitRepo(t, t.TempDir())
	base := filepath.Join(root, "sub")
	writeArchcoreDoc(t, base, "a.spec.md", specDoc("See `src/gone.go`."))
	writeAt(t, base, "src/a.go", "package src\n")
	gitCommit(t, root, "seed")
	testsupport.RunGit(t, root, "checkout", "-b", "dev")
	writeAt(t, base, "src/b.go", "package src\n")
	gitCommit(t, root, "dev work")
	testsupport.RunGit(t, root, "checkout", "main")
	testsupport.RunGit(t, root, "merge", "--no-ff", "--no-edit", "dev")
	testsupport.RunGit(t, root, "checkout", "-b", "work", "dev")
	writeAt(t, base, "src/c.go", "package src\n")
	gitCommit(t, root, "work")

	got := checkCorpus(t, base)
	if got.Base.Ref != "refs/heads/dev" || got.Base.Error != "" {
		t.Errorf("base = %+v, want dev", got.Base)
	}
	if subjects := newSubjects(got); len(subjects) != 0 {
		t.Errorf("new = %q, want none; %s", subjects, state(got))
	}
}

// TestCheckCorpus_NoBase pins the empty base: every finding is new and the
// reason is stated.
func TestCheckCorpus_NoBase(t *testing.T) {
	t.Parallel()
	origin := testsupport.NewGitRepo(t, t.TempDir())
	writeArchcoreDoc(t, origin, "a.spec.md", specDoc("See `/tmp/acme/log`."))
	gitCommit(t, origin, "seed")
	testsupport.RunGit(t, origin, "checkout", "-b", "work")
	writeAt(t, origin, "a.txt", "1\n")
	gitCommit(t, origin, "work")
	// The remote HEAD names the default branch, not the one under review.
	testsupport.RunGit(t, origin, "checkout", "main")
	shallow := filepath.Join(t.TempDir(), "clone")
	testsupport.RunGit(t, origin, "clone", "--depth", "1", "--no-single-branch", "--branch", "work", "file://"+filepath.ToSlash(origin), shallow)

	lonely := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.RunGit(t, lonely, "checkout", "-b", "trunk")
	writeArchcoreDoc(t, lonely, "a.spec.md", specDoc("See `/tmp/acme/log`."))
	gitCommit(t, lonely, "seed")

	outside := setupArchcoreDir(t)
	writeArchcoreDoc(t, outside, "a.spec.md", specDoc("See `/tmp/acme/log`."))
	writeArchcoreDoc(t, outside, "made.spec.md", specDoc("Made."))
	writeArchcoreDoc(t, outside, "landed.plan.md", "---\ntitle: P\nstatus: draft\n---\n\n## Declared Delta\n\n- create: `made.spec` → the contract.\n")

	for name, tc := range map[string]struct{ dir, reason string }{
		"shallow clone": {shallow, "shallow clone"},
		"no candidate":  {lonely, "no base candidate"},
		"outside git":   {outside, "resolving HEAD"},
	} {
		got := checkCorpus(t, tc.dir)
		if !strings.Contains(got.Base.Error, tc.reason) || got.Base.Commit != "" {
			t.Errorf("%s: base = %+v, want %q", name, got.Base, tc.reason)
		}
		if got.Blocking[CheckMachinePath] != 1 {
			t.Errorf("%s: blocking = %v, want the machine path", name, got.Blocking)
		}
		if got.Totals[CheckFinishedPlan] != 0 {
			t.Errorf("%s: a landed plan without a base was reported: %v", name, got.Totals)
		}
	}
}

// TestCheckCorpus_UnreadableBaseIsEmpty pins that a failed base export hides no
// finding.
func TestCheckCorpus_UnreadableBaseIsEmpty(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeArchcoreDoc(t, base, "a.spec.md", specDoc("See `/tmp/acme/log`."))
	writeAt(t, base, "blob.go", "unique blob\n")
	gitCommit(t, base, "seed")
	testsupport.RunGit(t, base, "checkout", "-b", "work")
	writeAt(t, base, "a.txt", "1\n")
	// The object of blob.go, removed from the store, fails the export.
	if err := os.Remove(filepath.Join(base, ".git", "objects", "0e", "95b46f29bcf2d7aaa78cb603f000519bd3fb61")); err != nil {
		t.Fatal(err)
	}

	got := checkCorpus(t, base)
	if got.Base.Error == "" || got.Blocking[CheckMachinePath] != 1 {
		t.Errorf("base = %+v, blocking = %v, want an empty base", got.Base, got.Blocking)
	}
	// git's own message names the cause, past the global -c options.
	if !strings.Contains(got.Base.Error, "git checkout-index: exit status") || !strings.Contains(got.Base.Error, "0e95b46f") {
		t.Errorf("base.error = %q, want the subcommand and git's message", got.Base.Error)
	}
}

// TestCheckCorpus_UnreadableTrackedListLeavesTheGateIncomplete pins that a
// tracked-file list git cannot read inside a repository never passes the gate,
// and that outside a repository the skip stays as before.
func TestCheckCorpus_UnreadableTrackedListLeavesTheGateIncomplete(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeArchcoreDoc(t, base, "a.spec.md", specDoc("See `src/a.go`."))
	writeAt(t, base, "src/a.go", "package src\n")
	gitCommit(t, base, "seed")
	// A corrupt index fails `git ls-files`.
	writeAt(t, base, ".git/index", "not an index")

	got := checkCorpus(t, base)
	if got.Skipped[CheckUnresolvedPath] == "" || got.Incomplete[CheckUnresolvedPath] == "" {
		t.Errorf("skipped = %v, incomplete = %v, want unresolved_path in both", got.Skipped, got.Incomplete)
	}

	outside := setupArchcoreDir(t)
	writeArchcoreDoc(t, outside, "a.spec.md", specDoc("See `src/a.go`."))
	if got := checkCorpus(t, outside); got.Skipped[CheckUnresolvedPath] == "" || len(got.Incomplete) != 0 {
		t.Errorf("outside git: skipped = %v, incomplete = %v", got.Skipped, got.Incomplete)
	}
}

// TestCheckCorpus_BaseResolvesUnexportedFiles pins that a cited file the base
// export leaves out still exists in the base run.
func TestCheckCorpus_BaseResolvesUnexportedFiles(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "assets/logo.png", "png\n")
	writeArchcoreDoc(t, base, "a.spec.md", specDoc("See `assets/logo.png` and `assets/`."))
	gitCommit(t, base, "seed")
	testsupport.RunGit(t, base, "checkout", "-b", "work")
	if err := os.Remove(filepath.Join(base, "assets", "logo.png")); err != nil {
		t.Fatal(err)
	}

	got := checkCorpus(t, base)
	if want := []string{"unresolved_path assets/logo.png.archcore/a.spec.md"}; !slices.Equal(newSubjects(got), want) {
		t.Errorf("new = %q, want %q; %s", newSubjects(got), want, state(got))
	}
	writeAt(t, base, "assets/logo.png", "png\n")
	if got := checkCorpus(t, base); len(newSubjects(got)) != 0 || got.Base.Error != "" {
		t.Errorf("restored file: new = %q; %s", newSubjects(got), state(got))
	}
}

// TestCheckCorpus_IgnoredDocumentOnTheBaseBranch pins that the clean-tree
// shortcut does not hide a document git ignores.
func TestCheckCorpus_IgnoredDocumentOnTheBaseBranch(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, ".gitignore", ".archcore/local.spec.md\n")
	writeArchcoreDoc(t, base, "a.spec.md", specDoc("Plain."))
	gitCommit(t, base, "seed")
	testsupport.GitPublish(t, base)
	writeArchcoreDoc(t, base, "local.spec.md", specDoc("See `/tmp/acme/log`."))

	got := checkCorpus(t, base)
	if got.Blocking[CheckMachinePath] != 1 || got.Base.Ref != "refs/remotes/origin/main" {
		t.Errorf("blocking = %v, want the ignored document's machine path against origin/main; %s", got.Blocking, state(got))
	}
}

// TestCheckCorpus_BlockingFindingSurvivesTheCap pins that a new blocking finding
// leads the new findings of its kind, ahead of a new one that does not block.
func TestCheckCorpus_BlockingFindingSurvivesTheCap(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/a.go", "package src\n")
	writeArchcoreDoc(t, base, "a.spec.md", specDoc("Plain."))
	gitCommit(t, base, "seed")
	testsupport.RunGit(t, base, "checkout", "-b", "work")
	var body strings.Builder
	for i := range MaxFindingsPerKind + 5 {
		fmt.Fprintf(&body, "See `src/gone%02d.go`.\n", i)
	}
	writeArchcoreDoc(t, base, "p.plan.md", "---\ntitle: P\nstatus: accepted\n---\n\n"+body.String())
	writeArchcoreDoc(t, base, "z.spec.md", "---\ntitle: Z\nstatus: draft\n---\n\nSee `src/missing.go`.\n")

	got := checkCorpus(t, base)
	if got.Blocking[CheckUnresolvedPath] != 1 {
		t.Fatalf("blocking = %v; %s", got.Blocking, state(got))
	}
	if !slices.ContainsFunc(got.Findings, func(f CheckFinding) bool { return f.Subject == "src/missing.go" }) {
		t.Errorf("the blocking finding was cut from findings")
	}
}

// TestCheckCorpus_NonBlockingNewFindings pins the two exceptions of the blocking
// set: a historical line, and an unresolved path outside a claim type.
func TestCheckCorpus_NonBlockingNewFindings(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/a.go", "package src\n")
	writeArchcoreDoc(t, base, "a.spec.md", specDoc("Plain."))
	gitCommit(t, base, "seed")
	testsupport.RunGit(t, base, "checkout", "-b", "work")
	writeArchcoreDoc(t, base, "p.plan.md", "---\ntitle: P\nstatus: draft\n---\n\nCreate `src/next.go`.\n")
	writeArchcoreDoc(t, base, "h.spec.md", specDoc("The file `src/old.go` was removed."))

	got := checkCorpus(t, base)
	if want := []string{"unresolved_path src/next.go.archcore/p.plan.md", "unresolved_path src/old.go.archcore/h.spec.md"}; !slices.Equal(newSubjects(got), want) {
		t.Errorf("new = %q, want %q; %s", newSubjects(got), want, state(got))
	}
	if len(got.Blocking) != 0 {
		t.Errorf("blocking = %v, want none", got.Blocking)
	}
}

// TestCheckCorpus_MachinePathFencesAndHomePaths pins that a longer fence holds a
// shorter one, and that a /home/ path counts even where code holds it as text.
func TestCheckCorpus_MachinePathFencesAndHomePaths(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "src/routes.ts", "export const feed = \"/home/feed/latest\";\n")
	writeArchcoreDoc(t, base, "a.spec.md", specDoc(
		"````md\n```sh\ncat `/tmp/fenced/x`\n```\nSee `/tmp/fenced/y`.\n````\n\n"+
			"The route `/home/feed/latest` and the cache `/home/example/cache`."))
	gitCommit(t, base, "seed")

	var got []string
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckMachinePath {
			got = append(got, f.Subject)
		}
	}
	if want := []string{"/home/feed/latest", "/home/example/cache"}; !slices.Equal(got, want) {
		t.Errorf("machine paths = %q, want %q", got, want)
	}
}

// TestCheckCorpus_BaseFollowsLinksAndCase pins that the base run finds a cited
// path where os.Stat finds it in the working tree, through a symbolic link and,
// on a file system that ignores case, in another case, so deleting the target
// stays a new finding.
func TestCheckCorpus_BaseFollowsLinksAndCase(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeAt(t, base, "vendor/pkg/a.go", "package pkg\n")
	writeAt(t, base, "src/foo.go", "package src\n")
	// A sibling keeps each directory, so the cited path stays anchored.
	writeAt(t, base, "vendor/pkg/b.go", "package pkg\n")
	writeAt(t, base, "src/bar.go", "package src\n")
	if err := os.Symlink(filepath.Join("vendor", "pkg"), filepath.Join(base, "pkg")); err != nil {
		t.Fatal(err)
	}
	insensitive := caseInsensitive(base)
	cited := "See `pkg/a.go`."
	if insensitive {
		cited += " See `src/Foo.go`."
	}
	writeArchcoreDoc(t, base, "a.spec.md", specDoc(cited))
	gitCommit(t, base, "seed")
	if got := checkCorpus(t, base); got.Totals[CheckUnresolvedPath] != 0 {
		t.Fatalf("seed: unresolved = %v, want none", got.Findings)
	}
	testsupport.RunGit(t, base, "checkout", "-b", "work")
	testsupport.RunGit(t, base, "rm", "-q", "vendor/pkg/a.go", "src/foo.go")
	gitCommit(t, base, "delete the targets")

	want := []string{"unresolved_path pkg/a.go.archcore/a.spec.md"}
	if insensitive {
		want = append(want, "unresolved_path src/Foo.go.archcore/a.spec.md")
	} else {
		t.Log("the file system is case-sensitive: the case branch is not exercised")
	}
	slices.Sort(want)
	if got := checkCorpus(t, base); !slices.Equal(newSubjects(got), want) || got.Blocking[CheckUnresolvedPath] != len(want) {
		t.Errorf("new = %q, blocking = %v, want %q; %s", newSubjects(got), got.Blocking, want, state(got))
	}
}

// TestCheckCorpus_SubmodulePathBrokenOnTheBranch pins that a cited file inside
// a submodule exists in the base run, so a bump that drops it is a new finding.
func TestCheckCorpus_SubmodulePathBrokenOnTheBranch(t *testing.T) {
	t.Parallel()
	lib := testsupport.NewGitRepo(t, t.TempDir())
	writeAt(t, lib, "api.go", "package lib\n")
	writeAt(t, lib, "keep.go", "package lib\n")
	gitCommit(t, lib, "lib")

	base := stalenessRepo(t)
	writeArchcoreDoc(t, base, "a.spec.md", specDoc("See `vendor/lib/api.go`."))
	testsupport.RunGit(t, base, "-c", "protocol.file.allow=always", "submodule", "add", "-q", "file://"+filepath.ToSlash(lib), "vendor/lib")
	gitCommit(t, base, "seed")
	if got := checkCorpus(t, base); got.Totals[CheckUnresolvedPath] != 0 {
		t.Fatalf("seed: %v; %s", got.Findings, state(got))
	}

	testsupport.RunGit(t, base, "checkout", "-b", "work")
	sub := filepath.Join(base, "vendor", "lib")
	testsupport.RunGit(t, sub, "rm", "-q", "api.go")
	gitCommit(t, sub, "drop the api")
	gitCommit(t, base, "bump the submodule")

	got := checkCorpus(t, base)
	if want := []string{"unresolved_path vendor/lib/api.go.archcore/a.spec.md"}; !slices.Equal(newSubjects(got), want) || got.Blocking[CheckUnresolvedPath] != 1 {
		t.Errorf("new = %q, blocking = %v, want %q; %s", newSubjects(got), got.Blocking, want, state(got))
	}
}

// TestCheckCorpus_UnpushedCommitOnTheDefaultBranch pins that a branch is no
// base for itself: a blocking finding committed on main and not pushed is new
// against origin/main, and without a server copy the base is empty, never main.
func TestCheckCorpus_UnpushedCommitOnTheDefaultBranch(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	writeArchcoreDoc(t, base, "a.spec.md", specDoc("Plain."))
	gitCommit(t, base, "seed")
	testsupport.GitPublish(t, base)
	if got := checkCorpus(t, base); got.Base.Ref != "refs/remotes/origin/main" || len(newSubjects(got)) != 0 {
		t.Fatalf("pushed main: new = %q; %s", newSubjects(got), state(got))
	}
	writeArchcoreDoc(t, base, "b.spec.md", specDoc("See `/tmp/acme/log`."))
	gitCommit(t, base, "unpushed")

	got := checkCorpus(t, base)
	if got.Base.Ref != "refs/remotes/origin/main" || got.Blocking[CheckMachinePath] != 1 {
		t.Errorf("unpushed commit on main: blocking = %v; %s", got.Blocking, state(got))
	}

	lonely := stalenessRepo(t)
	writeArchcoreDoc(t, lonely, "a.spec.md", specDoc("See `/tmp/acme/log`."))
	gitCommit(t, lonely, "seed")
	got = checkCorpus(t, lonely)
	if !strings.Contains(got.Base.Error, "no base candidate") || got.Blocking[CheckMachinePath] != 1 {
		t.Errorf("main without a server copy: blocking = %v; %s", got.Blocking, state(got))
	}
}

// TestCheckCorpus_UninitializedSubmodule pins that a cited file in a submodule
// the clone never checked out is missing on both sides, so it is not new.
func TestCheckCorpus_UninitializedSubmodule(t *testing.T) {
	t.Parallel()
	lib := testsupport.NewGitRepo(t, t.TempDir())
	writeAt(t, lib, "api.go", "package lib\n")
	gitCommit(t, lib, "lib")
	origin := stalenessRepo(t)
	writeArchcoreDoc(t, origin, "a.spec.md", specDoc("See `vendor/lib/api.go`."))
	testsupport.RunGit(t, origin, "-c", "protocol.file.allow=always", "submodule", "add", "-q", "file://"+filepath.ToSlash(lib), "vendor/lib")
	gitCommit(t, origin, "seed")

	clone := filepath.Join(t.TempDir(), "clone")
	testsupport.RunGit(t, origin, "clone", "-q", "file://"+filepath.ToSlash(origin), clone)
	testsupport.RunGit(t, clone, "checkout", "-b", "work")
	writeAt(t, clone, "a.txt", "1\n")
	gitCommit(t, clone, "unrelated")

	got := checkCorpus(t, clone)
	if got.Totals[CheckUnresolvedPath] != 1 || len(newSubjects(got)) != 0 || len(got.Blocking) != 0 {
		t.Errorf("new = %q, blocking = %v, want the old finding only; %s", newSubjects(got), got.Blocking, state(got))
	}
}

// TestCheckNewAdvisoryKindsDoNotBlock pins corpus-check.spec#37: oversize and
// journal never join the blocking set, against an empty base (a repository with
// no remote) and when a branch grows a journal over its base.
func TestCheckNewAdvisoryKindsDoNotBlock(t *testing.T) {
	t.Parallel()
	journal := "---\ntitle: J\nstatus: accepted\n---\n\nThe author MUST cite.\n\nRevision 2026-12-01: the cap moved.\n"
	oversize := "---\ntitle: O\nstatus: accepted\nsurface: behavior\n---\n\n" + linesOf(121) + "\n"

	lonely := testsupport.NewGitRepo(t, setupArchcoreDir(t))
	testsupport.RunGit(t, lonely, "checkout", "-b", "trunk")
	writeArchcoreDoc(t, lonely, "j.rule.md", journal)
	writeArchcoreDoc(t, lonely, "o.spec.md", oversize)
	gitCommit(t, lonely, "seed")

	grown := stalenessRepo(t)
	writeArchcoreDoc(t, grown, "j.rule.md", journal)
	gitCommit(t, grown, "seed")
	testsupport.RunGit(t, grown, "checkout", "-b", "work")
	writeArchcoreDoc(t, grown, "j.rule.md", journal+"\nRevision 2026-12-05: the cap moved back.\n")
	writeArchcoreDoc(t, grown, "o.spec.md", oversize)

	for name, dir := range map[string]string{"empty base": lonely, "grown journal": grown} {
		got := checkCorpus(t, dir)
		if got.NewTotals[CheckOversize] != 1 || got.NewTotals[CheckJournal] != 1 {
			t.Errorf("%s: new = %v, want one oversize and one journal; %s", name, got.NewTotals, state(got))
		}
		if len(got.Blocking) != 0 || len(got.Incomplete) != 0 {
			t.Errorf("%s: blocking = %v, incomplete = %v, want none", name, got.Blocking, got.Incomplete)
		}
	}
}

// TestCheckCorpus_UnexpandedPhaseIsNotFinished pins the gate side of the plan
// contract's frontier: a proven phase followed by a phase that holds no
// numbered task is not a finished_plan, though every task box is checked.
func TestCheckCorpus_UnexpandedPhaseIsNotFinished(t *testing.T) {
	t.Parallel()
	base := stalenessRepo(t)
	proven := "---\ntitle: P\nstatus: draft\n---\n\n## Tasks\n\n### Phase 1: Cache\n\n1. [x] T1 Add the cache\n\n   - proof: cache test @ e67a927\n"
	writeArchcoreDoc(t, base, "waiting.plan.md", proven+"\n### Phase 2: Index\n\nCovers: index#1; expand when Phase 1 is proven.\n")
	writeArchcoreDoc(t, base, "done.plan.md", proven)

	var got []string
	for _, f := range checkCorpus(t, base).Findings {
		if f.Kind == CheckFinishedPlan {
			got = append(got, f.Doc)
		}
	}
	if want := []string{".archcore/done.plan.md"}; !slices.Equal(got, want) {
		t.Errorf("finished plans = %q, want %q", got, want)
	}
}
