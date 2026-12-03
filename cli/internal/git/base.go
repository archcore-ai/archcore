package git

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	shallow, err := query(ctx, dir, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return Base{}, err
	}
	// The branch HEAD is on is no base for itself: its unpushed commits would
	// count as old. Detached HEAD (exit 1) names no branch.
	current, err := query(ctx, dir, "symbolic-ref", "-q", "HEAD")
	if err != nil && exitCode(err) != 1 {
		return Base{}, err
	}
	defaults := []string{"main", "master", "dev", "develop"}
	var refs []string
	var deferred string
	// A repository without origin/HEAD is ordinary (exit 1); the named branches remain.
	switch target, err := query(ctx, dir, "symbolic-ref", "-q", "refs/remotes/origin/HEAD"); {
	case err == nil && isOwnServerCopy(target, current, defaults):
		deferred = target
	case err == nil:
		refs = append(refs, target)
	case exitCode(err) != 1:
		return Base{}, err
	}
	for _, name := range defaults {
		refs = append(refs, "refs/remotes/origin/"+name)
		if local := "refs/heads/" + name; local != current {
			refs = append(refs, local)
		}
	}
	if deferred != "" {
		refs = append(refs, deferred)
	}
	best := Base{Head: head}
	var bestAhead, bestBehind int
	for _, ref := range refs {
		if ref == deferred && best.Commit != "" {
			break
		}
		// A missing or unrelated candidate is dropped, and finding none is the
		// error. Any other failure refuses: a dropped closer candidate would
		// compare against a farther base, and its old findings would hide new ones.
		if _, err := query(ctx, dir, "rev-parse", "--verify", "-q", ref+"^{commit}"); err != nil {
			if exitCode(err) == 1 {
				continue
			}
			return Base{}, err
		}
		mergeBase, err := query(ctx, dir, "merge-base", ref, head)
		switch {
		// In a shallow clone, exit 1 may only mean the merge base lies past the
		// fetched depth; a farther candidate would then be chosen.
		case err != nil && exitCode(err) == 1 && shallow == "true":
			return Base{}, fmt.Errorf("%w: the repository is a shallow clone and %s has no merge base in its history, fetch its full history", ErrNoBase, ref)
		case err != nil && exitCode(err) == 1:
			continue
		case err != nil:
			return Base{}, err
		}
		ahead, err := countCommits(ctx, dir, mergeBase+".."+head)
		if err != nil {
			return Base{}, err
		}
		behind, err := countCommits(ctx, dir, mergeBase+".."+ref)
		if err != nil {
			return Base{}, err
		}
		if best.Commit == "" || ahead < bestAhead || ahead == bestAhead && behind < bestBehind {
			best.Ref, best.Commit, bestAhead, bestBehind = ref, mergeBase, ahead, behind
		}
	}
	if best.Commit != "" {
		return best, nil
	}
	if shallow == "true" {
		return Base{}, fmt.Errorf("%w: the repository is a shallow clone, fetch its full history", ErrNoBase)
	}
	return Base{}, ErrNoBase
}

// isOwnServerCopy reports whether the origin/HEAD target is the server copy of
// the branch HEAD is on and that branch has no default name, as in a clone of a
// checkout that sat on a feature branch. As a base it would make every pushed
// commit of the branch old, so it counts only when no other candidate shares
// history with HEAD (corpus-check.spec, Surface).
func isOwnServerCopy(target, current string, defaults []string) bool {
	name, ok := strings.CutPrefix(current, "refs/heads/")
	return ok && target == "refs/remotes/origin/"+name && !slices.Contains(defaults, name)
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

// Index modes of a symbolic link and of a submodule commit.
const (
	symlinkMode = "120000"
	gitlinkMode = "160000"
)

// stagedListingFactor raises the output cap of the staged listing over the
// plain one the head reads: each entry adds a mode, an object name, and a stage.
// shortcut: equal to the head's cap only while paths average 24 bytes or more;
// count only the name bytes if a real tree cuts here first.
const stagedListingFactor = 4

// Tree is what ExportTree read, relative to the exported directory: every file
// commit holds, the target of each symbolic link among them, and the submodules,
// whose files the export does not hold.
type Tree struct {
	Files    []string
	Links    map[string]string
	Gitlinks []string
}

// ExportTree writes the files commit holds under dir that keep admits, and every
// symbolic link, into dest/ExportDir. It works through an index of its own in
// dest: the repository index, HEAD, the worktree list, and the hooks stay
// untouched.
func ExportTree(ctx context.Context, dir, commit, dest string, keep func(rel string) bool) (Tree, error) {
	top, err := query(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return Tree{}, err
	}
	prefix, err := query(ctx, dir, "rev-parse", "--show-prefix")
	if err != nil {
		return Tree{}, err
	}
	treeish := commit
	if prefix != "" {
		treeish += ":" + strings.TrimSuffix(prefix, "/")
	}
	// An LFS pointer is enough to prove a path exists; smudging would download.
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dest, "index"), "GIT_LFS_SKIP_SMUDGE=1"}
	isolated := []string{"-c", "core.hooksPath=" + os.DevNull, "-c", "core.splitIndex=false", "-c", "core.sparseCheckout=false"}
	if _, err := runBatchEnv(ctx, top, batchCall{env: env, timeout: batchTimeout}, append(isolated, "read-tree", treeish)...); err != nil {
		return Tree{}, err
	}
	out, err := runBatchEnv(ctx, top, batchCall{env: env, timeout: batchTimeout, limit: stagedListingFactor * maxBatchOutput}, "ls-files", "-s", "-z")
	if err != nil {
		return Tree{}, err
	}
	tree := Tree{Links: map[string]string{}}
	var kept strings.Builder
	for _, entry := range splitNames(out) {
		meta, name, _ := strings.Cut(entry, "\t")
		link := strings.HasPrefix(meta, symlinkMode+" ")
		tree.Files = append(tree.Files, name)
		switch {
		case link:
			tree.Links[name] = ""
		case strings.HasPrefix(meta, gitlinkMode+" "):
			tree.Gitlinks = append(tree.Gitlinks, name)
			continue
		}
		if link || keep(name) {
			kept.WriteString(name + "\x00")
		}
	}
	exported := filepath.Join(dest, ExportDir)
	if kept.Len() > 0 {
		checkout := append(isolated, "checkout-index", "--stdin", "-z", "--prefix="+filepath.ToSlash(exported)+"/")
		if _, err := runBatchEnv(ctx, top, batchCall{env: env, stdin: kept.String(), timeout: exportTimeout}, checkout...); err != nil {
			return Tree{}, err
		}
	}
	// checkout-index creates nothing for an empty set.
	if err := os.MkdirAll(exported, 0o700); err != nil {
		return Tree{}, err
	}
	for name := range tree.Links {
		full := filepath.Join(exported, filepath.FromSlash(name))
		target, err := os.Readlink(full)
		if err != nil {
			// Without core.symlinks, git writes the target as the file's text.
			data, readErr := os.ReadFile(full)
			if readErr != nil {
				return Tree{}, readErr
			}
			target = string(data)
		}
		tree.Links[name] = filepath.ToSlash(target)
	}
	return tree, nil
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
// or dir or a directory above it holds a .git entry, along the path as given or
// with its symbolic links resolved. It is a guard and asks no git process, so a
// failing git cannot read as "outside": a path it cannot resolve or an entry it
// cannot stat counts as inside.
func InRepository(dir string) bool {
	if os.Getenv("GIT_DIR") != "" {
		return true
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return true
	}
	resolved, err := filepath.EvalSymlinks(abs)
	return err != nil || hasGitAbove(abs) || hasGitAbove(resolved)
}

func hasGitAbove(abs string) bool {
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

// exitCode returns the status git exited with, or -1 when git did not exit on
// its own.
func exitCode(err error) int {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	return -1
}
