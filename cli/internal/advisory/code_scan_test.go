package advisory

import (
	"strings"
	"testing"
	"unsafe"
)

// R1-06: no key of the scan result points into the scanned file's text, so a
// finished worker's file can be collected.
func TestScanContent_KeysOwnTheirBytes(t *testing.T) {
	t.Parallel()
	content := strings.Repeat("x", 1024) + " KeepAlpha see feed-cards.spec here and \"literal text\" " + strings.Repeat("y", 1024)
	out := newCodeScan()
	out.scanContent("src/a.go", content, map[string][]citedToken{"KeepAlpha": nil}, map[string][]string{"lite": {"literal text"}})
	if !out.identifiers["KeepAlpha"] || len(out.citations) == 0 {
		t.Fatalf("scan = %+v, want the identifier and the citation", out)
	}
	start := uintptr(unsafe.Pointer(unsafe.StringData(content)))
	inside := func(key string) bool {
		p := uintptr(unsafe.Pointer(unsafe.StringData(key)))
		return p >= start && p < start+uintptr(len(content))
	}
	for key := range out.identifiers {
		if inside(key) {
			t.Errorf("identifier key %q points into the file text", key)
		}
	}
	for key := range out.citations {
		if inside(key) {
			t.Errorf("citation key %q points into the file text", key)
		}
	}
}
