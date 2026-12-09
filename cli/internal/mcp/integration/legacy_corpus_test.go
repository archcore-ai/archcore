package integration

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"archcore-cli/templates"
)

// legacyCorpusDir holds the corpus that the v0.15.13 binary generated; see
// scripts/build-legacy-corpus.sh. It is the compatibility floor for the type
// system: every document in it must keep working on every later CLI.
const legacyCorpusDir = "testdata/legacy-v0.15.13"

// legacyCorpusDocs counts the fixture documents plus the unknown-surface copy
// copyLegacyCorpus adds.
const legacyCorpusDocs = 25

// unknownSurfaceDoc is a copy of the fixture spec that carries a surface value
// outside the five, so the reads meet one (spec-surface-and-legacy-types.spec F3).
const unknownSurfaceDoc = "acme-spec-unknown-surface.spec.md"

func copyLegacyCorpus(t *testing.T, dst string) {
	t.Helper()
	err := filepath.WalkDir(legacyCorpusDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(legacyCorpusDir, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copy legacy corpus: %v", err)
	}
	spec, err := os.ReadFile(filepath.Join(legacyCorpusDir, "acme-spec.spec.md"))
	if err != nil {
		t.Fatal(err)
	}
	writeFixtureFile(t, filepath.Join(dst, unknownSurfaceDoc), strings.Replace(string(spec), "status: draft\n", "status: draft\nsurface: cli\n", 1))
}

func hashTree(t *testing.T, root string) map[string]string {
	t.Helper()
	sums := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		rel, _ := filepath.Rel(root, path)
		sums[rel] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatalf("hash %s: %v", root, err)
	}
	return sums
}

func assertTreeUnchanged(t *testing.T, root string, before map[string]string) {
	t.Helper()
	after := hashTree(t, root)
	if len(after) != len(before) {
		t.Errorf("%s: %d files after the read calls, %d before", root, len(after), len(before))
	}
	for rel, sum := range before {
		if after[rel] != sum {
			t.Errorf("%s/%s changed during read calls", root, rel)
		}
	}
}

// legacyCorpusProjects returns the two ways a project reaches the corpus: as
// its own .archcore/, and mounted as a global source of an empty project.
func legacyCorpusProjects(t *testing.T) map[string]struct{ base, corpus string } {
	t.Helper()
	local := t.TempDir()
	copyLegacyCorpus(t, filepath.Join(local, ".archcore"))

	parent := t.TempDir()
	mounted := filepath.Join(parent, "shared", ".archcore")
	copyLegacyCorpus(t, mounted)
	primary := filepath.Join(parent, "primary")
	writeFixtureFile(t, filepath.Join(primary, ".archcore", "settings.json"),
		"{\n  \"sync\": \"none\",\n  \"globals\": [\n    { \"id\": \"acme\", \"path\": \"../shared/.archcore\" }\n  ]\n}\n")

	return map[string]struct{ base, corpus string }{
		"local":  {base: local, corpus: filepath.Join(local, ".archcore")},
		"global": {base: primary, corpus: mounted},
	}
}

func TestLegacyCorpus_ReadCallsServeEveryType(t *testing.T) {
	for name, project := range legacyCorpusProjects(t) {
		t.Run(name, func(t *testing.T) {
			before := hashTree(t, project.corpus)
			beforeBase := hashTree(t, project.base)
			c := newTestClient(t, project.base)

			docs := decodeListedDocs(t, mustCallTool(t, c, "list_documents", map[string]any{"limit": 100}))
			if name == "local" && len(docs) != legacyCorpusDocs {
				t.Fatalf("list_documents: want %d docs, got %d", legacyCorpusDocs, len(docs))
			}

			for _, typ := range templates.ValidTypes() {
				listed := decodeListedDocs(t, mustCallTool(t, c, "list_documents", map[string]any{"types": []string{typ}}))
				if len(listed) == 0 {
					t.Errorf("list_documents types=[%s]: no document served", typ)
				}
				searched := decodeJSON[struct {
					Index []struct {
						Path string `json:"path"`
					} `json:"index"`
				}](t, mustCallTool(t, c, "search_documents", map[string]any{"types": []string{typ}}))
				if len(searched.Index) != len(listed) {
					t.Errorf("search_documents types=[%s]: %d rows, list_documents has %d", typ, len(searched.Index), len(listed))
				}
			}

			mustCallTool(t, c, "search_documents", map[string]any{"content": "acme"})
			mustCallTool(t, c, "search_documents", map[string]any{"for_path": "cli/main.go"})
			mustCallTool(t, c, "search_documents", map[string]any{"for_path": "cli/main.go", "mode": "full"})

			unknown := false
			for _, d := range decodeListedDocs(t, mustCallTool(t, c, "list_documents", map[string]any{"types": []string{"spec"}})) {
				unknown = unknown || strings.HasSuffix(d.Path, unknownSurfaceDoc)
			}
			if !unknown {
				t.Errorf("list_documents types=[spec] does not serve %s", unknownSurfaceDoc)
			}

			for _, d := range docs {
				mustCallTool(t, c, "get_document", map[string]any{"path": d.Path})
				mustCallTool(t, c, "list_relations", map[string]any{"path": d.Path})
			}

			assertTreeUnchanged(t, project.corpus, before)
			assertTreeUnchanged(t, project.base, beforeBase)
		})
	}
}

func TestLegacyCorpus_WritesKeepWorking(t *testing.T) {
	base := t.TempDir()
	copyLegacyCorpus(t, filepath.Join(base, ".archcore"))
	spec := filepath.Join(base, ".archcore", "acme-spec.spec.md")
	raw, err := os.ReadFile(spec)
	if err != nil {
		t.Fatal(err)
	}
	withKey := strings.Replace(string(raw), "status: draft\n", "status: draft\nacme_extra_key: kept\n", 1)
	if err := os.WriteFile(spec, []byte(withKey), 0o644); err != nil {
		t.Fatal(err)
	}
	c := newTestClient(t, base)

	mustCallTool(t, c, "update_document", map[string]any{"path": ".archcore/acme-spec.spec.md", "status": "accepted"})
	updated, err := os.ReadFile(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), "acme_extra_key: kept") {
		t.Errorf("update_document dropped an unknown frontmatter key:\n%s", updated)
	}

	mustCallTool(t, c, "add_relation", map[string]any{
		"source": ".archcore/acme-guide.guide.md",
		"target": ".archcore/acme-doc.doc.md",
		"type":   "related",
	})

	for _, typ := range templates.ValidTypes() {
		mustCallTool(t, c, "create_document", map[string]any{"type": typ, "filename": "fresh-" + typ})
	}
	docs := decodeListedDocs(t, mustCallTool(t, c, "list_documents", map[string]any{"limit": 100}))
	if want := legacyCorpusDocs + len(templates.ValidTypes()); len(docs) != want {
		t.Errorf("after the writes: want %d docs, got %d", want, len(docs))
	}
}
