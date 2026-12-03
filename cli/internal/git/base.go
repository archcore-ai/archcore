package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Base is the merge base a branch is compared against.
type Base struct {
	Ref    string
	Commit string
	Head   string
}

// ErrNoBase reports that no default-branch candidate shares history with HEAD.
var ErrNoBase = errors.New("no base candidate has a merge base with HEAD")

// ExportDir is the directory under the ExportTree destination that holds the files.
const ExportDir = "tree"

// BranchBase picks the merge base of HEAD with the default-branch candidate it
// is closest to (corpus-check.spec, Surface). It reads only.
func BranchBase(ctx context.Context, dir string) (Base, error) {
	head, err := query(ctx, dir, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return Base{}, fmt.Errorf("resolving HEAD: %w", err)
	}
	var refs []string
	// A repository without origin/HEAD is ordinary; the named branches remain.
	if target, err := query(ctx, dir, "symbolic-ref", "-q", "refs/remotes/origin/HEAD"); err == nil {
		refs = append(refs, target)
	}
	for _, name := range []string{"main", "master", "dev", "develop"} {
		refs = append(refs, "refs/remotes/origin/"+name, "refs/heads/"+name)
	}
	best := Base{Head: head}
	var bestAhead, bestBehind int
	for _, ref := range refs {
		// A missing or unrelated candidate is dropped; finding none is the error.
		mergeBase, err := query(ctx, dir, "merge-base", ref, head)
		if err != nil {
			continue
		}
		ahead, err := countCommits(ctx, dir, mergeBase+".."+head)
		if err != nil {
			continue
		}
		behind, err := countCommits(ctx, dir, mergeBase+".."+ref)
		if err != nil {
			continue
		}
		if best.Commit == "" || ahead < bestAhead || ahead == bestAhead && behind < bestBehind {
			best.Ref, best.Commit, bestAhead, bestBehind = ref, mergeBase, ahead, behind
		}
	}
	if best.Commit != "" {
		return best, nil
	}
	if shallow, err := query(ctx, dir, "rev-parse", "--is-shallow-repository"); err == nil && shallow == "true" {
		return Base{}, fmt.Errorf("%w: the repository is a shallow clone, fetch its full history", ErrNoBase)
	}
	return Base{}, ErrNoBase
}

// IsClean reports whether the working tree holds no change and no untracked
// file. It takes no optional lock, so the index is not rewritten.
func IsClean(ctx context.Context, dir string) (bool, error) {
	out, err := query(ctx, dir, "--no-optional-locks", "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return false, err
	}
	return out == "", nil
}

// exportTimeout bounds writing the exported files: unlike a query, the work
// grows with the size of the tree.
const exportTimeout = 5 * time.Minute

// ExportTree writes the files commit holds under dir that keep admits into
// dest/ExportDir, and returns every file commit holds there, relative to dir.
// It works through an index of its own in dest: the repository index, HEAD, the
// worktree list, and the hooks stay untouched.
func ExportTree(ctx context.Context, dir, commit, dest string, keep func(rel string) bool) ([]string, error) {
	top, err := query(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	prefix, err := query(ctx, dir, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, err
	}
	treeish := commit
	if prefix != "" {
		treeish += ":" + strings.TrimSuffix(prefix, "/")
	}
	// An LFS pointer is enough to prove a path exists; smudging would download.
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dest, "index"), "GIT_LFS_SKIP_SMUDGE=1"}
	isolated := []string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.splitIndex=false", "-c", "core.sparseCheckout=false"}
	if _, err := runBatchEnv(ctx, top, batchCall{env: env, timeout: batchTimeout}, append(isolated, "read-tree", treeish)...); err != nil {
		return nil, fmt.Errorf("read-tree: %w", err)
	}
	out, err := runBatchEnv(ctx, top, batchCall{env: env, timeout: batchTimeout}, "ls-files", "-z")
	if err != nil {
		return nil, err
	}
	names := splitNames(out)
	var kept strings.Builder
	for _, name := range names {
		if keep(name) {
			kept.WriteString(name + "\x00")
		}
	}
	if kept.Len() > 0 {
		checkout := append(isolated, "checkout-index", "--stdin", "-z", "--prefix="+filepath.ToSlash(filepath.Join(dest, ExportDir))+"/")
		if _, err := runBatchEnv(ctx, top, batchCall{env: env, stdin: kept.String(), timeout: exportTimeout}, checkout...); err != nil {
			return nil, fmt.Errorf("checkout-index: %w", err)
		}
	}
	// checkout-index creates nothing for an empty set.
	if err := os.MkdirAll(filepath.Join(dest, ExportDir), 0o700); err != nil {
		return nil, err
	}
	return names, nil
}

// query runs one on-demand git query under the batch budget: a history walk cut
// by the hook budget would silently pick a farther base.
func query(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := runBatch(ctx, dir, args...)
	return strings.TrimSpace(out), err
}

func countCommits(ctx context.Context, dir, span string) (int, error) {
	out, err := query(ctx, dir, "rev-list", "--count", span)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

// InRepository reports whether dir lies in a git working tree: GIT_DIR is set,
// or dir or a directory above it holds a .git entry. It is a guard and asks no
// git process, so a failing git cannot read as "outside": an entry it cannot
// stat counts as inside.
func InRepository(dir string) bool {
	if os.Getenv("GIT_DIR") != "" {
		return true
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return true
	}
	for {
		if _, err := os.Lstat(filepath.Join(abs, ".git")); !errors.Is(err, os.ErrNotExist) {
			return true
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return false
		}
		abs = parent
	}
}
