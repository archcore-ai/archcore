package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
// file's newest touch, and a path the merge only brought in keeps its side
// commit whatever other path is asked with it.
func TestPathHistory_MergeResolutionDeletionIsTheNewestTouch(t *testing.T) {
	requireGit(t)
	t.Parallel()
	dir := initRepo(t, map[string]string{"f.txt": "f\n", "x.txt": "x\n"})
	runGit(t, dir, "checkout", "-q", "-b", "side")
	testsupport.WriteFile(t, dir, "side.txt", "s\n")
	testsupport.GitCommit(t, dir, "side")
	side := headSHA(t, dir, "HEAD")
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
	for _, paths := range [][]string{{"side.txt"}, {"side.txt", "f.txt"}} {
		got, err := PathHistory(context.Background(), dir, paths)
		if err != nil {
			t.Fatal(err)
		}
		if got["side.txt"].Commit != side {
			t.Errorf("side.txt asked with %q = %+v, want the side commit %s", paths, got["side.txt"], side)
		}
	}
}

// historyRepo has a moved file a, a deleted file b, an edited file c, a file d
// only the first commit touched, and a directory e whose two files are deleted
// one commit apart.
func historyRepo(t *testing.T) string {
	t.Helper()
	dir := initRepo(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n", "d.txt": "d\n", "e/x.txt": "x\n", "e/y.txt": "y\n"})
	runGit(t, dir, "mv", "a.txt", "a2.txt")
	testsupport.GitCommit(t, dir, "move a")
	runGit(t, dir, "rm", "-q", "b.txt")
	testsupport.GitCommit(t, dir, "drop b")
	testsupport.WriteFile(t, dir, "c.txt", "c2\n")
	testsupport.GitCommit(t, dir, "edit c")
	runGit(t, dir, "rm", "-q", "e/x.txt")
	testsupport.GitCommit(t, dir, "drop e/x")
	runGit(t, dir, "rm", "-q", "e/y.txt")
	testsupport.GitCommit(t, dir, "drop e/y")
	return dir
}

// fakeGit puts a git wrapper first on PATH that logs each call. A call whose
// arguments match the shell pattern fails when action is "fail", and comes back
// cut when action is "cut", and with a line that is no commit name first when
// action is "junk"; it returns the call log path.
func fakeGit(t *testing.T, pattern, action string) string {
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
case "$*" in
` + pattern + `) ;;
*) exec '` + real + `' "$@" ;;
esac
if [ ` + action + ` = fail ]; then exit 129; fi
if [ ` + action + ` = junk ]; then echo "gpg: Signature made by nobody"; exec '` + real + `' "$@"; fi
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

func countCalls(t *testing.T, calls string) (logs, diffs int) {
	t.Helper()
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	logs = strings.Count(string(data), " log -1 ")
	diffs = strings.Count(string(data), " diff-tree ")
	return logs, diffs
}

// TestPathHistory_EachStepDegrades pins every row of the path evidence table:
// what a failed or cut call leaves, that it touches only its own path or
// commit, and that the calls stay one per path and one per commit.
func TestPathHistory_EachStepDegrades(t *testing.T) {
	requireGit(t)
	paths := []string{"a.txt", "b.txt", "c.txt", "d.txt", "never.txt", "e/", "e/x.txt"}
	whole := func(t *testing.T, got map[string]PathMove, except ...string) {
		t.Helper()
		for _, p := range []string{"a.txt", "b.txt", "c.txt", "d.txt", "e", "e/x.txt"} {
			if !slices.Contains(except, p) && (got[p].Commit == "" || got[p].RenameUnknown) {
				t.Errorf("%s = %+v, want its commit and a known rename", p, got[p])
			}
		}
		if !slices.Contains(except, "a.txt") && got["a.txt"].MovedTo != "a2.txt" {
			t.Errorf("a.txt = %+v, want moved to a2.txt", got["a.txt"])
		}
		if _, ok := got["never.txt"]; ok {
			t.Errorf("never.txt = %+v, want absent", got["never.txt"])
		}
	}
	for _, tc := range []struct {
		name, pattern, action string
		logs, diffs           int
		wantErr               bool
		check                 func(t *testing.T, dir string, got map[string]PathMove)
	}{
		{name: "none", pattern: "no-match", action: "fail", logs: 7, diffs: 5, check: func(t *testing.T, _ string, got map[string]PathMove) {
			whole(t, got)
		}},
		{name: "prefix-fails", pattern: "*rev-parse*", action: "fail", wantErr: true, check: func(t *testing.T, _ string, got map[string]PathMove) {
			if len(got) != 0 {
				t.Errorf("history = %+v, want none", got)
			}
		}},
		// R3-01: a git without --no-relative or --diff-merges still answers.
		{name: "old-git", pattern: "*--no-relative*|*--diff-merges*", action: "fail", logs: 7, diffs: 5, check: func(t *testing.T, _ string, got map[string]PathMove) {
			whole(t, got)
		}},
		// R3-02: the directory's failed log does not borrow its child's commit.
		{name: "log-fails", pattern: `*log*--\ e/`, action: "fail", logs: 7, diffs: 4, wantErr: true, check: func(t *testing.T, dir string, got map[string]PathMove) {
			whole(t, got, "e")
			if _, ok := got["e"]; ok {
				t.Errorf("e = %+v, want absent after its log failed", got["e"])
			}
			if got["e/x.txt"].Commit != headSHA(t, dir, "HEAD~1") {
				t.Errorf("e/x.txt = %+v, want its own commit", got["e/x.txt"])
			}
		}},
		{name: "log-cut", pattern: `*log*--\ b.txt`, action: "cut", logs: 7, diffs: 4, wantErr: true, check: func(t *testing.T, _ string, got map[string]PathMove) {
			whole(t, got, "b.txt")
			if _, ok := got["b.txt"]; ok {
				t.Errorf("b.txt = %+v, want absent after its log was cut", got["b.txt"])
			}
		}},
		// R4-01: a log line that is no commit name never becomes the evidence.
		{name: "log-junk", pattern: `*log*--\ b.txt`, action: "junk", logs: 7, diffs: 4, wantErr: true, check: func(t *testing.T, _ string, got map[string]PathMove) {
			whole(t, got, "b.txt")
			if _, ok := got["b.txt"]; ok {
				t.Errorf("b.txt = %+v, want absent after its log printed no commit name", got["b.txt"])
			}
		}},
		{name: "diff-fails", pattern: "*diff-tree*", action: "fail", logs: 7, diffs: 5, wantErr: true, check: func(t *testing.T, _ string, got map[string]PathMove) {
			for _, p := range []string{"a.txt", "b.txt", "c.txt", "e", "e/x.txt"} {
				if got[p].Commit == "" || !got[p].RenameUnknown || got[p].MovedTo != "" {
					t.Errorf("%s = %+v, want its commit kept with the rename unknown", p, got[p])
				}
			}
			if got["d.txt"].Commit == "" || got["d.txt"].RenameUnknown {
				t.Errorf("d.txt = %+v, want the root commit, which renames nothing", got["d.txt"])
			}
		}},
		// R1-04: a cut listing of one commit keeps its sha, and only that commit's path is unknown.
		{name: "diff-cut", pattern: "*diff-tree*MOVE", action: "cut", logs: 7, diffs: 5, wantErr: true, check: func(t *testing.T, dir string, got map[string]PathMove) {
			whole(t, got, "a.txt")
			if got["a.txt"].Commit != headSHA(t, dir, "HEAD~4") || !got["a.txt"].RenameUnknown || got["a.txt"].MovedTo != "" {
				t.Errorf("a.txt = %+v, want its commit kept with the rename unknown", got["a.txt"])
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := historyRepo(t)
			calls := fakeGit(t, strings.ReplaceAll(tc.pattern, "MOVE", headSHA(t, dir, "HEAD~4")), tc.action)
			got, err := PathHistory(context.Background(), dir, paths)
			if (err != nil) != tc.wantErr {
				t.Errorf("err = %v, want error %v", err, tc.wantErr)
			}
			tc.check(t, dir, got)
			if tc.name == "prefix-fails" {
				return
			}
			if logs, diffs := countCalls(t, calls); logs != tc.logs || diffs != tc.diffs {
				t.Errorf("calls: log -1 %d, diff-tree %d; want %d, %d", logs, diffs, tc.logs, tc.diffs)
			}
		})
	}
}

// R4-01: log.showSignature=true in the user's config does not put the
// signature check text where PathHistory reads the commit.
func TestPathHistory_SignedCommitIgnoresShowSignature(t *testing.T) {
	requireGit(t)
	t.Parallel()
	dir := initRepo(t, map[string]string{"f.txt": "f\n"})
	runGit(t, dir, "rm", "-q", "f.txt")
	written, err := exec.Command("git", "-C", dir, "write-tree").Output()
	if err != nil {
		t.Fatal(err)
	}
	tree := strings.TrimSpace(string(written))
	body := "tree " + tree + "\nparent " + headSHA(t, dir, "HEAD") + "\nauthor a <a@b> 1700000000 +0000\ncommitter a <a@b> 1700000000 +0000\n" +
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n AAAA\n -----END PGP SIGNATURE-----\n\ndelete f\n"
	testsupport.WriteFile(t, dir, "commit.txt", body)
	out, err := exec.Command("git", "-C", dir, "hash-object", "-t", "commit", "-w", "commit.txt").Output()
	if err != nil {
		t.Fatal(err)
	}
	signed := strings.TrimSpace(string(out))
	runGit(t, dir, "update-ref", "HEAD", signed)
	gpg := filepath.Join(t.TempDir(), "gpg")
	if err := os.WriteFile(gpg, []byte("#!/bin/sh\necho 'gpg: Signature made by nobody' >&2\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "config", "gpg.program", gpg)
	runGit(t, dir, "config", "log.showSignature", "true")

	got, err := PathHistory(context.Background(), dir, []string{"f.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if got["f.txt"].Commit != signed || got["f.txt"].RenameUnknown {
		t.Errorf("f.txt = %+v, want the signed commit %s", got["f.txt"], signed)
	}
}

// R5-01: log.follow=true in the user's config does not move the newest touch
// from a merge that changed the path against both parents to one parent.
// R5-02: diff.renameLimit=1 does not hide a move.
func TestPathHistory_IgnoresFollowAndRenameLimit(t *testing.T) {
	requireGit(t)
	t.Parallel()
	dir := initRepo(t, map[string]string{"f.txt": "base\n"})
	runGit(t, dir, "checkout", "-q", "-b", "side")
	testsupport.WriteFile(t, dir, "f.txt", "side\n")
	testsupport.GitCommit(t, dir, "side")
	runGit(t, dir, "checkout", "-q", "-")
	testsupport.WriteFile(t, dir, "f.txt", "main\n")
	testsupport.GitCommit(t, dir, "main")
	_ = exec.Command("git", "-C", dir, "merge", "-q", "side").Run()
	testsupport.WriteFile(t, dir, "f.txt", "resolved\n")
	testsupport.GitCommit(t, dir, "merge")
	merge := headSHA(t, dir, "HEAD")
	for _, name := range []string{"m1.txt", "m2.txt", "m3.txt"} {
		testsupport.WriteFile(t, dir, name, strings.Repeat(name+" line\n", 20))
	}
	testsupport.GitCommit(t, dir, "add movers")
	for _, name := range []string{"m1", "m2", "m3"} {
		runGit(t, dir, "mv", name+".txt", name+"-moved.txt")
		testsupport.WriteFile(t, dir, name+"-moved.txt", strings.Repeat(name+".txt line\n", 20)+"edit\n")
	}
	testsupport.GitCommit(t, dir, "move and edit")
	runGit(t, dir, "config", "log.follow", "true")
	runGit(t, dir, "config", "diff.renameLimit", "1")

	got, err := PathHistory(context.Background(), dir, []string{"f.txt", "m1.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if got["f.txt"].Commit != merge {
		t.Errorf("f.txt = %+v, want the merge %s", got["f.txt"], merge)
	}
	if got["m1.txt"].MovedTo != "m1-moved.txt" {
		t.Errorf("m1.txt = %+v, want moved to m1-moved.txt", got["m1.txt"])
	}
}
