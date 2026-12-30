package advisory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"archcore-cli/internal/config"
	"archcore-cli/internal/docs"
	"archcore-cli/internal/git"
	"archcore-cli/templates"
)

// Code-alignment injection and the file-context result behind it
// (file-context-resolution.spec).
//
// An agent about to edit a file has no reason to know a rule constrains it. This
// finds the documents that name the file or its directories, adds the rules
// that name no path at all, and puts them in front of the edit. The same result
// serves search_documents for_path, so the hook and the agent's call agree.
//
// Cost is bounded by the accept-list, not by corpus size: only the ranked types
// are ever opened, so the walk rejects most of the corpus before reading
// anything. Removing that filter puts the whole corpus back on a path that
// blocks the user's edit.

// DefaultSourceRoots are the directories treated as source code when
// settings.json declares none.
var DefaultSourceRoots = []string{
	"src", "lib", "app", "pkg", "cmd", "internal", "apps", "packages", "modules", "components",
}

// ContextReason says why a document applies to a file. It reaches the MCP
// wire, so it carries a type (§G).
type ContextReason string

// File-context reasons (file-context-resolution.spec, Surface).
const (
	ReasonFile      ContextReason = "file"
	ReasonKind      ContextReason = "kind"
	ReasonDirectory ContextReason = "directory"
	ReasonGeneral   ContextReason = "general"
)

// reasonRank orders matched rows by how directly the reason ties a document to
// the file.
var reasonRank = map[ContextReason]int{ReasonFile: 0, ReasonKind: 1, ReasonDirectory: 2, ReasonGeneral: 3}

const (
	// MaxContextMatched caps the matched rows: five documents with their titles
	// fit the hook budget beside the general rows.
	MaxContextMatched = 5
	// MaxContextGeneral caps the general rows. A field corpus held 15 pathless
	// rules, so the remainder line is a real case, not a theory.
	MaxContextGeneral = 10
	// maxAlignmentTokens bounds how far up the directory chain to look.
	maxAlignmentTokens = 5
	// maxAlignmentRunes caps the hook message inside the per-handler hook
	// context limits (Codex: 2 500 tokens). Counted in runes, not bytes: a byte
	// cap can split a multi-byte character and leave the payload invalid.
	maxAlignmentRunes = 2048
)

// Errors the file-context result reports for a path it cannot serve.
var (
	ErrOutsideProject  = errors.New("path is outside the project")
	ErrArchcoreDocPath = errors.New("path is an .archcore document, not a source file")
)

// alignmentTypePriority ranks document types by how much they constrain an edit.
// A type absent from this map is not injected at all — a plan or an idea is
// context for a discussion, not a constraint on a line of code. A doc ranks
// last: it explains, it does not oblige, but it is often the one document that
// names the file.
var alignmentTypePriority = map[templates.DocumentType]int{
	templates.TypeRule:     7,
	templates.TypeCPAT:     6,
	templates.TypeADR:      5,
	templates.TypeSpec:     4,
	templates.TypeScenario: 3,
	templates.TypeGuide:    2,
	templates.TypeDoc:      1,
}

// alignmentTypes is the accept-set the scan filters on, derived from the ranking
// so the allowlist has exactly one definition.
var alignmentTypes = func() map[templates.DocumentType]bool {
	set := make(map[templates.DocumentType]bool, len(alignmentTypePriority))
	for t := range alignmentTypePriority {
		set[t] = true
	}
	return set
}()

// genericFileStems are base names too common to identify one file: a document
// naming "page.tsx" is not about the page being edited.
// ponytail: fixed list; a per-project setting if a corpus needs another stem.
var genericFileStems = map[string]bool{
	"index": true, "page": true, "layout": true, "route": true, "loading": true, "error": true,
	"not-found": true, "template": true, "default": true, "main": true, "mod": true, "types": true,
	"utils": true, "helpers": true, "constants": true, "config": true, "styles": true, "test": true,
	"setup": true, "readme": true, "init": true, "__init__": true,
}

// scopedRulesHeading opens the rules part of the hint of one file.
const scopedRulesHeading = "Rules that apply to this file:\n"

// ContextRow is one document that constrains an edit to a file.
type ContextRow struct {
	Doc    docs.Document
	Reason ContextReason
	// depth orders rows of one reason: the matched directory length, or 2 for a
	// full-path file match and 1 for a file-name match.
	depth int
	hits  int
}

// FileContext is the ordered, uncapped file-context result. Callers cut it with
// MaxContextMatched and MaxContextGeneral after their own filters.
type FileContext struct {
	Rel     string
	Matched []ContextRow
	General []ContextRow
	// Scanned counts the ranked-type documents read per source id.
	Scanned map[string]int
}

// ResolveFileContext returns the documents that constrain an edit to filePath.
// It returns ErrOutsideProject or ErrArchcoreDocPath for a path it cannot serve.
func ResolveFileContext(baseDir, filePath string) (FileContext, error) {
	rel, ok := docs.RelativeToBase(baseDir, filePath)
	if !ok || rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) {
		return FileContext{}, ErrOutsideProject
	}
	if rel == ".archcore" || strings.HasPrefix(rel, ".archcore/") {
		return FileContext{}, ErrArchcoreDocPath
	}
	fc := FileContext{Rel: rel, Scanned: make(map[string]int)}
	if !config.DirExists(baseDir) {
		return fc, nil
	}

	var tokens []string
	if underSourceRoot(baseDir, rel) {
		tokens = derivePathTokens(rel)
	}
	base := path.Base(rel)
	generic := genericFileStems[strings.ToLower(strings.TrimSuffix(base, path.Ext(base)))]
	shared := !generic && baseNameShared(baseDir, rel)
	kind := compoundExtension(base)

	for _, doc := range scanAlignmentCorpus(baseDir) {
		fc.Scanned[doc.SourceID]++
		if !doc.InAgentContext() {
			continue
		}
		nameHits := 0
		if !generic {
			nameHits = countStandalone(doc.Content, base)
		}
		kindHits := 0
		if kind != "" && isRule(doc) {
			kindHits = countStandalone(doc.Content, kind)
		}
		switch pathHits := countPathMentions(doc.Content, rel); {
		case pathHits > 0:
			fc.Matched = append(fc.Matched, ContextRow{Doc: doc, Reason: ReasonFile, depth: 2, hits: pathHits})
		case !shared && nameHits > 0:
			fc.Matched = append(fc.Matched, ContextRow{Doc: doc, Reason: ReasonFile, depth: 1, hits: nameHits})
		case shared && doc.Status == templates.StatusAccepted && isRule(doc) && nameHits > 0:
			fc.Matched = append(fc.Matched, ContextRow{Doc: doc, Reason: ReasonKind, depth: 1, hits: nameHits})
		case kindHits > 0:
			fc.Matched = append(fc.Matched, ContextRow{Doc: doc, Reason: ReasonKind, depth: 1, hits: kindHits})
		default:
			if reason, depth := ruleScope(doc, rel); depth > 0 {
				fc.General = append(fc.General, ContextRow{Doc: doc, Reason: reason, depth: depth})
			} else if token, hits := firstMatchingToken(doc.Content, tokens); hits > 0 {
				fc.Matched = append(fc.Matched, ContextRow{Doc: doc, Reason: ReasonDirectory, depth: len(token), hits: hits})
			} else if isGeneralDocument(baseDir, doc) {
				fc.General = append(fc.General, ContextRow{Doc: doc, Reason: ReasonGeneral})
			}
		}
	}

	slices.SortStableFunc(fc.Matched, compareMatched)
	slices.SortStableFunc(fc.General, func(a, b ContextRow) int {
		// A rule whose scope covers the file leads the pathless ones, the narrowest
		// scope first — file-context-resolution.spec §21.
		if c := cmp.Compare(b.depth, a.depth); c != 0 {
			return c
		}
		if c := compareStatus(a.Doc, b.Doc); c != 0 {
			return c
		}
		if c := cmp.Compare(alignmentTypePriority[b.Doc.Type], alignmentTypePriority[a.Doc.Type]); c != 0 {
			return c
		}
		// A local rule overrides a global one on its topic, so a path tie-break
		// that sorts "../global/" first must not hide it — file-context-resolution.spec §17.
		if aLocal, bLocal := a.Doc.IsLocal(), b.Doc.IsLocal(); aLocal != bLocal {
			if aLocal {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Doc.Path, b.Doc.Path)
	})
	return fc, nil
}

// baseNameShared reports whether another tracked file carries the base name of
// rel; a document naming that name may be about either file —
// bare-file-name-matches-only-when-unique.adr. At the project root the bare name
// is the full path, so no query is needed. Advisory read: when git cannot list
// the files, only the generic stems decide — file-context-resolution.spec failure 5.
func baseNameShared(baseDir, rel string) bool {
	if !strings.Contains(rel, "/") {
		return false
	}
	shared, err := git.BaseNameShared(context.Background(), baseDir, rel)
	return err == nil && shared
}

// compareMatched orders matched rows: file before directory, deeper first,
// accepted before draft, stronger type, more mentions, and the path last.
func compareMatched(a, b ContextRow) int {
	if c := cmp.Compare(reasonRank[a.Reason], reasonRank[b.Reason]); c != 0 {
		return c
	}
	if c := cmp.Compare(b.depth, a.depth); c != 0 {
		return c
	}
	if c := compareStatus(a.Doc, b.Doc); c != 0 {
		return c
	}
	if c := cmp.Compare(alignmentTypePriority[b.Doc.Type], alignmentTypePriority[a.Doc.Type]); c != 0 {
		return c
	}
	if c := cmp.Compare(b.hits, a.hits); c != 0 {
		return c
	}
	return strings.Compare(a.Doc.Path, b.Doc.Path)
}

func compareStatus(a, b docs.Document) int {
	aAcc, bAcc := a.Status == templates.StatusAccepted, b.Status == templates.StatusAccepted
	switch {
	case aAcc == bAcc:
		return 0
	case aAcc:
		return -1
	default:
		return 1
	}
}

// scanAlignmentCorpus reads the ranked types. A broken global must not blank
// the advisory — it degrades to local only, the same trade the session recap
// makes; a failing local scan yields nothing, because an advisory never blocks.
func scanAlignmentCorpus(baseDir string) []docs.Document {
	corpus, err := docs.ScanTypes(baseDir, alignmentTypes)
	if err != nil {
		corpus, _ = docs.ScanLocalTypes(baseDir, alignmentTypes)
	}
	return corpus
}

// firstMatchingToken returns the longest directory token the content names. A
// path through the file's own directory names it; a higher directory counts only
// when named as itself, because a path through "features/" names a sibling
// feature, not this one — file-context-resolution.spec §22.
func firstMatchingToken(content string, tokens []string) (string, int) {
	for i, token := range tokens {
		hits := countDirectoryMentions(content, token)
		if i == 0 {
			hits = countPathMentions(content, token)
		}
		if hits > 0 {
			return token, hits
		}
	}
	return "", 0
}

// globRefRe finds glob-shaped path references such as `Apps/Notes/**/*.swift`.
var globRefRe = regexp.MustCompile(`[\w./-]*\*[\w./*-]*`)

// ruleScope reports how a rule or cpat declares a scope that covers
// rel: a glob that matches it (reason kind), or one of its directories named as
// itself (reason directory). depth is the length of the covering pattern, 0 when
// none covers rel. Source roots do not gate it: the rule's own scope is the
// claim — file-context-resolution.spec §21.
func ruleScope(doc docs.Document, rel string) (ContextReason, int) {
	if !isRule(doc) {
		return "", 0
	}
	reason, depth := ContextReason(""), 0
	for _, glob := range globRefRe.FindAllString(doc.Content, -1) {
		if strings.Contains(glob, "/") && len(glob) > depth && globMatches(glob, rel) {
			reason, depth = ReasonKind, len(glob)
		}
	}
	if depth > 0 {
		return reason, depth
	}
	for dir := path.Dir(rel); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if countDirectoryMentions(doc.Content, dir+"/") > 0 {
			return ReasonDirectory, len(dir) + 1
		}
	}
	return "", 0
}

// globMatches reports whether a slash glob matches rel: "*" stays inside one
// segment, "**" spans any number of them.
func globMatches(glob, rel string) bool {
	re := globRegexp(glob)
	return re != nil && re.MatchString(rel)
}

// globRegexp compiles a slash glob, or returns nil for one that does not compile.
func globRegexp(glob string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(glob); {
		switch {
		case strings.HasPrefix(glob[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 3
		case strings.HasPrefix(glob[i:], "**"):
			b.WriteString(".*")
			i += 2
		case glob[i] == '*':
			b.WriteString("[^/]*")
			i++
		default:
			b.WriteString(regexp.QuoteMeta(glob[i : i+1]))
			i++
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil
	}
	return re
}

// countDirectoryMentions counts the places content names dir itself — "src/api/",
// or "src/api" followed by no path character — rather than a path or a glob
// through it; ruleScope matches globs. A one-segment name needs its slash:
// "Server" alone is a word.
func countDirectoryMentions(content, dir string) int {
	itself := func(end int) bool {
		return end == len(content) || !isFileNameByte(content[end]) && content[end] != '.' && content[end] != '*'
	}
	n := countBounded(content, dir, func(at int) bool { return pathStartOK(content, at) })
	n -= countBounded(content, dir, func(at int) bool { return pathStartOK(content, at) && !itself(at+len(dir)) })
	bare := strings.TrimSuffix(dir, "/")
	if strings.Contains(bare, "/") {
		n += countBounded(content, bare, func(at int) bool {
			return pathStartOK(content, at) && (at+len(bare) == len(content) || content[at+len(bare)] != '/' && content[at+len(bare)] != '.' && content[at+len(bare)] != '*')
		})
	}
	return n
}

// isGeneralDocument reports whether doc is a rule, a cpat, or an accepted adr
// that names no path of this project (pathless-rules-are-general.adr). The
// general-row cap drops a draft first, then an adr before a rule. A reference
// such as `@testing-library/react` is a package, not a path here, so it does not
// scope the document.
func isGeneralDocument(baseDir string, doc docs.Document) bool {
	if !isRule(doc) && (doc.Status != templates.StatusAccepted || doc.Type != templates.TypeADR) {
		return false
	}
	for _, ref := range docs.FilterBareMentions(docs.ExtractPathRefs(doc.Content)) {
		p := strings.TrimSuffix(strings.TrimPrefix(ref.Raw, "@"), ".")
		if p == "" || p == ".archcore" || strings.HasPrefix(p, ".archcore/") {
			continue
		}
		// Advisory read: a stat failure means "not a path here", never a refusal.
		if _, err := os.Stat(filepath.Join(baseDir, filepath.FromSlash(p))); err == nil {
			return false
		}
	}
	return true
}

func isRule(doc docs.Document) bool {
	return doc.Type == templates.TypeRule || doc.Type == templates.TypeCPAT
}

// compoundExtension returns everything from the first dot of a base name with at
// least two dots — ".test.tsx" for "Foo.test.tsx" — and "" otherwise. A rule
// naming it governs every file of that kind.
func compoundExtension(base string) string {
	if strings.Count(base, ".") < 2 {
		return ""
	}
	return base[strings.Index(base, "."):]
}

// countStandalone counts occurrences of ext that no file-name character
// precedes. `*.test.tsx` names the kind; `Form.test.tsx` names one file, and a
// rule that lists its own test files is not a convention for every test. The
// same boundary keeps "document.go" from naming itself inside "create_document.go".
func countStandalone(content, ext string) int {
	return countBounded(content, ext, func(at int) bool {
		// A dot also ends the match: "mcp.json" inside ".mcp.json" names another file.
		return !isFileNameByte(content[at-1]) && content[at-1] != '.'
	})
}

// countPathMentions counts occurrences of a project-relative path that do not
// continue a longer path: "src/index.ts" inside "packages/web/src/index.ts"
// names another file. A leading "./" still names the project path.
func countPathMentions(content, rel string) int {
	return countBounded(content, rel, func(at int) bool { return pathStartOK(content, at) })
}

// pathStartOK reports whether a path may start at offset at > 0 of content.
func pathStartOK(content string, at int) bool {
	if b := content[at-1]; b != '/' {
		return !isFileNameByte(b) && b != '.'
	}
	return at >= 2 && content[at-2] == '.' && (at == 2 || !isFileNameByte(content[at-3]) && content[at-3] != '.' && content[at-3] != '/')
}

// countBounded counts occurrences of needle that leftOK accepts at a non-zero
// offset and that no file-name byte follows, so "users.ts" skips "users.tsx".
// A directory needle ends in "/", so whatever follows it continues the path.
func countBounded(content, needle string, leftOK func(at int) bool) int {
	openEnd := strings.HasSuffix(needle, "/")
	n := 0
	for i := 0; ; {
		rel := strings.Index(content[i:], needle)
		if rel == -1 {
			return n
		}
		at := i + rel
		end := at + len(needle)
		if (at == 0 || leftOK(at)) && (openEnd || end == len(content) || !isFileNameByte(content[end])) {
			n++
		}
		i = end
	}
}

func isFileNameByte(b byte) bool {
	return b == '_' || b == '-' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// CodeAlignment returns the context to inject before a source edit, or an empty
// string when there is nothing useful to say.
func CodeAlignment(baseDir, filePath string) string {
	if os.Getenv("ARCHCORE_DISABLE_INJECTION") == "1" || filePath == "" {
		return ""
	}
	fc, err := ResolveFileContext(baseDir, filePath)
	if err != nil {
		return ""
	}
	return renderFileContext(fc, scopedRulesHeading, "Read these before editing "+fc.Rel+":")
}

// ChangedFileAlignment is CodeAlignment for a file a command already changed,
// so the edit cannot wait for the reader. The documents that name no path come
// back apart: under one file's header they read as that file's rules and buried
// the row that names it — file-context-resolution.spec §32.
func ChangedFileAlignment(baseDir, filePath string) (scoped, general string) {
	fc, err := ResolveFileContext(baseDir, filePath)
	if err != nil {
		return "", ""
	}
	first := slices.IndexFunc(fc.General, func(row ContextRow) bool { return row.Reason == ReasonGeneral })
	if first == -1 {
		first = len(fc.General)
	}
	pathless := FileContext{Rel: fc.Rel, General: fc.General[first:]}
	fc.General = fc.General[:first]
	return renderFileContext(fc, scopedRulesHeading, fc.Rel+" changed. Read these and check the change against them:"),
		renderFileContext(pathless, "", "These documents name no path. Check the change against each one that fits it:")
}

// renderFileContext writes the hook text. It drops rows from the tail — general
// rows first — until the text fits the rune budget, and states every remainder.
func renderFileContext(fc FileContext, rulesHeading, lead string) string {
	matched := min(len(fc.Matched), MaxContextMatched)
	general := min(len(fc.General), MaxContextGeneral)
	if matched+general == 0 {
		return ""
	}
	for {
		text := writeFileContext(fc, rulesHeading, lead, matched, general)
		if len([]rune(text)) <= maxAlignmentRunes || matched+general <= 1 {
			return truncateRunes(text, maxAlignmentRunes)
		}
		if general > 0 {
			general--
		} else {
			matched--
		}
	}
}

func writeFileContext(fc FileContext, rulesHeading, lead string, matched, general int) string {
	var b strings.Builder
	b.WriteString("[Archcore Context] " + lead + "\n")
	for _, row := range fc.Matched[:matched] {
		writeContextRow(&b, row)
	}
	if rest := len(fc.Matched) - matched; rest > 0 {
		fmt.Fprintf(&b, "  … and %d more — search_documents(path_ref=%q)\n", rest, fc.Rel)
	}
	if len(fc.General) > 0 {
		b.WriteString(rulesHeading)
	}
	for _, row := range fc.General[:general] {
		writeContextRow(&b, row)
	}
	if rest := len(fc.General) - general; rest > 0 {
		fmt.Fprintf(&b, "  … and %d more — %s\n", rest, MoreGeneralCall(fc.General[general:]))
	}
	return b.String()
}

// MoreGeneralCall names the call that lists the general rows a cap left out;
// it adds adr only when an omitted row is one, and drops the status filter when
// an omitted row is a draft.
func MoreGeneralCall(omitted []ContextRow) string {
	types, status := `"rule","cpat"`, `, status="accepted"`
	for _, row := range omitted {
		if row.Doc.Type == templates.TypeADR {
			types = `"rule","cpat","adr"`
		}
		if row.Doc.Status != templates.StatusAccepted {
			status = ""
		}
	}
	return "list_documents(types=[" + types + "]" + status + ")"
}

func writeContextRow(b *strings.Builder, row ContextRow) {
	fmt.Fprintf(b, "- %s: %s [%s]", row.Doc.Type, resolveAlignmentTitle(row.Doc), row.Doc.Path)
	if row.Doc.Status != templates.StatusAccepted {
		b.WriteString(" [draft]")
	}
	if row.Doc.SourceKind == docs.SourceKindGlobal {
		// A source rule binds the edit as a local one does, but it belongs to
		// another project: a change to it goes through that project, not this one.
		fmt.Fprintf(b, " [source:%s]", row.Doc.SourceID)
	}
	b.WriteByte('\n')
}

// underSourceRoot reports whether rel sits inside a configured source root. A
// root must be followed by a separator: a file literally named "src" is not
// source code inside "src/".
//
// A plain prefix test, because both sides are already in one coordinate space:
// rel is slash-separated and baseDir-relative, and config normalizes every
// declared root on load. Matching raw configured values here is what let "./src"
// and a Windows-separated "src\api" validate cleanly and then match nothing.
func underSourceRoot(baseDir, rel string) bool {
	for _, root := range resolveSourceRoots(baseDir) {
		if strings.HasPrefix(rel, root+"/") {
			return true
		}
	}
	return false
}

// resolveSourceRoots returns the configured roots, or the defaults. A settings file
// that cannot be read falls back to the defaults rather than disabling the
// feature: an advisory must not go silent because of a config typo.
func resolveSourceRoots(baseDir string) []string {
	settings, err := config.Load(baseDir)
	if err != nil || settings.CodeAlignment == nil || len(settings.CodeAlignment.SourceRoots) == 0 {
		return DefaultSourceRoots
	}
	return settings.CodeAlignment.SourceRoots
}

// derivePathTokens returns the directory chain of rel, longest first: for
// "src/api/handlers/users.ts" that is "src/api/handlers/", "src/api/", "src/".
// Longest first is what makes a document about the exact package outrank one
// about the whole tree.
func derivePathTokens(rel string) []string {
	var tokens []string
	dir := path.Dir(rel)
	for dir != "." && dir != "/" && dir != "" && len(tokens) < maxAlignmentTokens {
		tokens = append(tokens, dir+"/")
		parent := path.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	return tokens
}

// resolveAlignmentTitle returns the document title, falling back to a readable form of
// its slug so a document missing frontmatter still names itself.
func resolveAlignmentTitle(doc docs.Document) string {
	if doc.Title != "" {
		return doc.Title
	}
	return strings.ReplaceAll(doc.Slug, "-", " ")
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}
