package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"archcore-cli/internal/testsupport"
)

func requireGit(t *testing.T) {
	t.Helper()
	testsupport.RequireGit(t)
}

// initRepo creates a repository with one commit and returns its directory.
func initRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := testsupport.NewGitRepo(t, t.TempDir())
	for name, body := range files {
		testsupport.WriteFile(t, dir, name, body)
	}
	if len(files) > 0 {
		testsupport.GitCommit(t, dir, "initial")
	}
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	testsupport.RunGit(t, dir, args...)
}

func TestDetectRepoURL_NonGitDir(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	got := DetectRepoURL(context.Background(), dir)
	if got != "" {
		t.Errorf("DetectRepoURL(non-git) = %q, want empty string", got)
	}
}

func TestDetectRepoURL_WithRemote(t *testing.T) {
	dir := initRepo(t, nil)
	runGit(t, dir, "remote", "add", "origin", "https://github.com/example/repo.git")

	got := DetectRepoURL(context.Background(), dir)
	want := "https://github.com/example/repo.git"
	if got != want {
		t.Errorf("DetectRepoURL = %q, want %q", got, want)
	}
}

func TestDetectRepoURL_NoOriginRemote(t *testing.T) {
	dir := initRepo(t, nil)
	got := DetectRepoURL(context.Background(), dir)
	if got != "" {
		t.Errorf("DetectRepoURL(no origin) = %q, want empty string", got)
	}
}

// TestRun_GitAbsent pins the distinction the empty-string contract hides: a
// machine without git must be reportable as such, not as "no remote".
func TestRun_GitAbsent(t *testing.T) {
	original := lookPath
	lookPath = func(string) (string, error) { return "", errors.New("not found") }
	t.Cleanup(func() { lookPath = original })

	if _, _, err := run(context.Background(), t.TempDir(), "status"); !errors.Is(err, ErrGitAbsent) {
		t.Errorf("run() error = %v, want ErrGitAbsent", err)
	}
	if got := DetectRepoURL(context.Background(), t.TempDir()); got != "" {
		t.Errorf("DetectRepoURL without git = %q, want empty string", got)
	}
	if _, err := LastCommitTouching(context.Background(), t.TempDir(), "."); !errors.Is(err, ErrGitAbsent) {
		t.Errorf("LastCommitTouching without git = %v, want ErrGitAbsent", err)
	}
}

// TestLastCommitTouching_OutsideARepo pins what replaced the IsRepo probe: the
// query itself reports "not a repository", so callers need no separate check.
func TestLastCommitTouching_OutsideARepo(t *testing.T) {
	requireGit(t)
	if _, err := LastCommitTouching(context.Background(), t.TempDir(), ".archcore/"); err == nil {
		t.Error("LastCommitTouching outside a repository returned no error")
	}
}

// TestCapWriter_TruncatesAtTheCap: git output is unbounded in principle, and
// ChangedSince over a long gap lists every changed file.
func TestCapWriter_TruncatesAtTheCap(t *testing.T) {
	t.Parallel()
	var w capWriter
	chunk := make([]byte, 4096)
	for range (maxOutput / len(chunk)) + 2 {
		if n, err := w.Write(chunk); n != len(chunk) || err != nil {
			t.Fatalf("Write() = %d, %v; want %d, nil", n, err, len(chunk))
		}
	}
	if len(w.buf) > maxOutput {
		t.Errorf("buffered %d bytes, want at most %d", len(w.buf), maxOutput)
	}
	if !w.truncated {
		t.Error("truncated flag not set after exceeding the cap")
	}
}

// TestCapWriter_KeepsSmallOutputWhole is the counterpart: an ordinary result
// must arrive intact and unflagged.
func TestCapWriter_KeepsSmallOutputWhole(t *testing.T) {
	t.Parallel()
	var w capWriter
	w.Write([]byte("a.txt\nb.txt\n"))
	if got := string(w.buf); got != "a.txt\nb.txt\n" {
		t.Errorf("buf = %q, want the input verbatim", got)
	}
	if w.truncated {
		t.Error("small output was flagged truncated")
	}
}

func TestCapWriter_OutputOfExactlyTheCapIsWhole(t *testing.T) {
	t.Parallel()
	var w capWriter
	if n, _ := w.Write(bytes.Repeat([]byte("a"), maxOutput)); n != maxOutput {
		t.Fatalf("Write returned %d, want %d", n, maxOutput)
	}
	if w.truncated {
		t.Error("output of exactly maxOutput bytes was flagged truncated")
	}
	if n, _ := w.Write([]byte("b")); n != 1 || !w.truncated || len(w.buf) != maxOutput {
		t.Errorf("one byte over: n=%d truncated=%v len=%d", n, w.truncated, len(w.buf))
	}
}

func TestCurrentBranch(t *testing.T) {
	dir := initRepo(t, map[string]string{"a.txt": "a"})
	branch, err := CurrentBranch(context.Background(), dir)
	if err != nil {
		t.Fatalf("CurrentBranch: %v", err)
	}
	if branch == "" || branch == "HEAD" {
		t.Errorf("CurrentBranch = %q, want a branch name", branch)
	}
}

func TestCurrentBranch_NonGitDir(t *testing.T) {
	requireGit(t)
	if _, err := CurrentBranch(context.Background(), t.TempDir()); err == nil {
		t.Error("CurrentBranch(non-git) = nil error, want error")
	}
}

func TestLastCommitTouching(t *testing.T) {
	dir := initRepo(t, map[string]string{".archcore/a.adr.md": "doc", "src/main.go": "code"})

	sha, err := LastCommitTouching(context.Background(), dir, ".archcore/")
	if err != nil {
		t.Fatalf("LastCommitTouching: %v", err)
	}
	if len(sha) != 40 {
		t.Errorf("LastCommitTouching = %q, want a 40-char hash", sha)
	}

	// A pathspec with no history is an ordinary state, not a failure.
	empty, err := LastCommitTouching(context.Background(), dir, "no-such-dir/")
	if err != nil {
		t.Fatalf("LastCommitTouching(absent pathspec): %v", err)
	}
	if empty != "" {
		t.Errorf("LastCommitTouching(absent pathspec) = %q, want empty string", empty)
	}
}

func TestChangedSince(t *testing.T) {
	dir := initRepo(t, map[string]string{".archcore/a.adr.md": "doc", "src/main.go": "code"})
	sha, err := LastCommitTouching(context.Background(), dir, ".archcore/")
	if err != nil {
		t.Fatalf("LastCommitTouching: %v", err)
	}

	// Nothing has moved since the documentation commit.
	changed, err := ChangedSince(context.Background(), dir, sha, ":(exclude).archcore/")
	if err != nil {
		t.Fatalf("ChangedSince: %v", err)
	}
	if len(changed) != 0 {
		t.Errorf("ChangedSince(no new commits) = %v, want none", changed)
	}

	// Move the code, leave the documentation behind.
	if err := os.WriteFile(filepath.Join(dir, "src", "main.go"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "code only")

	changed, err = ChangedSince(context.Background(), dir, sha, ":(exclude).archcore/")
	if err != nil {
		t.Fatalf("ChangedSince: %v", err)
	}
	if len(changed) != 1 || changed[0] != "src/main.go" {
		t.Errorf("ChangedSince = %v, want [src/main.go]", changed)
	}
}

func TestLastTouched(t *testing.T) {
	t.Parallel()
	repo := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.RunGit(t, repo, "config", "log.showRoot", "false")
	testsupport.WriteFile(t, repo, "app/docs/старый файл.md", "a")
	testsupport.WriteFile(t, repo, "app/docs/sub/edited.md", "a")
	testsupport.WriteFile(t, repo, "app/docs/deleted.md", "a")
	testsupport.WriteFile(t, repo, "outside.md", "a")
	testsupport.GitCommit(t, repo, "first")
	testsupport.WriteFile(t, repo, "app/docs/sub/edited.md", "b")
	testsupport.RunGit(t, repo, "rm", "-q", "app/docs/deleted.md")
	testsupport.GitCommit(t, repo, "second")
	testsupport.WriteFile(t, repo, "app/docs/new.md", "a")

	got, err := LastTouched(t.Context(), filepath.Join(repo, "app", "docs"))
	if err != nil {
		t.Fatal(err)
	}

	first, second := got["старый файл.md"], got["sub/edited.md"]
	deleted, listed := got["deleted.md"]
	if len(got) != 3 || first.IsZero() || !second.After(first) || !listed || !deleted.IsZero() {
		t.Errorf("LastTouched = %v, want the committed files under dir, sub/edited.md the newer, deleted.md at zero", got)
	}
}

func TestLastTouched_MergeResolution(t *testing.T) {
	t.Parallel()
	repo := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, repo, "docs/resolved.md", "a")
	testsupport.WriteFile(t, repo, "docs/dropped.md", "a")
	testsupport.GitCommit(t, repo, "base")
	testsupport.RunGit(t, repo, "checkout", "-q", "-b", "side")
	testsupport.WriteFile(t, repo, "docs/side.md", "a")
	testsupport.GitCommit(t, repo, "side")
	testsupport.RunGit(t, repo, "checkout", "-q", "main")
	testsupport.WriteFile(t, repo, "docs/main.md", "a")
	testsupport.GitCommit(t, repo, "main")
	testsupport.RunGit(t, repo, "merge", "-q", "--no-ff", "--no-commit", "side")
	testsupport.WriteFile(t, repo, "docs/resolved.md", "b")
	testsupport.RunGit(t, repo, "rm", "-q", "docs/dropped.md")
	testsupport.GitCommit(t, repo, "merge")

	got, err := LastTouched(t.Context(), filepath.Join(repo, "docs"))
	if err != nil {
		t.Fatal(err)
	}

	if !got["resolved.md"].After(got["main.md"]) {
		t.Errorf("resolved.md = %v, want the merge commit, after main.md = %v", got["resolved.md"], got["main.md"])
	}
	if dropped, listed := got["dropped.md"]; !listed || !dropped.IsZero() {
		t.Errorf("dropped.md = %v, want the zero time of a file the merge deleted", dropped)
	}
}

func TestLastTouched_ShallowClone(t *testing.T) {
	t.Parallel()
	repo := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, repo, "docs/cut.md", "a")
	testsupport.GitCommit(t, repo, "cut off")
	testsupport.WriteFile(t, repo, "docs/new.md", "a")
	testsupport.GitCommit(t, repo, "boundary")
	clone := t.TempDir()
	testsupport.RunGit(t, clone, "clone", "-q", "--depth", "1", "file://"+filepath.ToSlash(repo), ".")

	got, err := LastTouched(t.Context(), filepath.Join(clone, "docs"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["cut.md"].IsZero() || !got["cut.md"].Equal(got["new.md"]) {
		t.Errorf("LastTouched = %v, want both files at the boundary commit", got)
	}
}

func TestLastTouched_WithoutHistory(t *testing.T) {
	t.Parallel()
	if _, err := LastTouched(t.Context(), t.TempDir()); err == nil {
		t.Error("a folder outside a repository must return an error, not an empty history")
	}
}

func TestBaseNameShared(t *testing.T) {
	dir := initRepo(t, map[string]string{
		"a/settings.json": "{}", "b/settings.json": "{}", "c/unique.go": "package c",
		"d/[id].tsx": "x", "e/i.tsx": "x",
	})
	tests := []struct {
		name string
		rel  string
		want bool
	}{
		{name: "two tracked files share the name", rel: "a/settings.json", want: true},
		{name: "an untracked file shares a tracked name", rel: "z/settings.json", want: true},
		{name: "one tracked file carries the name", rel: "c/unique.go", want: false},
		{name: "glob characters name only themselves", rel: "d/[id].tsx", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BaseNameShared(context.Background(), dir, tt.rel)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("BaseNameShared(%q) = %v, want %v", tt.rel, got, tt.want)
			}
		})
	}
}

func TestBaseNameShared_OutsideARepo(t *testing.T) {
	requireGit(t)
	if _, err := BaseNameShared(context.Background(), t.TempDir(), "a/x.go"); err == nil {
		t.Error("BaseNameShared outside a repository returned no error")
	}
}

func TestMovedTo(t *testing.T) {
	t.Parallel()
	renames := [][2]string{{"src/old/a.go", "src/new/a.go"}, {"src/old/b.go", "src/new/b.go"}, {"lib/x.go", "pkg/y.go"}, {"mix/a.go", "one/a.go"}, {"mix/b.go", "two/b.go"}, {"split/a", "new/a"}, {"split/b", "elsewhere/c"}}
	for key, want := range map[string]string{
		"src/old":   "src/new",
		"lib/x.go":  "pkg/y.go",
		"lib":       "",
		"mix":       "",
		"src/other": "",
		"split":     "",
	} {
		if got := movedTo(key, renames); got != want {
			t.Errorf("movedTo(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestPathHistory_OnePassAnswersEveryPath(t *testing.T) {
	requireGit(t)
	t.Parallel()
	dir := initRepo(t, map[string]string{"src/old/a.go": "package old // alpha\n", "keep.txt": "1\n", "gone.txt": "2\n"})
	runGit(t, dir, "mv", "src/old", "src/new")
	runGit(t, dir, "rm", "-q", "gone.txt")
	testsupport.GitCommit(t, dir, "move")
	testsupport.WriteFile(t, dir, "keep.txt", "3\n")
	testsupport.GitCommit(t, dir, "edit")

	got, err := PathHistory(context.Background(), dir, []string{"src/old/", "src/old/a.go", "gone.txt", "never.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if got["src/old"].MovedTo != "src/new" || got["src/old/a.go"].MovedTo != "src/new/a.go" {
		t.Errorf("moves = %+v, want the directory and the file target", got)
	}
	if got["gone.txt"].Commit == "" || got["gone.txt"].MovedTo != "" || got["gone.txt"].Commit != got["src/old"].Commit {
		t.Errorf("gone.txt = %+v, want the move commit and no target", got["gone.txt"])
	}
	if _, ok := got["never.txt"]; ok || len(got) != 3 {
		t.Errorf("history = %+v, want three paths and none for never.txt", got)
	}
}

// R1-18: in a project below the repository root, history keys are relative to
// the project, and a same-named path at the repository root does not answer.
func TestPathHistory_NestedProjectKeysByProjectPath(t *testing.T) {
	requireGit(t)
	t.Parallel()
	dir := initRepo(t, map[string]string{"cli/examples/x/AGENTS.md": "a\n", "examples/x/AGENTS.md": "root\n", "cli/src/a.go": "package src // alpha\n"})
	runGit(t, dir, "rm", "-q", "cli/examples/x/AGENTS.md")
	runGit(t, dir, "mv", "cli/src/a.go", "cli/src/b.go")
	testsupport.GitCommit(t, dir, "move")
	testsupport.WriteFile(t, dir, "examples/x/AGENTS.md", "root 2\n")
	testsupport.GitCommit(t, dir, "edit root")

	got, err := PathHistory(context.Background(), filepath.Join(dir, "cli"), []string{"examples/x/AGENTS.md", "src/a.go"})
	if err != nil {
		t.Fatal(err)
	}
	sha, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD~1").Output()
	if err != nil {
		t.Fatal(err)
	}
	move := strings.TrimSpace(string(sha))
	if got["examples/x/AGENTS.md"].Commit != move || got["examples/x/AGENTS.md"].MovedTo != "" {
		t.Errorf("deleted file = %+v, want commit %s and no target", got["examples/x/AGENTS.md"], move)
	}
	if got["src/a.go"].MovedTo != "src/b.go" {
		t.Errorf("renamed file = %+v, want target src/b.go relative to the project", got["src/a.go"])
	}
}

func TestDirtyFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	gitCmd := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(rel, body string) {
		t.Helper()
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitCmd("init", "-q")
	write("app/a.go", "a")
	write("app/moved.go", "a long enough body to be recognized as a rename")
	write("app/clean.go", "c")
	write("other/x.go", "x")
	gitCmd("add", ".")
	gitCmd("commit", "-qm", "x")
	write("app/a.go", "changed")
	write("app/deep/new file.go", "n")
	write("other/x.go", "changed")
	gitCmd("mv", "app/moved.go", "app/target.go")

	got, err := DirtyFiles(t.Context(), filepath.Join(dir, "app"))
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if want := []string{"a.go", "deep/new file.go", "target.go"}; !slices.Equal(got, want) {
		t.Errorf("DirtyFiles = %q, want %q", got, want)
	}
}

// TestDirtyFiles_CutListing: a tree with more changes than the cap still names
// the first ones, and every name is whole.
func TestDirtyFiles_CutListing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	long := strings.Repeat("n", 240)
	for i := range maxOutput/240 + 100 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%05d%s", i, long)), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := DirtyFiles(t.Context(), dir)
	if err != nil || len(got) == 0 {
		t.Fatalf("DirtyFiles = %d names, %v; want the names before the cap", len(got), err)
	}
	if last := got[len(got)-1]; len(last) != 245 {
		t.Errorf("last name is a fragment of %d bytes", len(last))
	}
}
