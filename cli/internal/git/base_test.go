package git

import (
	"context"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"archcore-cli/internal/testsupport"
)

// TestExportTree_WritesOnlyKeptFiles pins that the export writes the files keep
// admits and still lists every file of the tree.
func TestExportTree_WritesOnlyKeptFiles(t *testing.T) {
	t.Parallel()
	dir := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, dir, "src/a.go", "package src\n")
	testsupport.WriteFile(t, dir, "assets/big.bin", "blob\n")
	if err := os.Symlink("assets", filepath.Join(dir, "media")); err != nil {
		t.Fatal(err)
	}
	testsupport.GitCommit(t, dir, "seed")

	dest := t.TempDir()
	tree, err := ExportTree(context.Background(), dir, "HEAD", dest, func(rel string) bool { return strings.HasSuffix(rel, ".go") })
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"assets/big.bin", "media", "src/a.go"}; !slices.Equal(tree.Files, want) {
		t.Errorf("files = %q, want %q", tree.Files, want)
	}
	if want := map[string]string{"media": "assets"}; !maps.Equal(tree.Links, want) {
		t.Errorf("links = %q, want %q", tree.Links, want)
	}
	if _, err := os.Stat(filepath.Join(dest, ExportDir, "src", "a.go")); err != nil {
		t.Errorf("kept file not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, ExportDir, "assets", "big.bin")); !os.IsNotExist(err) {
		t.Errorf("dropped file written: %v", err)
	}
}

// TestInRepository pins the guard over a subdirectory, a symbolic link into a
// repository from outside it, and GIT_DIR. It sets the environment, so it does
// not run in parallel.
func TestInRepository(t *testing.T) {
	repo := testsupport.NewGitRepo(t, t.TempDir())
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "web")
	if err := os.Symlink(filepath.Join(repo, "sub"), link); err != nil {
		t.Fatal(err)
	}
	plain := t.TempDir()
	for name, tc := range map[string]struct {
		dir  string
		want bool
	}{
		"subdirectory":     {filepath.Join(repo, "sub"), true},
		"link into a repo": {link, true},
		"plain directory":  {plain, false},
	} {
		if got := InRepository(tc.dir); got != tc.want {
			t.Errorf("%s: InRepository = %v, want %v", name, got, tc.want)
		}
	}
	t.Setenv("GIT_DIR", filepath.Join(repo, ".git"))
	if !InRepository(plain) {
		t.Error("GIT_DIR set: a plain directory reads as outside")
	}
}

// wrapGit puts a git in front of the real one for the rest of the test: the
// shell case clause runs first, and every other call reaches the real git. It
// sets PATH, so a caller does not run in parallel.
func wrapGit(t *testing.T, clause string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the wrapper is a POSIX shell script")
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not available on PATH")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nREAL='" + gitPath + "'\ncase \" $* \" in\n" + clause + "\nesac\nexec \"$REAL\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestRunBatch_WaitsForOutputPastTheHookDelay pins that a batch query answers
// when its output closes later than the hook's wait delay, as on a loaded host.
func TestRunBatch_WaitsForOutputPastTheHookDelay(t *testing.T) {
	dir := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, dir, "a.go", "package a\n")
	testsupport.GitCommit(t, dir, "seed")
	// A background child keeps stdout open after git exits.
	wrapGit(t, `*" ls-files "*) "$REAL" "$@"; status=$?; (sleep 1) & exit $status ;;`)

	files, err := TrackedFiles(context.Background(), dir)
	if err != nil || !slices.Equal(files, []string{"a.go"}) {
		t.Errorf("TrackedFiles = %q, %v; want [a.go]", files, err)
	}
}

// TestBranchBase_RefusesWhenACandidateFails pins that a git failure on one
// candidate refuses the base instead of choosing a farther one.
func TestBranchBase_RefusesWhenACandidateFails(t *testing.T) {
	dir := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, dir, "a.go", "package a\n")
	testsupport.GitCommit(t, dir, "seed")
	testsupport.RunGit(t, dir, "checkout", "-b", "dev")
	testsupport.WriteFile(t, dir, "b.go", "package a\n")
	testsupport.GitCommit(t, dir, "dev work")
	testsupport.RunGit(t, dir, "checkout", "-b", "work")

	if base, err := BranchBase(context.Background(), dir); err != nil || base.Ref != "refs/heads/dev" {
		t.Fatalf("without a failure: base = %+v, err = %v; want dev", base, err)
	}
	wrapGit(t, `*" merge-base refs/heads/dev "*) echo "fatal: injected" >&2; exit 128 ;;`)
	if base, err := BranchBase(context.Background(), dir); err == nil {
		t.Errorf("base = %+v, want a refusal", base)
	}
}

// TestBranchBase_ShallowRefusesAMissingMergeBase pins that in a shallow clone a
// candidate with no merge base in the fetched history refuses the base instead
// of yielding to a farther candidate.
func TestBranchBase_ShallowRefusesAMissingMergeBase(t *testing.T) {
	t.Parallel()
	dir := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, dir, "a.go", "package a\n")
	testsupport.GitCommit(t, dir, "A")
	testsupport.RunGit(t, dir, "checkout", "-b", "dev")
	testsupport.WriteFile(t, dir, "x.go", "package a\n")
	testsupport.GitCommit(t, dir, "X")
	testsupport.RunGit(t, dir, "checkout", "-b", "work")
	testsupport.WriteFile(t, dir, "w.go", "package a\n")
	testsupport.GitCommit(t, dir, "W")
	testsupport.RunGit(t, dir, "checkout", "dev")
	testsupport.WriteFile(t, dir, "y.go", "package a\n")
	testsupport.GitCommit(t, dir, "Y")
	testsupport.RunGit(t, dir, "checkout", "main")
	testsupport.WriteFile(t, dir, "b.go", "package a\n")
	testsupport.GitCommit(t, dir, "B")
	testsupport.RunGit(t, dir, "checkout", "work")

	if base, err := BranchBase(context.Background(), dir); err != nil || base.Ref != "refs/heads/dev" {
		t.Fatalf("full history: base = %+v, err = %v; want dev", base, err)
	}
	// Cut the history below dev's tip, as a shallow fetch of dev would.
	tip, err := exec.Command("git", "-C", dir, "rev-parse", "dev").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "shallow"), tip, 0o644); err != nil {
		t.Fatal(err)
	}
	base, err := BranchBase(context.Background(), dir)
	if !errors.Is(err, ErrNoBase) || !strings.Contains(err.Error(), "shallow") {
		t.Errorf("shallow: base = %+v, err = %v; want a shallow-clone refusal", base, err)
	}
}

// TestBranchBase_SkipsTheBranchHEADIsOn pins that the local branch HEAD is on
// is no candidate, and that a detached HEAD keeps every candidate.
func TestBranchBase_SkipsTheBranchHEADIsOn(t *testing.T) {
	t.Parallel()
	dir := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, dir, "a.go", "package a\n")
	testsupport.GitCommit(t, dir, "seed")
	if _, err := BranchBase(context.Background(), dir); !errors.Is(err, ErrNoBase) {
		t.Errorf("on main with no other candidate: err = %v, want ErrNoBase", err)
	}
	testsupport.GitDetachHead(t, dir)
	if base, err := BranchBase(context.Background(), dir); err != nil || base.Ref != "refs/heads/main" {
		t.Errorf("detached: base = %+v, err = %v; want main", base, err)
	}
}

// TestBranchBase_DefersTheServerCopyOfAFeatureBranch pins that an origin/HEAD
// naming the feature branch HEAD is on counts only when no other candidate
// shares history with HEAD.
func TestBranchBase_DefersTheServerCopyOfAFeatureBranch(t *testing.T) {
	t.Parallel()
	dir := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, dir, "a.go", "package a\n")
	testsupport.GitCommit(t, dir, "seed")
	testsupport.RunGit(t, dir, "checkout", "-q", "-b", "feat")
	testsupport.WriteFile(t, dir, "b.go", "package a\n")
	testsupport.GitCommit(t, dir, "feature")
	testsupport.GitPublish(t, dir)
	testsupport.RunGit(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/feat")

	if base, err := BranchBase(context.Background(), dir); err != nil || base.Ref != "refs/remotes/origin/main" {
		t.Errorf("with main present: base = %+v, err = %v; want origin/main", base, err)
	}
	testsupport.RunGit(t, dir, "branch", "-q", "-D", "main")
	testsupport.RunGit(t, dir, "update-ref", "-d", "refs/remotes/origin/main")
	if base, err := BranchBase(context.Background(), dir); err != nil || base.Ref != "refs/remotes/origin/feat" {
		t.Errorf("no other candidate: base = %+v, err = %v; want origin/feat", base, err)
	}
}
