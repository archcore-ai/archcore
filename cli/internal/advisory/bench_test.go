package advisory

import (
	"context"
	"fmt"
	"testing"

	"archcore-cli/internal/docs"
	"archcore-cli/internal/testsupport"
	"archcore-cli/templates"
)

// Benchmarks for the two advisory paths that run inside a host budget.
//
// Each iteration resets the scan cache, because a hook is a short-lived process
// that always starts cold. Measuring the warm path would report a number the
// real invocation never sees.
//
// These are measurements, not assertions: a wall-clock threshold in a test is
// flaky on shared CI and would be the first thing disabled. The budget claim is
// asserted deterministically by the scan-count tests in cmd.

func benchCorpus(tb testing.TB, n int) string {
	tb.Helper()
	return testsupport.BuildCorpus(tb, tb.TempDir(), n)
}

// BenchmarkCodeAlignment runs the pre-write path. It is the one that blocks the
// user: the installed host timeout is one second and the budget is p95 ≤ 150 ms.
func BenchmarkCodeAlignment(b *testing.B) {
	for _, n := range []int{300, 3000} {
		b.Run(sizeName(n), func(b *testing.B) {
			base := benchCorpus(b, n)
			b.ReportAllocs()
			for b.Loop() {
				docs.ResetCache()
				CodeAlignment(base, "src/api/handler.go")
			}
		})
	}
}

// BenchmarkPrecision runs one post-write document check. Post-write only
// reports, so its budget is the looser one (3 s).
func BenchmarkPrecision(b *testing.B) {
	for _, n := range []int{300, 3000} {
		b.Run(sizeName(n), func(b *testing.B) {
			base := benchCorpus(b, n)
			b.ReportAllocs()
			for b.Loop() {
				docs.ResetCache()
				Precision(base, "mcp__archcore__update_document", "domain00/doc-00000.rule.md")
			}
		})
	}
}

func sizeName(n int) string {
	if n >= 1000 {
		return string(rune('0'+n/1000)) + "000docs"
	}
	return string(rune('0'+n/100)) + "00docs"
}

// TestBuildCorpus_SpansBothHalvesOfTheAllowlist pins what the benchmark
// measures: a corpus that misses a ranked type, or holds only ranked types,
// measures a different filter than the one every source edit runs through.
// The corpus is read back from disk, not from a second list.
func TestBuildCorpus_SpansBothHalvesOfTheAllowlist(t *testing.T) {
	t.Parallel()
	base := benchCorpus(t, 40)
	corpus, err := docs.ScanLocal(base, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(corpus) == 0 {
		t.Fatal("the corpus holds no documents, so this test proves nothing")
	}
	present := make(map[templates.DocumentType]bool, len(corpus))
	for _, doc := range corpus {
		present[doc.Type] = true
	}
	for typ := range alignmentTypePriority {
		if !present[typ] {
			t.Errorf("corpus has no %s: the benchmark never opens a document of a ranked type", typ)
		}
	}
	unranked := 0
	for typ := range present {
		if _, ranked := alignmentTypePriority[typ]; !ranked {
			unranked++
		}
	}
	if unranked == 0 {
		t.Error("corpus holds only ranked types: the benchmark never rejects a document by type")
	}
}

// BenchmarkCheckCorpus runs archcore check over a committed corpus with code to
// scan, the base pass skipped (clean tree, base = HEAD) as on a field run.
func BenchmarkCheckCorpus(b *testing.B) {
	base := testsupport.NewGitRepo(b, benchCorpus(b, 300))
	for i := range 2000 {
		testsupport.WriteFile(b, base, fmt.Sprintf("src/pkg%02d/file%04d.go", i%40, i), fmt.Sprintf("package pkg\n\nfunc Handle%04d() string { return \"value %d\" }\n", i, i))
	}
	testsupport.GitCommit(b, base, "seed")
	b.ReportAllocs()
	for b.Loop() {
		if _, err := CheckCorpusFor(context.Background(), base, nil); err != nil {
			b.Fatal(err)
		}
	}
}
