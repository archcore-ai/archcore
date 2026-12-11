package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"archcore-cli/internal/testsupport"
)

func headSHA(t *testing.T, dir, rev string) string {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "rev-parse", rev).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// R1-18: diff.relative=true in the user's config does not change the names
// PathHistory reads, inside the project or across its boundary.
func TestPathHistory_NestedProjectIgnoresDiffRelative(t *testing.T) {
	requireGit(t)
	t.Parallel()
	dir := initRepo(t, map[string]string{"cli/gone.md": "a\n", "gone.md": "root\n", "cli/src/a.go": "package src // alpha\n", "cli/src/out.go": "package src // out\n"})
	runGit(t, dir, "config", "diff.relative", "true")
	runGit(t, dir, "rm", "-q", "cli/gone.md")
	runGit(t, dir, "mv", "cli/src/a.go", "cli/src/b.go")
	runGit(t, dir, "mv", "cli/src/out.go", "out.go")
	testsupport.GitCommit(t, dir, "move")
	testsupport.WriteFile(t, dir, "gone.md", "root 2\n")
	testsupport.GitCommit(t, dir, "edit root")

	got, err := PathHistory(context.Background(), filepath.Join(dir, "cli"), []string{"gone.md", "src/a.go", "src/out.go"})
	if err != nil {
		t.Fatal(err)
	}
	move := headSHA(t, dir, "HEAD~1")
	if got["gone.md"].Commit != move {
		t.Errorf("deleted file = %+v, want commit %s", got["gone.md"], move)
	}
	if got["src/a.go"].MovedTo != "src/b.go" || got["src/out.go"].MovedTo != "../out.go" {
		t.Errorf("moves = %+v, want src/b.go and ../out.go", got)
	}
}

// R2-01: a merge whose resolution deletes a file both parents hold is that
// file's newest touch.
func TestPathHistory_MergeResolutionDeletionIsTheNewestTouch(t *testing.T) {
	requireGit(t)
	t.Parallel()
	dir := initRepo(t, map[string]string{"f.txt": "f\n", "x.txt": "x\n"})
	runGit(t, dir, "checkout", "-q", "-b", "side")
	testsupport.WriteFile(t, dir, "side.txt", "s\n")
	testsupport.GitCommit(t, dir, "side")
	runGit(t, dir, "checkout", "-q", "-")
	testsupport.WriteFile(t, dir, "x.txt", "x2\n")
	testsupport.GitCommit(t, dir, "main")
	runGit(t, dir, "merge", "-q", "--no-ff", "--no-commit", "side")
	runGit(t, dir, "rm", "-q", "f.txt")
	testsupport.GitCommit(t, dir, "merge and delete")

	got, err := PathHistory(context.Background(), dir, []string{"f.txt", "x.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if merge := headSHA(t, dir, "HEAD"); got["f.txt"].Commit != merge {
		t.Errorf("f.txt = %+v, want the merge %s", got["f.txt"], merge)
	}
}

// historyRepo has a moved file a, a deleted file b, an edited file c, and a
// file d only the first commit touched.
func historyRepo(t *testing.T) string {
	t.Helper()
	dir := initRepo(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n", "d.txt": "d\n"})
	runGit(t, dir, "mv", "a.txt", "a2.txt")
	testsupport.GitCommit(t, dir, "move a")
	runGit(t, dir, "rm", "-q", "b.txt")
	testsupport.GitCommit(t, dir, "drop b")
	testsupport.WriteFile(t, dir, "c.txt", "c2\n")
	testsupport.GitCommit(t, dir, "edit c")
	return dir
}

// fakeGit puts a git wrapper first on PATH that logs each call and fails or
// overfills the answers mode names; it returns the call log path.
func fakeGit(t *testing.T, mode string) string {
	t.Helper()
	real, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not found")
	}
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	// A cut answer ends inside its last record: the real answer loses its last
	// three bytes, then filler passes the output cap.
	script := `#!/bin/sh
echo "$*" >> '` + calls + `'
cut=no
case "` + mode + `:$*" in
prefix-fails:*rev-parse*) exit 1 ;;
show-fails:*" show "*) exit 1 ;;
log-fails:*" log "*) case "$*" in *" -1 "*) ;; *) exit 1 ;; esac ;;
show-cut:*" show "*) cut=yes ;;
log-cut:*" log "*) case "$*" in *" -1 "*) ;; *) cut=yes ;; esac ;;
esac
if [ $cut = no ]; then exec '` + real + `' "$@"; fi
'` + real + `' "$@" > '` + calls + `.out'
st=$?
size=$(wc -c < '` + calls + `.out')
head -c $((size - 3)) '` + calls + `.out'
head -c 17000000 /dev/zero | tr '\000' a
exit $st
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

func countCalls(t *testing.T, calls string) (logs, singles, shows int) {
	t.Helper()
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		switch {
		case strings.Contains(line, " log ") && strings.Contains(line, " -1 "):
			singles++
		case strings.Contains(line, " log "):
			logs++
		case strings.Contains(line, " show "):
			shows++
		}
	}
	return logs, singles, shows
}

// TestPathHistory_EachStepDegrades pins every row of the path evidence table:
// what a failed or cut step leaves, and that the calls stay bounded.
func TestPathHistory_EachStepDegrades(t *testing.T) {
	requireGit(t)
	paths := []string{"a.txt", "b.txt", "c.txt", "d.txt", "never.txt"}
	for _, tc := range []struct {
		mode                 string
		logs, singles, shows int
		wantErr              bool
		check                func(t *testing.T, got map[string]PathMove)
	}{
		{mode: "none", logs: 1, singles: 0, shows: 1, check: func(t *testing.T, got map[string]PathMove) {
			if got["a.txt"].MovedTo != "a2.txt" || len(got) != 4 {
				t.Errorf("history = %+v, want four paths and the move of a", got)
			}
		}},
		{mode: "prefix-fails", wantErr: true, check: func(t *testing.T, got map[string]PathMove) {
			if len(got) != 0 {
				t.Errorf("history = %+v, want none", got)
			}
		}},
		{mode: "log-fails", logs: 1, singles: 5, shows: 1, wantErr: true, check: func(t *testing.T, got map[string]PathMove) {
			if got["a.txt"].MovedTo != "a2.txt" || got["d.txt"].Commit == "" || len(got) != 4 {
				t.Errorf("history = %+v, want every tracked path from the single lookups", got)
			}
		}},
		{mode: "log-cut", logs: 1, singles: 2, shows: 1, wantErr: true, check: func(t *testing.T, got map[string]PathMove) {
			if got["a.txt"].MovedTo != "a2.txt" || got["d.txt"].Commit == "" || len(got) != 4 {
				t.Errorf("history = %+v, want d from its single lookup and the rest from the log", got)
			}
		}},
		{mode: "show-fails", logs: 1, singles: 0, shows: 1, wantErr: true, check: func(t *testing.T, got map[string]PathMove) {
			for _, p := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
				if got[p].Commit == "" || !got[p].RenameUnknown || got[p].MovedTo != "" {
					t.Errorf("%s = %+v, want its commit kept with the rename unknown", p, got[p])
				}
			}
		}},
		{mode: "show-cut", logs: 1, singles: 0, shows: 3, wantErr: true, check: func(t *testing.T, got map[string]PathMove) {
			unknown := 0
			for _, p := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
				if got[p].Commit == "" {
					t.Errorf("%s lost its known commit: %+v", p, got[p])
				}
				if got[p].RenameUnknown {
					unknown++
				}
			}
			if unknown != 1 {
				t.Errorf("history = %+v, want exactly the overflowing commit's path unknown", got)
			}
		}},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			dir := historyRepo(t)
			calls := fakeGit(t, tc.mode)
			got, err := PathHistory(context.Background(), dir, paths)
			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, want error %v", err, tc.wantErr)
			}
			tc.check(t, got)
			if tc.mode == "prefix-fails" {
				return
			}
			if logs, singles, shows := countCalls(t, calls); logs != tc.logs || singles != tc.singles || shows != tc.shows {
				t.Errorf("calls: log %d, log -1 %d, show %d; want %d, %d, %d", logs, singles, shows, tc.logs, tc.singles, tc.shows)
			}
		})
	}
}
