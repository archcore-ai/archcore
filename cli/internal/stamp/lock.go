package stamp

import (
	"os"
	"path/filepath"
)

// Lock takes the exclusive cross-process lock named by scope for the project
// store at baseDir and returns its release. It waits for another holder, and
// the operating system frees the lock of a process that died.
//
// Advisory: with no state directory, or a lock file that cannot be opened or
// locked, the release is a no-op, because a write must not fail for its lock.
func Lock(scope, baseDir string) func() {
	dir := DirFor("write-locks")
	if dir == "" || os.MkdirAll(dir, 0o700) != nil {
		return func() {}
	}
	if resolved, err := filepath.EvalSymlinks(baseDir); err == nil {
		baseDir = resolved
	}
	file, err := os.OpenFile(PathFor(dir, scope+"\x00"+baseDir), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return func() {}
	}
	if err := lockFile(file); err != nil {
		_ = file.Close()
		return func() {}
	}
	return func() { _ = file.Close() }
}
