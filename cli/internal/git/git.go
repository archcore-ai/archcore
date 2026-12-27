// Package git runs the handful of git queries the CLI needs, none of which
// changes the repository. Every call is bounded: a hook runs inside a
// one-second budget, and a git invocation that blocks (a credential helper
// waiting on a tty, a network remote) must never be what spends it.
package git

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// callTimeout bounds a single git invocation. Every query here is local and
// metadata-only, so anything slower is a hang, not slow work.
const callTimeout = 500 * time.Millisecond

// waitDelay bounds how long Wait blocks on inherited pipes after the context is
// cancelled. Without it a grandchild holding the pipe open outlives the timeout.
const waitDelay = 100 * time.Millisecond

// ErrGitAbsent reports that no git executable is on PATH. It is distinct from
// "not a repository" so a caller can tell "no git installed" from "not a repo"
// instead of collapsing both into an empty result.
var ErrGitAbsent = errors.New("git executable not found in PATH")

// lookPath is a seam so tests can simulate a machine without git. Production
// never reassigns it.
var lookPath = exec.LookPath

// maxOutput bounds what one git query may return. ChangedSince over a long gap
// lists every changed file, and the caller only needs the count and the
// top-level directory names — so a truncated answer is a slightly shorter list,
// not a failure.
const maxOutput = 1 << 20

// capWriter keeps at most maxOutput bytes and discards the rest. Write never
// fails, so an oversized result truncates instead of killing the child.
type capWriter struct {
	buf       []byte
	truncated bool
	// limit overrides maxOutput when set.
	limit int
}

func (w *capWriter) Write(p []byte) (int, error) {
	n := len(p)
	limit := maxOutput
	if w.limit > 0 {
		limit = w.limit
	}
	if room := limit - len(w.buf); n > room {
		w.truncated = true
		p = p[:max(room, 0)]
	}
	w.buf = append(w.buf, p...)
	return n, nil
}

// run executes one git query in dir and returns its trimmed stdout, plus
// whether the output hit the size cap. stderr is discarded: every caller either
// has a usable result or falls back, and git's stderr embeds absolute paths.
func run(ctx context.Context, dir string, args ...string) (string, bool, error) {
	if _, err := lookPath("git"); err != nil {
		return "", false, ErrGitAbsent
	}

	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.WaitDelay = waitDelay

	var out capWriter
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", false, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out.buf)), out.truncated, nil
}

// DetectRepoURL returns the URL of the "origin" remote for the git repository
// at dir, or an empty string if detection fails (not a git repo, no remote,
// git absent). The empty-string contract is load-bearing: sync omits RepoURL
// from its payload rather than failing when detection is impossible.
func DetectRepoURL(ctx context.Context, dir string) string {
	out, _, err := run(ctx, dir, "remote", "get-url", "origin")
	if err != nil {
		return ""
	}
	return out
}

// CurrentBranch returns the checked-out branch name. A detached HEAD yields
// ErrDetachedHead so a caller can render the state rather than print "HEAD".
func CurrentBranch(ctx context.Context, dir string) (string, error) {
	out, _, err := run(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	if out == "HEAD" {
		return "", ErrDetachedHead
	}
	return out, nil
}

// ErrDetachedHead reports that the working tree has no checked-out branch.
var ErrDetachedHead = errors.New("detached HEAD")

// LastCommitTouching returns the hash of the most recent commit that changed
// anything under pathspec. An empty string with a nil error means the pathspec
// has no history yet — an ordinary state, not a failure.
func LastCommitTouching(ctx context.Context, dir, pathspec string) (string, error) {
	out, _, err := run(ctx, dir, "log", "-1", "--format=%H", "--", pathspec)
	if err != nil {
		return "", err
	}
	return out, nil
}

// BaseNameShared reports whether a tracked file other than rel carries the base
// name of rel. rel is relative to dir, and git lists paths relative to dir too.
func BaseNameShared(ctx context.Context, dir, rel string) (bool, error) {
	base := path.Base(rel)
	out, _, err := run(ctx, dir, "ls-files", "-z", "--", ":(glob)**/"+escapeGlob(base))
	if err != nil {
		return false, err
	}
	for name := range strings.SplitSeq(out, "\x00") {
		if name != "" && name != rel {
			return true, nil
		}
	}
	return false, nil
}

// escapeGlob quotes the wildmatch characters, so a Next.js route file such as
// "[id].tsx" names itself instead of every one-letter file.
func escapeGlob(name string) string {
	var b strings.Builder
	for _, r := range name {
		if strings.ContainsRune(`*?[\`, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ChangedSince lists files changed between sha and HEAD. Each element of
// excludes is passed as a git pathspec (for example ":(exclude).archcore/"), so
// a caller can ask "what changed outside the documentation?" in one query.
// Returns nil when nothing changed.
func ChangedSince(ctx context.Context, dir, sha string, excludes ...string) ([]string, error) {
	args := append([]string{"diff", "--name-only", sha + "..HEAD", "--"}, excludes...)
	out, truncated, err := run(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	names := strings.Split(out, "\n")
	if truncated && len(names) > 0 {
		// The cap can land mid-path, so the last element may be a fragment.
		names = names[:len(names)-1]
	}
	return names, nil
}

// DirtyFiles lists the changed and the untracked files under dir, relative to
// dir, in git's order. A file whose change is committed is not listed, and a
// listing past maxOutput is cut there.
//
// Optional locks stay off: this runs beside the user's own git commands, and a
// status that refreshes the index would make one of them fail on index.lock.
func DirtyFiles(ctx context.Context, dir string) ([]string, error) {
	call := batchCall{timeout: callTimeout, limit: maxOutput, wait: waitDelay}
	out, err := runBatchEnv(ctx, dir, call,
		"--no-optional-locks", "status", "--porcelain", "-z", "--untracked-files=all", "--", ".")
	if errors.Is(err, ErrOutputCut) {
		out = out[:strings.LastIndexByte(out, 0)+1] // the cap can land mid-path
	} else if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	// The porcelain format names every path from the top of the working tree.
	prefix, _, err := run(ctx, dir, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	var names []string
	entries := splitNames(out)
	for i := 0; i < len(entries); i++ {
		entry := entries[i]
		if len(entry) < 4 {
			continue
		}
		if name, under := strings.CutPrefix(entry[3:], prefix); under {
			names = append(names, name)
		}
		if strings.ContainsAny(entry[:2], "RC") {
			i++ // the next entry is the path this one was renamed or copied from
		}
	}
	return names, nil
}

// maxTouchCommits bounds the walk of LastTouched. A field repository of
// 57,000 commits answered in at most 150 ms, so the walk fits in callTimeout.
const maxTouchCommits = 2000

// LastTouched returns the commit time of the newest commit that touched each
// file under dir, keyed by the path relative to dir. A file which that
// commit deleted has the zero time. A file last touched before the newest
// maxTouchCommits commits under dir is absent.
func LastTouched(ctx context.Context, dir string) (map[string]time.Time, error) {
	call := batchCall{timeout: callTimeout, limit: maxOutput, wait: waitDelay}
	args := append(slices.Clone(pinned), "log", "-n", strconv.Itoa(maxTouchCommits),
		"--format=%x01%ct", "--name-status", "-c", "--no-renames", "-z", "--", ".")
	out, err := runBatchEnv(ctx, dir, call, args...)
	if errors.Is(err, ErrOutputCut) {
		out = out[:strings.LastIndexByte(out, 0)+1] // the cap can land mid-path
	} else if err != nil {
		return nil, err
	}
	// `--relative` leaves the paths of a merge whole, so the prefix is cut here.
	prefix, _, err := run(ctx, dir, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	touched := map[string]time.Time{}
	var when time.Time
	entries := splitNames(out)
	for i := 0; i < len(entries); i++ {
		entry := strings.TrimPrefix(entries[i], "\n")
		if stamp, isCommit := strings.CutPrefix(entry, "\x01"); isCommit {
			seconds, err := strconv.ParseInt(stamp, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("git log commit time %q: %w", stamp, err)
			}
			when = time.Unix(seconds, 0)
			continue
		}
		i++ // the path follows its status, unless the cap landed between them
		if i == len(entries) {
			break
		}
		name, under := strings.CutPrefix(entries[i], prefix)
		if _, seen := touched[name]; seen || !under {
			continue
		}
		if strings.Trim(entry, "D") == "" { // a merge has one letter per parent
			touched[name] = time.Time{}
		} else {
			touched[name] = when
		}
	}
	return touched, nil
}

// Roots names the two working trees a path can be anchored against: Current is
// the working tree holding the queried directory, Main is the repository's main
// worktree. They are equal outside a linked worktree.
type Roots struct {
	Current string
	Main    string
}

// WorktreeRoots reports both working trees for dir in one call, so a caller that
// must map a path from a linked worktree onto the main checkout gets a
// consistent pair rather than two independently timed answers.
//
// The pair shares one deadline. run bounds each invocation on its own, so
// without the wrapper two queries could spend 2×callTimeout — the whole
// one-second budget the package doc comment says a single hook has.
func WorktreeRoots(ctx context.Context, dir string) (Roots, error) {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	current, err := Toplevel(ctx, dir)
	if err != nil {
		return Roots{}, err
	}
	main, err := mainCheckout(ctx, dir)
	if err != nil {
		return Roots{}, err
	}
	return Roots{Current: current, Main: main}, nil
}

// Toplevel returns the root of the working tree that holds dir. Inside a linked
// worktree it returns that worktree, not the main checkout.
func Toplevel(ctx context.Context, dir string) (string, error) {
	out, _, err := run(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	if out == "" {
		return "", errNoWorkingTree
	}
	return out, nil
}

// errNoWorkingTree reports that `rev-parse --show-toplevel` succeeded but named
// no working tree, and errNoMainWorktree that `worktree list --porcelain`
// printed no "worktree " line. They stay separate because they answer about
// different subjects: where the caller stands, and the repository as a whole.
//
// Both are defensive. git fails outright in the states that would produce them
// today — a bare repository makes show-toplevel exit non-zero, and worktree list
// names even a bare repository's own path — so these exist to stop an empty
// answer from being returned as a valid empty path.
//
// Neither is exported: WorktreeRoots and Toplevel are the only callers, and
// theirs (config.deriveAnchor, plugin.projectEvidence) treat every failure alike.
var (
	errNoWorkingTree  = errors.New("directory is in no git working tree")
	errNoMainWorktree = errors.New("repository has no main worktree")
)

// mainCheckout returns the working tree of the repository's main worktree — the
// checkout `git worktree add` was run from. Called inside a linked worktree it
// returns the main checkout, not the caller's tree; called inside the main
// checkout it returns that checkout.
//
// The main worktree is the first entry `git worktree list --porcelain` prints,
// which is why this uses that query rather than deriving a path from
// `rev-parse --git-common-dir`: the derivation is the parent of the common
// directory only when that directory is named ".git", which a bare repository
// and `git init --separate-git-dir` both break.
//
// Inside a submodule the answer is wrong — git reports the worktree as
// <super>/.git/modules/<name> while the real checkout is <super>/<name> — so a
// caller MUST validate the returned path before trusting it.
func mainCheckout(ctx context.Context, dir string) (string, error) {
	out, _, err := run(ctx, dir, "worktree", "list", "--porcelain")
	if err != nil {
		return "", err
	}
	for line := range strings.SplitSeq(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			return strings.TrimSpace(p), nil
		}
	}
	return "", errNoMainWorktree
}

// batchTimeout bounds one whole-repository query of the corpus check. The check
// runs on demand, never in a hook, so it may read every tracked file once.
const batchTimeout = 30 * time.Second

// batchWaitDelay bounds how long a batch query waits for its output after git
// exits. A loaded host can starve the copy for longer than waitDelay, and an
// expired wait cuts the output, so the query fails instead of answering.
const batchWaitDelay = 10 * time.Second

// maxBatchOutput bounds a whole-repository query; a cut answer misses matches
// and the caller reports the cut.
const maxBatchOutput = 16 << 20

// maxBatchStderr bounds the git message a failed batch query reports: one or
// two lines say why, the rest is noise.
const maxBatchStderr = 1 << 10

// subcommand returns the git command in args, past the global options.
func subcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-c":
			i++
		case !strings.HasPrefix(args[i], "-"):
			return args[i]
		}
	}
	return strings.Join(args, " ")
}

// ErrOutputCut reports that a batch query hit maxBatchOutput.
var ErrOutputCut = errors.New("git output cut at the size cap")

func runBatch(ctx context.Context, dir string, args ...string) (string, error) {
	return runBatchEnv(ctx, dir, batchCall{timeout: batchTimeout}, args...)
}

// batchCall is what a batch query adds to the process: environment, stdin, its
// own time limit, an output cap other than maxBatchOutput, and a wait other than
// batchWaitDelay.
type batchCall struct {
	env     []string
	stdin   string
	timeout time.Duration
	limit   int
	wait    time.Duration
}

// runBatchEnv is runBatch with the environment, stdin, and limit of call.
func runBatchEnv(ctx context.Context, dir string, call batchCall, args ...string) (string, error) {
	if _, err := lookPath("git"); err != nil {
		return "", ErrGitAbsent
	}
	ctx, cancel := context.WithTimeout(ctx, call.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.WaitDelay = cmp.Or(call.wait, batchWaitDelay)
	if call.env != nil {
		cmd.Env = append(os.Environ(), call.env...)
	}
	if call.stdin != "" {
		cmd.Stdin = strings.NewReader(call.stdin)
	}
	out := capWriter{limit: cmp.Or(call.limit, maxBatchOutput)}
	stderr := capWriter{limit: maxBatchStderr}
	cmd.Stdout, cmd.Stderr = &out, &stderr
	if err := cmd.Run(); err != nil {
		reason := strings.Join(strings.Fields(string(stderr.buf)), " ")
		if reason == "" {
			return "", fmt.Errorf("git %s: %w", subcommand(args), err)
		}
		return "", fmt.Errorf("git %s: %w: %s", subcommand(args), err, reason)
	}
	if out.truncated {
		return string(out.buf), ErrOutputCut
	}
	return string(out.buf), nil
}

// TrackedFiles lists the tracked files of the repository at dir, relative to it.
func TrackedFiles(ctx context.Context, dir string) ([]string, error) {
	out, err := runBatch(ctx, dir, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	return splitNames(out), nil
}

func splitNames(out string) []string {
	return strings.FieldsFunc(out, func(r rune) bool { return r == 0 })
}

// PathMove is the newest commit that touched a path, and the path that commit
// moved it to, or "" when the commit did not move it. RenameUnknown marks a
// commit whose rename listing git could not deliver whole, so MovedTo is unset.
type PathMove struct {
	Commit        string
	MovedTo       string
	RenameUnknown bool
}

// pathWorkers bounds the git processes PathHistory runs at once.
const pathWorkers = 8

// pathCallTimeout bounds one per-path or per-commit history call. A walk that
// finds nothing reads the whole history, which on a large repository takes
// longer than callTimeout, and a cut walk reads as never-tracked.
const pathCallTimeout = 5 * time.Second

// pinned holds every history call to what this package parses whatever the
// user's config says: repository-relative names, no signature check text in the
// log's stdout, no rename following in the single-path log (it skips a merge
// that touched the path), and git's own rename limit. Config keys, not flags,
// so a git that predates a key ignores it (git 2.22 is the oldest supported).
var pinned = []string{
	"-c", "diff.relative=false", "-c", "log.showSignature=false",
	"-c", "log.follow=false", "-c", "diff.renameLimit=1000",
	"--literal-pathspecs",
}

// shaRe matches a full commit name, SHA-1 or SHA-256.
var shaRe = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// PathHistory answers the newest commit and its move target for every path. A
// path names a file or a directory, with or without a trailing "/", relative to
// dir; a directory moved as a whole names its new directory. A path with no
// history is absent from the map.
//
// Each path is one log -1, and each distinct newest commit is one diff-tree
// against its first parent; at most pathWorkers run at once. A failed log
// leaves only its path absent; a failed or cut diff-tree keeps its commit with
// RenameUnknown. The error joins every failure; the map holds what was learned.
func PathHistory(ctx context.Context, dir string, paths []string) (map[string]PathMove, error) {
	out := map[string]PathMove{}
	if len(paths) == 0 {
		return out, nil
	}
	prefix, err := query(ctx, dir, "rev-parse", "--show-prefix")
	if err != nil {
		return out, err
	}
	touches := make([][]string, len(paths))
	errs := make([]error, len(paths))
	inParallel(len(paths), func(i int) { touches[i], errs[i] = lastTouch(ctx, dir, paths[i]) })

	parents := map[string]string{}
	for _, t := range touches {
		if len(t) > 0 {
			parents[t[0]] = strings.Join(t[1:min(len(t), 2)], "")
		}
	}
	shas := slices.Sorted(maps.Keys(parents))
	renames := make([][][2]string, len(shas))
	showErrs := make([]error, len(shas))
	inParallel(len(shas), func(i int) { renames[i], showErrs[i] = renamesOf(ctx, dir, parents[shas[i]], shas[i]) })

	for i, p := range paths {
		if len(touches[i]) == 0 {
			continue
		}
		at, _ := slices.BinarySearch(shas, touches[i][0])
		move := PathMove{Commit: shas[at], RenameUnknown: showErrs[at] != nil}
		if target := movedTo(path.Clean(prefix+strings.TrimSuffix(p, "/")), renames[at]); target != "" {
			move.MovedTo = relativeTo(prefix, target)
		}
		out[strings.TrimSuffix(p, "/")] = move
	}
	return out, errors.Join(append(errs, showErrs...)...)
}

// inParallel calls fn for every index below n on at most pathWorkers goroutines.
// Each call writes only its own index, so the result does not depend on order.
func inParallel(n int, fn func(int)) {
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(n, pathWorkers) {
		wg.Go(func() {
			for i := range next {
				fn(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

// lastTouch returns the newest commit that touched p followed by its parents,
// or nothing when p has no history.
func lastTouch(ctx context.Context, dir, p string) ([]string, error) {
	args := append(slices.Clone(pinned), "log", "-1", "--format=%H %P", "--", p)
	raw, err := runBatchEnv(ctx, dir, batchCall{timeout: pathCallTimeout}, args...)
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(raw)
	for _, f := range fields {
		if !shaRe.MatchString(f) {
			return nil, fmt.Errorf("git log -1: %w: %q", ErrNotACommit, f)
		}
	}
	return fields, nil
}

// ErrNotACommit reports a log line that is not a list of commit names.
var ErrNotACommit = errors.New("not a commit name")

// renamesOf returns the renames of sha against parent, the first parent. A
// root commit has no parent and renames nothing. A cut listing is an error:
// a move is published only from a complete one.
func renamesOf(ctx context.Context, dir, parent, sha string) ([][2]string, error) {
	if parent == "" {
		return nil, nil
	}
	args := append(slices.Clone(pinned), "diff-tree", "-r", "-M", "--name-status", "-z", parent, sha)
	raw, err := runBatchEnv(ctx, dir, batchCall{timeout: pathCallTimeout}, args...)
	if err != nil {
		return nil, err
	}
	var renames [][2]string
	tokens := strings.Split(raw, "\x00")
	for i := 0; i < len(tokens); i++ {
		switch {
		case strings.HasPrefix(tokens[i], "R") && i+2 < len(tokens):
			renames = append(renames, [2]string{tokens[i+1], tokens[i+2]})
			i += 2
		case strings.HasPrefix(tokens[i], "C"):
			i += 2
		default:
			i++
		}
	}
	return renames, nil
}

// relativeTo turns a repository path into a path relative to the directory
// prefix names, the form --show-prefix prints.
func relativeTo(prefix, p string) string {
	if rest, ok := strings.CutPrefix(p, prefix); ok {
		return rest
	}
	return strings.Repeat("../", strings.Count(prefix, "/")) + p
}

// movedTo returns where renames moved key: the new path of a file, or the one
// new directory every renamed file under a directory moved to with its
// relative path kept.
func movedTo(key string, renames [][2]string) string {
	target := ""
	for _, r := range renames {
		if r[0] == key {
			return r[1]
		}
		rest, under := strings.CutPrefix(r[0], key+"/")
		if !under {
			continue
		}
		// A file that left the subtree under another name splits the directory.
		if !strings.HasSuffix(r[1], "/"+rest) {
			return ""
		}
		next := strings.TrimSuffix(r[1], "/"+rest)
		if target != "" && target != next {
			return ""
		}
		target = next
	}
	return target
}
