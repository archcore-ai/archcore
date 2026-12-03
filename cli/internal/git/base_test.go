package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"archcore-cli/internal/testsupport"
)

// TestExportTree_WritesOnlyKeptFiles pins that the export writes the files keep
// admits and still lists every file of the tree.
func TestExportTree_WritesOnlyKeptFiles(t *testing.T) {
	t.Parallel()
	dir := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, dir, "src/a.go", "package src\n")
	testsupport.WriteFile(t, dir, "assets/big.bin", "blob\n")
	testsupport.GitCommit(t, dir, "seed")

	dest := t.TempDir()
	names, err := ExportTree(context.Background(), dir, "HEAD", dest, func(rel string) bool { return strings.HasSuffix(rel, ".go") })
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"assets/big.bin", "src/a.go"}; !slices.Equal(names, want) {
		t.Errorf("names = %q, want %q", names, want)
	}
	if _, err := os.Stat(filepath.Join(dest, ExportDir, "src", "a.go")); err != nil {
		t.Errorf("kept file not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, ExportDir, "assets", "big.bin")); !os.IsNotExist(err) {
		t.Errorf("dropped file written: %v", err)
	}
}

func TestInRepository(t *testing.T) {
	t.Parallel()
	repo := testsupport.NewGitRepo(t, t.TempDir())
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !InRepository(filepath.Join(repo, "sub")) {
		t.Error("a subdirectory of a repository reads as outside")
	}
	if InRepository(t.TempDir()) {
		t.Error("a plain temporary directory reads as inside")
	}
}
