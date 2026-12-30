package stamp

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

// TestLock_SerializesHoldersOfOneStore: each Lock call opens the lock file
// anew, as a second process would, so two goroutines stand in for two servers.
func TestLock_SerializesHoldersOfOneStore(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	base := t.TempDir()

	var holders, overlaps atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 200 {
				release := Lock("test", base)
				if holders.Add(1) != 1 {
					overlaps.Add(1)
				}
				runtime.Gosched()
				holders.Add(-1)
				release()
			}
		})
	}
	wg.Wait()
	if n := overlaps.Load(); n != 0 {
		t.Errorf("two holders ran at once %d times", n)
	}
}

func TestLock_WithoutAStateDirectoryIsANoOp(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	Lock("test", t.TempDir())()
}
