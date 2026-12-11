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
	"strings"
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
// own time limit, and an output cap other than maxBatchOutput.
type batchCall struct {
	env     []string
	stdin   string
	timeout time.Duration
	limit   int
}

// runBatchEnv is runBatch with the environment, stdin, and limit of call.
func runBatchEnv(ctx context.Context, dir string, call batchCall, args ...string) (string, error) {
	if _, err := lookPath("git"); err != nil {
		return "", ErrGitAbsent
	}
	ctx, cancel := context.WithTimeout(ctx, call.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.WaitDelay = batchWaitDelay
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

// pathListing pins what every history call prints, whatever the user's git
// config says: repository-relative names (diff.relative), no rename pairing in
// the log, and a merge's diff against its first parent, so a merge that is the
// newest touch names the paths it changed.
var pathListing = []string{"--no-relative", "--diff-merges=first-parent", "--name-status", "-z", "--format=%x00%H"}

// PathHistory answers the newest commit and its move target for every path. A
// path names a file or a directory, with or without a trailing "/", relative to
// dir; a directory moved as a whole names its new directory. A path with no
// history is absent from the map.
//
// The happy path is three git calls: the prefix, one log for the newest commit
// per path, one show of those commits for renames. IF the log fails or is cut,
// THEN each path it left open is asked alone with log -1 under the short call
// limit. IF the show is cut, THEN the commits it did not list are shown again,
// each round smaller, and a commit that alone overflows keeps its sha with
// RenameUnknown. The error joins every failure; the map still holds what was
// learned.
func PathHistory(ctx context.Context, dir string, paths []string) (map[string]PathMove, error) {
	out := map[string]PathMove{}
	if len(paths) == 0 {
		return out, nil
	}
	prefix, err := query(ctx, dir, "rev-parse", "--show-prefix")
	if err != nil {
		return out, err
	}
	// git names paths from the repository root; wanted maps them back to dir.
	wanted := make(map[string]string, len(paths))
	keys := make([]string, len(paths))
	for i, p := range paths {
		keys[i] = path.Clean(prefix + strings.TrimSuffix(p, "/"))
		wanted[keys[i]] = strings.TrimSuffix(p, "/")
	}
	newest := map[string]string{}
	logErr := newestTouches(ctx, dir, batchCall{timeout: batchTimeout}, paths, wanted, newest)
	errs := []error{logErr}
	if logErr != nil {
		for i, p := range paths {
			if newest[keys[i]] == "" {
				errs = append(errs, newestTouches(ctx, dir, batchCall{timeout: callTimeout}, []string{p}, wanted, newest, "-1"))
			}
		}
	}
	renames, showErr := renamesOf(ctx, dir, slices.Compact(slices.Sorted(maps.Values(newest))))
	errs = append(errs, showErr)
	for key, sha := range newest {
		moves, shown := renames[sha]
		move := PathMove{Commit: sha, RenameUnknown: !shown}
		if target := movedTo(key, moves); target != "" {
			move.MovedTo = relativeTo(prefix, target)
		}
		out[wanted[key]] = move
	}
	return out, errors.Join(errs...)
}

// newestTouches records in newest the newest commit of each wanted key the log
// of paths lists. A cut log publishes only its complete commits.
func newestTouches(ctx context.Context, dir string, call batchCall, paths []string, wanted, newest map[string]string, limit ...string) error {
	args := append(append(append([]string{"--literal-pathspecs", "log", "--no-renames"}, limit...), pathListing...), "--")
	raw, err := runBatchEnv(ctx, dir, call, append(args, paths...)...)
	if err != nil && !errors.Is(err, ErrOutputCut) {
		return err
	}
	for _, c := range parseNameStatus(raw, err != nil) {
		for _, name := range c.names {
			for key := name; key != "." && key != "/"; key = path.Dir(key) {
				if _, ok := wanted[key]; ok && newest[key] == "" {
					newest[key] = c.sha
				}
			}
		}
	}
	return err
}

// renamesOf returns the renames of each commit in shas that git listed whole.
// A cut show is repeated for the commits it left out; when a round lists none,
// the commits go one by one, and one that alone overflows stays out.
func renamesOf(ctx context.Context, dir string, shas []string) (map[string][][2]string, error) {
	got := map[string][][2]string{}
	var errs []error
	alone := false
	for len(shas) > 0 {
		batch := shas
		if alone {
			batch = shas[:1]
		}
		args := append(append([]string{"show", "-M"}, pathListing...), batch...)
		raw, err := runBatch(ctx, dir, args...)
		if err != nil && !errors.Is(err, ErrOutputCut) {
			return got, errors.Join(append(errs, err)...)
		}
		listed := parseNameStatus(raw, err != nil)
		for _, c := range listed {
			got[c.sha] = c.renames
		}
		if err != nil {
			errs = append(errs, err)
		}
		switch {
		case alone:
			shas = shas[1:]
		case err == nil:
			shas = nil
		case len(listed) == 0:
			alone = true
		default:
			shas = slices.DeleteFunc(shas, func(sha string) bool { _, ok := got[sha]; return ok })
		}
	}
	return got, errors.Join(errs...)
}

// nameStatusCommit is one commit of a -z --name-status listing.
type nameStatusCommit struct {
	sha     string
	names   []string
	renames [][2]string
}

// parseNameStatus splits a -z --name-status listing with a %x00%H header into
// commits. A cut listing drops its last commit, whose records may be partial.
func parseNameStatus(raw string, cut bool) []nameStatusCommit {
	var commits []nameStatusCommit
	tokens := strings.Split(raw, "\x00")
	for i := 0; i < len(tokens); i++ {
		tok := strings.TrimSpace(tokens[i])
		if tok == "" {
			continue
		}
		if !nameStatusRe.MatchString(tok) {
			commits = append(commits, nameStatusCommit{sha: tok})
			continue
		}
		n := 1
		if tok[0] == 'R' || tok[0] == 'C' {
			n = 2
		}
		if len(commits) == 0 || i+n >= len(tokens) {
			break
		}
		c := &commits[len(commits)-1]
		names := tokens[i+1 : i+1+n]
		i += n
		c.names = append(c.names, names...)
		if tok[0] == 'R' {
			c.renames = append(c.renames, [2]string{names[0], names[1]})
		}
	}
	if cut && len(commits) > 0 {
		commits = commits[:len(commits)-1]
	}
	return commits
}

// relativeTo turns a repository path into a path relative to the directory
// prefix names, the form --show-prefix prints.
func relativeTo(prefix, p string) string {
	if rest, ok := strings.CutPrefix(p, prefix); ok {
		return rest
	}
	return strings.Repeat("../", strings.Count(prefix, "/")) + p
}

// nameStatusRe matches the status field of a --name-status entry; a commit hash
// is lower-case hex and never matches.
var nameStatusRe = regexp.MustCompile(`^[ACDMRTUXB][0-9]*$`)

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
