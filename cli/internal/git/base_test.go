package git

import (
	"context"
	"maps"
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
	if err := os.Symlink("assets", filepath.Join(dir, "media")); err != nil {
		t.Fatal(err)
	}
	testsupport.GitCommit(t, dir, "seed")

	dest := t.TempDir()
	tree, err := ExportTree(context.Background(), dir, "HEAD", dest, func(rel string) bool { return strings.HasSuffix(rel, ".go") })
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"assets/big.bin", "media", "src/a.go"}; !slices.Equal(tree.Files, want) {
		t.Errorf("files = %q, want %q", tree.Files, want)
	}
	if want := map[string]string{"media": "assets"}; !maps.Equal(tree.Links, want) {
		t.Errorf("links = %q, want %q", tree.Links, want)
	}
	if _, err := os.Stat(filepath.Join(dest, ExportDir, "src", "a.go")); err != nil {
		t.Errorf("kept file not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, ExportDir, "assets", "big.bin")); !os.IsNotExist(err) {
		t.Errorf("dropped file written: %v", err)
	}
}

// TestInRepository pins the guard over a subdirectory, a symbolic link into a
// repository from outside it, and GIT_DIR. It sets the environment, so it does
// not run in parallel.
func TestInRepository(t *testing.T) {
	repo := testsupport.NewGitRepo(t, t.TempDir())
	if err := os.MkdirAll(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "web")
	if err := os.Symlink(filepath.Join(repo, "sub"), link); err != nil {
		t.Fatal(err)
	}
	plain := t.TempDir()
	for name, tc := range map[string]struct {
		dir  string
		want bool
	}{
		"subdirectory":     {filepath.Join(repo, "sub"), true},
		"link into a repo": {link, true},
		"plain directory":  {plain, false},
	} {
		if got := InRepository(tc.dir); got != tc.want {
			t.Errorf("%s: InRepository = %v, want %v", name, got, tc.want)
		}
	}
	t.Setenv("GIT_DIR", filepath.Join(repo, ".git"))
	if !InRepository(plain) {
		t.Error("GIT_DIR set: a plain directory reads as outside")
	}
}
