package advisory

import (
	"bytes"
	"io"
	"iter"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"

	"archcore-cli/templates"
)

// maxScannedFileBytes skips generated and vendored blobs: a source file a
// document cites is far smaller, and one huge bundle would dominate the pass.
const maxScannedFileBytes = 1 << 20

// prefixBytes keys the substring index; four bytes are two Cyrillic letters.
const prefixBytes = 4

var (
	// codeCiteTextRe finds "<slug>.<type>" with no file-name character but "/"
	// before it; the caller drops a match that continues as a file name ("Foo.spec.ts").
	codeCiteTextRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.-])(` + codeCiteRe + `)`)
	// looseCiteRe finds the prose form "<slug> <type>" ("feed spec §18"); only a
	// slug the corpus holds makes it a citation, so "the plan" stays a phrase.
	looseCiteRe = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])([a-z0-9]+(?:-[a-z0-9]+)*) (` + strings.Join(docTypeNames(), "|") + `)\b`)
	// looseCiteNeedles are the literals looseCiteRe cannot match without.
	looseCiteNeedles = func() []string {
		var needles []string
		for _, t := range docTypeNames() {
			needles = append(needles, " "+t)
		}
		return needles
	}()
	// scannedExtensions are the code and interface-text files a claim is checked
	// against: the code-reference list plus the localization formats.
	scannedExtensions = func() map[string]bool {
		set := map[string]bool{".strings": true, ".xcstrings": true, ".plist": true}
		for _, ext := range templates.CodeReferenceExtensions {
			set["."+ext] = true
		}
		delete(set, ".md")
		return set
	}()
)

type codeScan struct {
	identifiers map[string]bool
	substrings  map[string]bool
	// citations maps a "<slug>.<type>" citation to the files that hold it.
	citations map[string][]string
	// looseCitations maps the "<slug> <type>" form, keyed "<slug>.<type>".
	looseCitations map[string][]string
}

// maxScanWorkers bounds the goroutines that read and scan files; each holds one
// file at a time, so the pool holds at most this many files in memory.
const maxScanWorkers = 8

// scanCode reads every tracked source and text file outside .archcore/ once and
// reports which wanted identifiers, as whole tokens, and which substrings it
// holds, and which document citations appear where. A Markdown file outside
// .archcore/ is read for citations only: a README naming its contract cites it,
// but its prose proves no identifier exists. A file that cannot be read is
// skipped: the check is advisory and reports what it could read.
//
// A bounded pool scans the files; each worker fills its own result, and the
// merge yields sets and sorted file lists, so the answer does not depend on
// which worker read which file.
func scanCode(baseDir string, tracked []string, wanted map[string][]citedToken, substrings []string) codeScan {
	index := map[string][]string{}
	for _, s := range substrings {
		if len(s) >= prefixBytes {
			index[s[:prefixBytes]] = append(index[s[:prefixBytes]], s)
		}
	}
	files := make(chan string)
	parts := make([]codeScan, min(runtime.GOMAXPROCS(0), maxScanWorkers))
	var wg sync.WaitGroup
	for w := range parts {
		parts[w] = newCodeScan()
		wg.Go(func() {
			for rel := range files {
				parts[w].scanFile(baseDir, rel, wanted, index)
			}
		})
	}
	for _, rel := range tracked {
		ext := strings.ToLower(path.Ext(rel))
		if !strings.HasPrefix(rel, ".archcore/") && (scannedExtensions[ext] || ext == ".md") {
			files <- rel
		}
	}
	close(files)
	wg.Wait()

	out := newCodeScan()
	for _, part := range parts {
		maps.Copy(out.identifiers, part.identifiers)
		maps.Copy(out.substrings, part.substrings)
		for cite, at := range part.citations {
			out.citations[cite] = append(out.citations[cite], at...)
		}
		for cite, at := range part.looseCitations {
			out.looseCitations[cite] = append(out.looseCitations[cite], at...)
		}
	}
	for _, at := range out.citations {
		slices.Sort(at)
	}
	for _, at := range out.looseCitations {
		slices.Sort(at)
	}
	return out
}

func newCodeScan() codeScan {
	return codeScan{identifiers: map[string]bool{}, substrings: map[string]bool{}, citations: map[string][]string{}, looseCitations: map[string][]string{}}
}

// scanFile adds what one file holds to out.
func (out codeScan) scanFile(baseDir, rel string, wanted map[string][]citedToken, index map[string][]string) {
	data, ok := readScanned(filepath.Join(baseDir, filepath.FromSlash(rel)))
	if !ok {
		return
	}
	out.scanContent(rel, string(data), wanted, index)
}

// scanContent adds what content, the text of file rel, holds to out. A map key
// is never cut from content: it would keep the whole file alive in the result.
func (out codeScan) scanContent(rel, content string, wanted map[string][]citedToken, index map[string][]string) {
	for _, m := range codeCiteTextRe.FindAllStringSubmatchIndex(content, -1) {
		// A "." that continues as a file name ("Foo.spec.ts") ends no citation;
		// a sentence-final "." or ".md" does.
		if end := m[3]; end+1 < len(content) && content[end] == '.' && isFileNameByte(content[end+1]) && !strings.HasPrefix(content[end:], ".md") {
			continue
		}
		cite := strings.Clone(content[m[2]:m[3]])
		out.citations[cite] = append(out.citations[cite], rel)
	}
	// The loose form needs " <type>" verbatim; most files hold none, and the
	// regexp scans every byte to learn that.
	if slices.ContainsFunc(looseCiteNeedles, func(n string) bool { return strings.Contains(content, n) }) {
		for _, m := range looseCiteRe.FindAllStringSubmatch(content, -1) {
			key := m[1] + "." + m[2]
			out.looseCitations[key] = append(out.looseCitations[key], rel)
		}
	}
	if strings.ToLower(path.Ext(rel)) == ".md" {
		return
	}
	for tok := range codeTokens(content) {
		if _, ok := wanted[tok]; ok && !out.identifiers[tok] {
			out.identifiers[strings.Clone(tok)] = true
		}
	}
	for i := 0; i+prefixBytes <= len(content); i++ {
		for _, s := range index[content[i:i+prefixBytes]] {
			if !out.substrings[s] && strings.HasPrefix(content[i:], s) {
				out.substrings[s] = true
			}
		}
	}
}

// readScanned reads a file of at most maxScannedFileBytes. It sizes the file on
// the open descriptor: a stat by path before the read cost one more lookup per
// file, 2.35 s of 4.9 s CPU on a field corpus of 14k scanned files.
func readScanned(full string) ([]byte, bool) {
	f, err := os.Open(full)
	if err != nil {
		return nil, false
	}
	// Read-only: a failed close loses nothing.
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.Size() > maxScannedFileBytes {
		return nil, false
	}
	// A file that grew after the stat is cut at the cap plus one byte and skipped.
	buf := bytes.NewBuffer(make([]byte, 0, info.Size()+bytes.MinRead))
	if _, err := buf.ReadFrom(io.LimitReader(f, maxScannedFileBytes+1)); err != nil || buf.Len() > maxScannedFileBytes {
		return nil, false
	}
	return buf.Bytes(), true
}

// codeTokens yields the identifiers of content left to right, as the pattern
// [A-Za-z_][A-Za-z0-9_]* finds them; a byte loop is several times faster.
func codeTokens(content string) iter.Seq[string] {
	return func(yield func(string) bool) {
		for i := 0; i < len(content); {
			if !isTokenStart(content[i]) {
				i++
				continue
			}
			j := i + 1
			for j < len(content) && (isTokenStart(content[j]) || content[j] >= '0' && content[j] <= '9') {
				j++
			}
			if !yield(content[i:j]) {
				return
			}
			i = j
		}
	}
}

func isTokenStart(b byte) bool {
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
