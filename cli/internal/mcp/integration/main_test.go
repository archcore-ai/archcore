package integration

import (
	"os"
	"testing"

	"archcore-cli/internal/testsupport"
)

// TestMain keeps the write locks of this package's tests out of the
// developer's own state directory. See testsupport.IsolateAmbientState.
func TestMain(m *testing.M) {
	iso := testsupport.IsolateAmbientState()
	os.Exit(iso.Finish(m.Run()))
}
