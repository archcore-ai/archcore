package tools

import (
	"os"
	"path/filepath"
	"sync"
	"time"

	"archcore-cli/internal/stamp"
	archsync "archcore-cli/internal/sync"
)

// manifestEntry is one cached parsed manifest, valid while the on-disk
// .sync-state.json keeps the same (mtime, size).
type manifestEntry struct {
	modTime  time.Time
	size     int64
	manifest *archsync.Manifest
}

// manifestStore serializes manifest mutations from MCP handlers and caches
// parsed manifests for readers, keyed by baseDir and invalidated on the
// manifest file's (mtime, size).
//
// mcp-go's stdio server dispatches tools/call on a worker pool, so two
// concurrent handlers doing load-modify-save directly would lose updates
// (last SaveManifest rename wins). All handler-side mutations go through
// mutate, all handler-side reads through load. Across processes mutate holds
// a file lock, so two servers on one store do not drop each other's
// relations; CLI commands in other processes keep calling sync.LoadManifest
// directly, and sync.SaveManifest's tmp+rename keeps every read whole.
type manifestStore struct {
	mu      sync.Mutex
	entries map[string]manifestEntry
}

// sharedManifestStore is package-level, keyed by baseDir. The keying is
// load-bearing rather than a test convenience: a session that moves into a git
// worktree moves the server's project root with it, so one process can serve
// several primaries over its life (project-root-resolution.spec). It also keeps
// parallel tests isolated.
var sharedManifestStore = manifestStore{entries: map[string]manifestEntry{}}

// load returns the parsed manifest for reading. Callers MUST NOT mutate the
// returned value — it is a shared snapshot; mutations go through mutate.
// A missing file yields a fresh empty manifest (mirrors sync.LoadManifest).
func (m *manifestStore) load(baseDir string) (*archsync.Manifest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.loadLocked(baseDir)
}

func (m *manifestStore) loadLocked(baseDir string) (*archsync.Manifest, error) {
	manifestFile := filepath.Join(baseDir, ".archcore", archsync.ManifestFile)
	info, statErr := os.Stat(manifestFile)
	if statErr == nil {
		if entry, ok := m.entries[baseDir]; ok &&
			entry.modTime.Equal(info.ModTime()) && entry.size == info.Size() {
			return entry.manifest, nil
		}
	}

	loaded, err := archsync.LoadManifest(baseDir)
	if err != nil {
		delete(m.entries, baseDir)
		return nil, err
	}
	if statErr == nil {
		m.entries[baseDir] = manifestEntry{modTime: info.ModTime(), size: info.Size(), manifest: loaded}
	} else {
		delete(m.entries, baseDir) // missing file: nothing to key the cache on
	}
	return loaded, nil
}

// mutate runs fn on a deep clone of the current manifest under the store lock
// and, when fn reports a change, saves the clone via sync.SaveManifest and
// publishes it. Clone-and-swap keeps readers holding the previous snapshot
// race-free — the published manifest is never modified in place.
func (m *manifestStore) mutate(baseDir string, fn func(*archsync.Manifest) bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Another server on this store runs the same load-modify-save; its save
	// changes (mtime, size), so the load below reads it once the lock is held.
	defer stamp.Lock("manifest", baseDir)()

	current, err := m.loadLocked(baseDir)
	if err != nil {
		return err
	}
	clone := current.Clone()
	if !fn(clone) {
		return nil
	}
	if err := archsync.SaveManifest(baseDir, clone); err != nil {
		return err
	}

	manifestFile := filepath.Join(baseDir, ".archcore", archsync.ManifestFile)
	if info, statErr := os.Stat(manifestFile); statErr == nil {
		m.entries[baseDir] = manifestEntry{modTime: info.ModTime(), size: info.Size(), manifest: clone}
	} else {
		delete(m.entries, baseDir)
	}
	return nil
}
