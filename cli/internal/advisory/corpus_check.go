package advisory

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"archcore-cli/internal/docs"
	"archcore-cli/internal/git"
	"archcore-cli/templates"
)

// The corpus check is the mechanical half of a review (corpus-check.spec): every
// claim a document makes that a lookup can settle, settled once, so the model
// spends its turns on the claims only judgment can settle.

// CheckKind names one class of corpus-check finding. It reaches the CLI output.
type CheckKind string

// Corpus-check finding kinds (corpus-check.spec, Surface).
const (
	CheckUnresolvedPath    CheckKind = "unresolved_path"
	CheckLineAnchor        CheckKind = "line_anchor"
	CheckMissingIdentifier CheckKind = "missing_identifier"
	CheckMissingString     CheckKind = "missing_string"
	CheckDraftCitedByCode  CheckKind = "draft_cited_by_code"
	CheckDanglingCodeCite  CheckKind = "dangling_code_citation"
	CheckDuplicateText     CheckKind = "duplicate_text"
	CheckRestatedCode      CheckKind = "restated_code"
	CheckMachinePath       CheckKind = "machine_path"
	CheckFinishedPlan      CheckKind = "finished_plan"
	CheckOversize          CheckKind = "oversize"
	CheckJournal           CheckKind = "journal"
)

// MaxFindingsPerKind bounds the findings of one kind in the output, so a corpus
// with one systemic defect does not crowd the other kinds out of the reviewer's
// context; Omitted reports the rest.
const MaxFindingsPerKind = 40

// maxLineRunes bounds the cited line or sample a finding carries: one sentence
// of context per finding in the reviewer's context, not a paragraph.
const maxLineRunes = 200

// Thresholds that separate a claim from noise; none bounds output.
const (
	minDuplicateShingles   = 3
	shingleWords           = 8
	boilerplateShingleDocs = 4
	minRestatedBlockLines  = 3
	minRestatedLineLength  = 16
	minIdentifierLength    = 5
)

// CheckFinding is one settled claim. Fields a kind does not use stay empty.
type CheckFinding struct {
	Kind CheckKind `json:"kind"`
	Doc  string    `json:"doc,omitempty"`
	// Other is the second document of a duplicate_text pair.
	Other string `json:"other,omitempty"`
	// Subject is the path, identifier, string, or citation the finding is about.
	Subject string `json:"subject,omitempty"`
	// Evidence is a commit, a moved-to path, a code file, or a sample of text.
	Evidence string `json:"evidence,omitempty"`
	Count    int    `json:"count,omitempty"`
	// Historical marks a finding on a line that itself says the thing is gone.
	Historical bool `json:"historical,omitempty"`
	// Status is the status of Doc; an accepted document binds, so it leads.
	Status string `json:"status,omitempty"`
	// Normative marks a subject cited on a line with a BCP 14 keyword.
	Normative bool `json:"normative,omitempty"`
	// Line is the cited line, trimmed and cut to maxLineRunes, so the reviewer
	// decides the claim without opening the document.
	Line string `json:"line,omitempty"`
	// New marks a finding the branch added over its merge base.
	New bool `json:"new,omitempty"`
	// Owner is the document of a duplicate_text pair that keeps the text, by
	// type; empty when the types do not decide it.
	Owner string `json:"owner,omitempty"`
	// landed marks a finished_plan that rests on the corpus holding the targets
	// of the plan's Declared Delta; it is reported only when the merge base
	// reported it too for the same plan bytes, so it is never new.
	landed bool
	// plan holds the plan content of a landed finding.
	plan string
}

// CorpusCheck is the bounded result: findings per kind, capped, with totals.
type CorpusCheck struct {
	Documents int                  `json:"documents"`
	Totals    map[CheckKind]int    `json:"totals"`
	Findings  []CheckFinding       `json:"findings"`
	Omitted   map[CheckKind]int    `json:"omitted,omitempty"`
	Skipped   map[CheckKind]string `json:"skipped,omitempty"`
	// NewTotals counts the new findings of each kind before the cap.
	NewTotals map[CheckKind]int `json:"new_totals"`
	Base      CorpusBase        `json:"base"`
	// Blocking counts, before the cap, the findings that fail the gate.
	Blocking map[CheckKind]int `json:"-"`
	// Incomplete names the blocking kinds the gate could not run, with the reason.
	Incomplete map[CheckKind]string `json:"-"`
}

var (
	// A path segment may hold parentheses: a route group such as app/(shop)/page.tsx.
	// machineTokenRe finds the three places a document cites a path: backticks,
	// an @ reference, and a Markdown link target.
	machineTokenRe = regexp.MustCompile("`([^`\n]+)`|(?:^|[\\s(])@([^\\s`]+)|\\]\\(<?([^)>\\s]+)")
	// machinePathRe matches a path that exists on one machine only.
	machinePathRe = regexp.MustCompile(`^(?:/Users/[^/]+/|/home/[^/]+/|/var/folders/|/private/var/folders/|/tmp/|/private/tmp/|[A-Za-z]:\\Users\\)[^/\\]`)
	globTokenRe   = regexp.MustCompile("`([A-Za-z0-9_.][A-Za-z0-9_./()*-]*\\*[A-Za-z0-9_./()*-]*)`|@([A-Za-z0-9_.][A-Za-z0-9_./()*-]*\\*[A-Za-z0-9_./()*-]*)")
	refTokenRe    = regexp.MustCompile("@[A-Za-z0-9_.][A-Za-z0-9_./()-]*|`[A-Za-z0-9_.][A-Za-z0-9_./()-]*`")
	backtickRe    = regexp.MustCompile("`([^`\n]+)`")
	identifierRe  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\(\))?$`)
	guillemetRe   = regexp.MustCompile(`«([^«»\n]{2,60})»`)
	// codeCiteRe needs a hyphen in the slug: "data.plan" in code is a field access.
	codeCiteRe    = `[a-z0-9]+(?:-[a-z0-9]+)+\.(` + strings.Join(docTypeNames(), "|") + `)\b`
	docSuffixRe   = regexp.MustCompile(`\.(` + strings.Join(docTypeNames(), "|") + `)(\.md)?$`)
	normativeRe   = regexp.MustCompile(`\b(MUST|SHALL|SHOULD|MAY)\b`)
	prohibitionRe = regexp.MustCompile(`\b(MUST|SHALL|SHOULD) NOT\b`)
	// placeholderRe matches a template name such as XxxError, not a real one.
	placeholderRe  = regexp.MustCompile(`(?i)xxx`)
	historicalRe   = regexp.MustCompile(`(?i)removed|deleted|no longer|replaced|renamed|was |удал|снят|больше нет|заменён|заменен|переименован|раньше|бывш`)
	planHeadingRe  = regexp.MustCompile(`^##\s+(.+?)\s*$`)
	taskCheckboxRe = regexp.MustCompile(`^\s*(?:[-*]|[0-9]+\.)\s+\[([ xX])\]`)
	// deltaTargetRe reads the document a Declared Delta line creates or adds to.
	deltaTargetRe = regexp.MustCompile(`^\s*[-*]\s+(?:creates?|adds?):\s*(.*)$`)
	// deltaQuotedRe reads one backticked target, and the list separator after it.
	deltaQuotedRe  = regexp.MustCompile("^`([^`\\s]+)`\\s*(?:[,;]\\s*)?")
	wordRe         = regexp.MustCompile(`[\p{L}\p{N}_]+`)
	packageMarkers = []string{"package.json", "go.mod", "Cargo.toml", "pyproject.toml"}
)

func docTypeNames() []string {
	names := templates.ValidTypes()
	slices.SortFunc(names, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	return names
}

// claimTypes are the types whose statements claim present state; an idea or a
// plan names things that do not exist yet by design.
var claimTypes = map[templates.DocumentType]bool{
	templates.TypeRule: true, templates.TypeCPAT: true, templates.TypeADR: true, templates.TypeSpec: true,
	templates.TypeDoc: true, templates.TypeGuide: true, templates.TypeScenario: true,
}

// CheckCorpusFor runs every corpus check over the local documents under baseDir
// that scope admits, an empty scope admitting every document, and marks the
// findings the branch added over its merge base (corpus-check.spec).
func CheckCorpusFor(ctx context.Context, baseDir string, scope []string) (CorpusCheck, error) {
	// Advisory read for the report: without the tracked-file list, each kind
	// that needs it is reported as skipped with the reason, and the other kinds
	// still run. Guard for the gate: inside a repository a skipped blocking kind
	// leaves the gate incomplete (fail-open-or-fail-closed-reads.rule, clause 6).
	tracked, trackedErr := git.TrackedFiles(ctx, baseDir)
	c := &checkRun{ctx: ctx, base: baseDir}
	if err := c.run(scope, tracked, trackedErr); err != nil {
		return CorpusCheck{}, err
	}
	if trackedErr != nil && git.InRepository(baseDir) {
		c.out.Incomplete = map[CheckKind]string{CheckUnresolvedPath: trackedErr.Error()}
	}
	c.compare(scope, tracked)
	return c.finish(), nil
}

func (c *checkRun) run(scope, tracked []string, trackedErr error) error {
	corpus, err := docs.ScanLocal(c.base, true)
	if err != nil {
		return err
	}
	all := make(map[string]docs.Document)
	c.status = make(map[string]string)
	c.types = make(map[string]templates.DocumentType)
	c.raw = make(map[string]string)
	var live []docs.Document
	for _, d := range corpus {
		all[d.Slug+"."+string(d.Type)] = d
		c.status[d.Path] = string(d.Status)
		c.types[d.Path] = d.Type
		c.raw[d.Path] = d.Content
		if d.Status != templates.StatusRejected && inCheckScope(d.Path, scope) {
			d.Content = stripFrontmatter(d.Content)
			live = append(live, d)
		}
	}
	slices.SortFunc(live, func(a, b docs.Document) int { return cmp.Compare(a.Path, b.Path) })
	c.out = CorpusCheck{Documents: len(live), Totals: map[CheckKind]int{}}

	prose := make(map[string][]string, len(live))
	for _, d := range live {
		prose[d.Path] = proseLines(d.Content)
	}
	c.references(live, tracked)
	c.duplicates(live, prose)
	c.machinePaths(live)
	c.oversize(live)
	c.journals(live)
	c.finishedPlans(live, all)
	if trackedErr != nil {
		for _, k := range []CheckKind{CheckUnresolvedPath, CheckMissingIdentifier, CheckMissingString, CheckDraftCitedByCode, CheckDanglingCodeCite, CheckRestatedCode} {
			c.skip(k, trackedErr.Error())
		}
		return nil
	}
	ids, texts, blocks := collectIdentifiers(live, prose), collectStrings(live, prose), collectBlocks(live)
	var substrings []string
	for t := range texts {
		substrings = append(substrings, t)
	}
	for _, b := range blocks {
		substrings = append(substrings, b.lines...)
	}
	scan := scanCode(c.base, tracked, ids, substrings)
	c.reportMissing(CheckMissingIdentifier, ids, scan.identifiers)
	c.reportMissing(CheckMissingString, texts, scan.substrings)
	c.codeCitations(all, scope, scan.citations, scan.looseCitations)
	c.restatedCode(blocks, scan.substrings)
	return nil
}

type checkRun struct {
	// raw holds each document's file bytes by path, frontmatter included.
	raw  map[string]string
	ctx  context.Context
	base string
	// head is the working tree when base is an exported merge-base tree, and
	// empty on the head run itself.
	head string
	// links maps each symbolic link of an exported base tree to its target, and
	// gitlinks names its submodules.
	links    map[string]string
	gitlinks []string
	status   map[string]string
	types    map[string]templates.DocumentType
	out      CorpusCheck
}

func (c *checkRun) add(f CheckFinding) {
	f.Status = c.status[f.Doc]
	c.out.Totals[f.Kind]++
	c.out.Findings = append(c.out.Findings, f)
}

func (c *checkRun) skip(kind CheckKind, why string) {
	if c.out.Skipped == nil {
		c.out.Skipped = map[CheckKind]string{}
	}
	c.out.Skipped[kind] = why
}

// priority orders findings for a reader who stops early: what fails the gate,
// then what else the branch added, before what it inherited, a live claim before
// history, an accepted document before a draft, a normative line before prose.
func priority(f CheckFinding, blocking bool) int {
	p := 0
	if !f.New {
		p += 16
	}
	if !blocking {
		p += 8
	}
	if f.Historical {
		p += 4
	}
	if f.Status != string(templates.StatusAccepted) {
		p += 2
	}
	if !f.Normative {
		p++
	}
	return p
}

// finish orders the findings by priority, keeping the order of each check
// within one priority, and caps each kind.
func (c *checkRun) finish() CorpusCheck {
	rank := func(f CheckFinding) int { return priority(f, f.New && blocks(f, c.types[f.Doc])) }
	slices.SortStableFunc(c.out.Findings, func(a, b CheckFinding) int { return cmp.Compare(rank(a), rank(b)) })
	kept := make(map[CheckKind]int)
	var out []CheckFinding
	for _, f := range c.out.Findings {
		if kept[f.Kind] < MaxFindingsPerKind {
			kept[f.Kind]++
			out = append(out, f)
		}
	}
	for kind, total := range c.out.Totals {
		if total > kept[kind] {
			if c.out.Omitted == nil {
				c.out.Omitted = map[CheckKind]int{}
			}
			c.out.Omitted[kind] = total - kept[kind]
		}
	}
	c.out.Findings = out
	if c.out.Findings == nil {
		c.out.Findings = []CheckFinding{}
	}
	return c.out
}

func inCheckScope(docPath string, scope []string) bool {
	if len(scope) == 0 {
		return true
	}
	for _, s := range scope {
		s = strings.TrimPrefix(strings.TrimPrefix(s, "./"), ".archcore/")
		if strings.HasPrefix(strings.TrimPrefix(docPath, ".archcore/"), s) {
			return true
		}
	}
	return false
}

func stripFrontmatter(content string) string {
	if rest, ok := strings.CutPrefix(content, "---\n"); ok {
		if _, body, found := strings.Cut(rest, "\n---"); found {
			return body
		}
	}
	return content
}

// references reports cited paths that resolve under no project or package root,
// and documents that cite line anchors (precision Rule 9). A path whose first
// segment exists under no root is a fragment of the prose around it, not a
// project path, and is skipped.
func (c *checkRun) references(live []docs.Document, tracked []string) {
	roots := []string{"."}
	for _, f := range tracked {
		if slices.Contains(packageMarkers, path.Base(f)) && strings.Contains(f, "/") {
			roots = append(roots, path.Dir(f))
		}
	}
	slices.Sort(roots)
	roots = slices.Compact(roots)
	exists := func(rel string) bool {
		_, err := os.Stat(filepath.Join(c.base, filepath.FromSlash(rel)))
		return err == nil
	}
	// The base export holds only the files the check reads; the tracked list
	// answers for the rest, as os.Stat would answer in the working tree.
	if c.head != "" {
		exists = newTreeLookup(tracked, c.links, c.gitlinks, c.head).exists
	}
	// An untracked or ignored directory is absent from an exported tree; without
	// the working tree as a second anchor, an old claim under it reads as new.
	anchors := func(rel string) bool {
		if exists(rel) || c.head == "" {
			return exists(rel)
		}
		_, err := os.Stat(filepath.Join(c.head, filepath.FromSlash(rel)))
		return err == nil
	}
	var unresolved []int
	for _, d := range live {
		if lines := lineAnchorRe.FindAllString(d.Content, -1); len(lines) > 0 {
			c.add(CheckFinding{Kind: CheckLineAnchor, Doc: d.Path, Count: len(lines), Subject: lines[0]})
		}
		if tracked == nil {
			continue
		}
		c.unmatchedGlobs(d, roots, tracked, anchors)
		seen := map[string]bool{}
		for _, tok := range refTokenRe.FindAllString(d.Content, -1) {
			p, ok := citedPath(tok)
			if !ok || seen[p] {
				continue
			}
			seen[p] = true
			first, _, _ := strings.Cut(p, "/")
			anchored, found := false, false
			for _, r := range roots {
				anchored = anchored || anchors(path.Join(r, first))
				if exists(path.Join(r, p)) {
					found = true
					break
				}
			}
			if found || !anchored {
				continue
			}
			line := lineNaming(d.Content, p)
			unresolved = append(unresolved, len(c.out.Findings))
			c.add(CheckFinding{Kind: CheckUnresolvedPath, Doc: d.Path, Subject: p, Evidence: "never-tracked", Normative: normativeMention(d.Content, p), Historical: historicalRe.MatchString(line), Line: clip(line)})
		}
	}
	c.pathEvidence(unresolved)
}

// pathEvidence sets the evidence of the unresolved_path findings at the given
// indexes: the last commit that touched each path, and where it moved the path.
// git.PathHistory owns the git calls, one per path; a path it could not
// answer keeps never-tracked, the fail-open reading. The base run needs
// identities only, and its tree is no repository.
func (c *checkRun) pathEvidence(indexes []int) {
	if c.head != "" || len(indexes) == 0 {
		return
	}
	paths := make([]string, 0, len(indexes))
	for _, i := range indexes {
		paths = append(paths, c.out.Findings[i].Subject)
	}
	slices.Sort(paths)
	history, _ := git.PathHistory(c.ctx, c.base, slices.Compact(paths))
	for _, i := range indexes {
		f := &c.out.Findings[i]
		move := history[strings.TrimSuffix(f.Subject, "/")]
		if move.Commit == "" {
			continue
		}
		f.Evidence = move.Commit[:min(len(move.Commit), 10)]
		if move.RenameUnknown {
			f.Evidence += " rename unknown"
		}
		if move.MovedTo != "" {
			if strings.HasSuffix(f.Subject, "/") && !strings.HasSuffix(move.MovedTo, "/") {
				move.MovedTo += "/"
			}
			f.Evidence += " moved to " + move.MovedTo
		}
	}
}

// machinePaths reports cited paths that name one machine's home, temp, or drive.
func (c *checkRun) machinePaths(live []docs.Document) {
	for _, d := range live {
		seen := map[string]bool{}
		fence := ""
		for line := range strings.SplitSeq(d.Content, "\n") {
			if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
				run := t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
				switch {
				case fence == "":
					fence = run
				// A fence closes on a bare run of its character at least as long.
				case run == t && run[0] == fence[0] && len(run) >= len(fence):
					fence = ""
				}
				continue
			}
			if fence != "" {
				continue
			}
			for _, m := range machineTokenRe.FindAllStringSubmatch(line, -1) {
				fields := strings.Fields(m[1] + m[2] + m[3])
				if len(fields) == 0 {
					continue
				}
				p := strings.TrimRight(strings.TrimPrefix(fields[0], "@"), ".,;:)")
				if seen[p] || !machinePathRe.MatchString(p) || strings.Contains(fields[0], "...") ||
					strings.Contains(p, "…") || strings.ContainsAny(p, "<{$") {
					continue
				}
				seen[p] = true
				c.add(CheckFinding{Kind: CheckMachinePath, Doc: d.Path, Subject: p, Normative: normativeRe.MatchString(line), Line: clip(line)})
			}
		}
	}
}

// oversize reports a document whose body passes the cap of its type, by the
// predicate of the write-time size_cap warning (corpus-check.spec#35).
func (c *checkRun) oversize(live []docs.Document) {
	for _, d := range live {
		limit, capped := templates.MaxBodyLines[d.Type]
		if !capped {
			continue
		}
		_, body, _ := templates.SplitDocument([]byte(c.raw[d.Path]))
		if n := templates.BodyLines(body); n > limit {
			c.add(CheckFinding{Kind: CheckOversize, Doc: d.Path, Count: n, Evidence: fmt.Sprintf("cap %d", limit)})
		}
	}
}

// journals reports a document whose body records history: the write-time
// journal patterns, or two or more dated entries. A plan is a work order and is
// skipped. A spec without surface keeps the write-time findings of v0.15.13 —
// spec-surface-and-legacy-types.spec — so only its dated entries count
// (corpus-check.spec#36, #44).
func (c *checkRun) journals(live []docs.Document) {
	for _, d := range live {
		if d.Type == templates.TypePlan {
			continue
		}
		fm, body, _ := templates.SplitDocument([]byte(c.raw[d.Path]))
		lines := strings.Split(body, "\n")
		var hits []string
		if d.Type != templates.TypeSpec || fm.Surface() != "" {
			hits = journalHits(lines)
		}
		// One dated line is a record of when a decision was taken; a run of
		// them is a log that grows with every session.
		if entries := datedEntries(lines); len(entries) >= minDatedEntries {
			hits = append(hits, entries...)
		}
		if len(hits) > 0 {
			slices.SortStableFunc(hits, func(a, b string) int { return cmp.Compare(hitLine(a), hitLine(b)) })
			c.add(CheckFinding{Kind: CheckJournal, Doc: d.Path, Count: len(hits), Line: clip(hits[0])})
		}
	}
}

// minDatedEntries is the number of dated entries that makes a journal.
const minDatedEntries = 2

var (
	// datedOpenerRe matches a paragraph, heading, or list item that opens with
	// an event word and a date: "Updated on 2026-12-01", "## Changed 2026-12-01",
	// "Session of 2026-12-01". A bare "On <date>" opens a measurement as often as
	// a log entry and is not matched.
	datedOpenerRe = regexp.MustCompile(`(?i)^(?:#{1,6}\s+|[-*+]\s+|[0-9]+\.\s+)?[*_]*(?:session of|(?:amended|updated|changed|reopened|revised|reviewed|settled|added)(?: on)?|сессия от|(?:обновлено|изменено|дополнено|пересмотрено)(?: от)?)\s+[0-9]{4}-[0-9]{2}-[0-9]{2}\b`)
	// datedLabelRe matches a list item whose label carries "(<who>, <date>):",
	// the form corpus-check.spec Surface defines: "- Rule 5 (owner, 2026-11-05): ...".
	datedLabelRe = regexp.MustCompile(`^\s*[-*+]\s+[^()\n]{1,60}\([^(),\n]{1,40},\s*[0-9]{4}-[0-9]{2}-[0-9]{2}\):`)
)

// datedEntries returns the body lines, numbered from 1, that open a dated
// entry, outside code blocks.
func datedEntries(lines []string) []string {
	var hits []string
	fenced := fenceMask(lines)
	for i, line := range lines {
		if fenced[i] {
			continue
		}
		trimmed := strings.TrimSpace(line)
		opens := i == 0 || strings.TrimSpace(lines[i-1]) == "" || journalHeadingMarks.MatchString(lines[i-1]) ||
			journalHeadingMarks.MatchString(line) || listItemRe.MatchString(line)
		if opens && datedOpenerRe.MatchString(trimmed) || datedLabelRe.MatchString(line) {
			hits = append(hits, fmt.Sprintf("line %d: dated entry", i+1))
		}
	}
	return hits
}

var listItemRe = regexp.MustCompile(`^\s*(?:[-*+]|[0-9]+\.)\s`)

// hitLine reads the line number of a "line N: ..." hit.
func hitLine(hit string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(strings.SplitN(hit, ":", 2)[0], "line "))
	return n
}

// finishedPlans reports a draft plan that is finished. A proof-tracked plan is
// finished when it has no frontier phase. A legacy plan is finished when every
// checkbox of its Tasks is checked, or when the corpus holds every document its
// Declared Delta creates or adds; the second case is kept only when the merge
// base reported it too for the same plan bytes (dropUnlanded), so a branch that
// adds or revises a plan together with its documents is not reported
// (corpus-check.spec#24-25b).
func (c *checkRun) finishedPlans(live []docs.Document, all map[string]docs.Document) {
	for _, d := range live {
		if d.Type != templates.TypePlan || d.Status != templates.StatusDraft {
			continue
		}
		if progress, tracked := docs.ParsePlanProgress(d.Content); tracked {
			if progress.Phase == "" {
				c.add(CheckFinding{Kind: CheckFinishedPlan, Doc: d.Path})
			}
			continue
		}
		if allTasksChecked(d.Content) {
			c.add(CheckFinding{Kind: CheckFinishedPlan, Doc: d.Path})
		} else if deltaTargetsExist(d, all) {
			c.add(CheckFinding{Kind: CheckFinishedPlan, Doc: d.Path, landed: true, plan: c.raw[d.Path]})
		}
	}
}

// allTasksChecked reports whether the Tasks section holds a checkbox and no
// unchecked one. A checkbox inside a fence or outside Tasks is not a task.
func allTasksChecked(content string) bool {
	section, checked := "", 0
	lines := strings.Split(content, "\n")
	fenced := fenceMask(lines)
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if fenced[i] {
			continue
		}
		if m := planHeadingRe.FindStringSubmatch(line); m != nil {
			section = m[1]
			continue
		}
		if section != "Tasks" {
			continue
		}
		if m := taskCheckboxRe.FindStringSubmatch(line); m != nil {
			if m[1] == " " {
				return false
			}
			checked++
		}
	}
	return checked > 0
}

// deltaTargetsExist reports whether the plan's Declared Delta has at least one
// create or adds target and the corpus holds every one of them.
func deltaTargetsExist(plan docs.Document, all map[string]docs.Document) bool {
	section, targets := "", 0
	lines := strings.Split(plan.Content, "\n")
	fenced := fenceMask(lines)
	self := plan.Slug + "." + string(plan.Type)
	for i, line := range lines {
		if fenced[i] {
			continue
		}
		if m := planHeadingRe.FindStringSubmatch(line); m != nil {
			section = m[1]
			continue
		}
		if section != "Declared Delta" {
			continue
		}
		m := deltaTargetRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		// A bare name is a target too, and a comma or semicolon list names several;
		// a line with no readable target withholds completion.
		var named []string
		rest := strings.TrimSpace(m[1])
		if strings.HasPrefix(rest, "`") {
			// Every backticked target at the head of the line; prose after the list is not a target.
			for q := deltaQuotedRe.FindStringSubmatch(rest); q != nil; q = deltaQuotedRe.FindStringSubmatch(rest) {
				named = append(named, q[1])
				rest = rest[len(q[0]):]
			}
		} else {
			// A token continues the list only when the one before it ends in a comma or semicolon.
			for _, token := range strings.Fields(rest) {
				named = append(named, strings.FieldsFunc(strings.TrimRight(token, ".,;:"), func(r rune) bool { return r == ',' || r == ';' })...)
				if !strings.HasSuffix(token, ",") && !strings.HasSuffix(token, ";") {
					break
				}
			}
		}
		if len(named) == 0 {
			return false
		}
		for _, target := range named {
			if target == self {
				continue
			}
			if _, ok := all[target]; !ok {
				return false
			}
			targets++
		}
	}
	return targets > 0
}

// unmatchedGlobs reports cited slash globs that match no tracked file under any
// root, such as `locales/*.json` over a locales/<lang>/ layout. A glob whose
// first segment exists under no root is prose, as in references.
func (c *checkRun) unmatchedGlobs(d docs.Document, roots, tracked []string, exists func(string) bool) {
	seen := map[string]bool{}
	for _, m := range globTokenRe.FindAllStringSubmatch(d.Content, -1) {
		g := strings.TrimPrefix(m[1]+m[2], "./")
		first, _, _ := strings.Cut(g, "/")
		if seen[g] || !strings.Contains(g, "/") || strings.Contains(first, "*") || strings.HasPrefix(g, ".archcore/") {
			continue
		}
		seen[g] = true
		var res []*regexp.Regexp
		for _, r := range roots {
			if exists(path.Join(r, first)) {
				// A glob may name directories ("packages/*"); git tracks only files.
				res = append(res, globRegexp(path.Join(r, g)), globRegexp(path.Join(r, g)+"/**"))
			}
		}
		if len(res) == 0 || slices.Contains(res, nil) {
			continue
		}
		if !slices.ContainsFunc(tracked, func(f string) bool {
			return slices.ContainsFunc(res, func(re *regexp.Regexp) bool { return re.MatchString(f) })
		}) {
			c.add(CheckFinding{Kind: CheckUnresolvedPath, Doc: d.Path, Subject: g, Evidence: "glob-matches-nothing", Normative: normativeMention(d.Content, g), Line: clip(lineNaming(d.Content, g))})
		}
	}
}

// normativeMention reports whether a line of content that names subject carries
// a BCP 14 keyword.
func normativeMention(content, subject string) bool {
	for line := range strings.SplitSeq(content, "\n") {
		if strings.Contains(line, subject) && normativeRe.MatchString(line) {
			return true
		}
	}
	return false
}

// lineNaming returns the first line of content that names subject.
func lineNaming(content, subject string) string {
	for line := range strings.SplitSeq(content, "\n") {
		if strings.Contains(line, subject) {
			return line
		}
	}
	return ""
}

// clip trims a line and cuts it to maxLineRunes.
func clip(line string) string {
	line = strings.TrimSpace(line)
	if r := []rune(line); len(r) > maxLineRunes {
		return string(r[:maxLineRunes]) + "…"
	}
	return line
}

// citedPath returns the project path a reference token cites, or false for a
// token that is not one: elided, globbed, templated, absolute, a URL,
// document-relative, an Archcore document, or a name with no directory.
func citedPath(tok string) (string, bool) {
	p := strings.Trim(strings.TrimPrefix(tok, "@"), "`")
	if i := strings.IndexAny(p, ":#"); i >= 0 {
		p = p[:i]
	}
	p = strings.TrimRight(p, ".,;:)")
	switch {
	case !strings.Contains(p, "/"), strings.HasPrefix(p, "/"), strings.Contains(p, "..."),
		strings.ContainsAny(p, "*<{$"), strings.HasPrefix(p, "http"),
		strings.HasPrefix(p, "./"), strings.HasPrefix(p, "../"), strings.HasPrefix(p, ".archcore/"):
		return "", false
	}
	if docSuffixRe.MatchString(p) {
		return "", false
	}
	if !strings.HasSuffix(p, "/") && !strings.Contains(path.Base(p), ".") {
		return "", false
	}
	return p, true
}

// codeLike reports whether a backticked token names a code identifier rather
// than a word: two case humps, an underscore, or a call.
func codeLike(tok string) bool {
	if len(tok) < minIdentifierLength || !identifierRe.MatchString(tok) {
		return false
	}
	bare := strings.TrimSuffix(tok, "()")
	if strings.HasSuffix(tok, "()") || strings.Contains(bare, "_") {
		return true
	}
	humps := 0
	for i := 1; i < len(bare); i++ {
		if bare[i] >= 'A' && bare[i] <= 'Z' && bare[i-1] >= 'a' && bare[i-1] <= 'z' {
			humps++
		}
	}
	return humps >= 1
}

type citedToken struct {
	doc, line string
}

func (t citedToken) normative() bool { return normativeRe.MatchString(t.line) }

// collectIdentifiers returns the code identifiers that claim-type documents cite.
func collectIdentifiers(live []docs.Document, prose map[string][]string) map[string][]citedToken {
	cites := map[string][]citedToken{}
	for _, d := range live {
		if !claimTypes[d.Type] {
			continue
		}
		for _, line := range prose[d.Path] {
			for _, m := range backtickRe.FindAllStringSubmatch(line, -1) {
				if codeLike(m[1]) && !placeholderRe.MatchString(m[1]) {
					id := strings.TrimSuffix(m[1], "()")
					cites[id] = append(cites[id], citedToken{doc: d.Path, line: line})
				}
			}
		}
	}
	return cites
}

// proseLines returns the lines of content outside code blocks: a fenced
// example shows code, it claims nothing exists (corpus-check.spec#39).
func proseLines(content string) []string {
	lines := strings.Split(content, "\n")
	fenced := fenceMask(lines)
	prose := make([]string, 0, len(lines))
	for i, line := range lines {
		if !fenced[i] {
			prose = append(prose, line)
		}
	}
	return prose
}

// collectStrings returns the «quoted» interface text that specs, scenarios, and
// rules state.
func collectStrings(live []docs.Document, prose map[string][]string) map[string][]citedToken {
	cites := map[string][]citedToken{}
	for _, d := range live {
		// A rule quotes phrasing as often as interface text; a spec or a scenario
		// quotes what the screen shows.
		if d.Type != templates.TypeSpec && d.Type != templates.TypeScenario {
			continue
		}
		for _, line := range prose[d.Path] {
			for _, m := range guillemetRe.FindAllStringSubmatch(line, -1) {
				cites[m[1]] = append(cites[m[1]], citedToken{doc: d.Path, line: line})
			}
		}
	}
	return cites
}

func (c *checkRun) reportMissing(kind CheckKind, cites map[string][]citedToken, found map[string]bool) {
	type row struct {
		doc, subject, line    string
		historical, normative bool
	}
	var rows []row
	for subject, at := range cites {
		if found[subject] {
			continue
		}
		perDoc := map[string]int{}
		forbids := map[string]bool{}
		for _, t := range at {
			// A document that forbids an identifier anywhere does not claim it exists;
			// a forbidden action on a named screen still claims the screen.
			forbids[t.doc] = forbids[t.doc] || kind == CheckMissingIdentifier && prohibitionRe.MatchString(t.line)
		}
		for _, t := range at {
			if forbids[t.doc] || kind == CheckMissingString && forbiddenAfter(t.line, subject) {
				continue
			}
			if i, ok := perDoc[t.doc]; ok {
				// One live or normative line in the document is enough to make it a claim.
				if rows[i].historical && !historicalRe.MatchString(t.line) {
					rows[i].historical, rows[i].line = false, t.line
				}
				rows[i].normative = rows[i].normative || t.normative()
				continue
			}
			perDoc[t.doc] = len(rows)
			rows = append(rows, row{doc: t.doc, subject: subject, line: t.line, historical: historicalRe.MatchString(t.line), normative: t.normative()})
		}
	}
	// Live claims first: a historical line is history to cut, not drift to fix.
	slices.SortFunc(rows, func(a, b row) int {
		if a.historical != b.historical {
			if a.historical {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(a.doc, b.doc), cmp.Compare(a.subject, b.subject))
	})
	for _, r := range rows {
		c.add(CheckFinding{Kind: kind, Doc: r.doc, Subject: r.subject, Historical: r.historical, Normative: r.normative, Line: clip(r.line)})
	}
}

// forbiddenAfter reports whether subject is quoted only after a negated BCP 14
// keyword on line: "MUST NOT show a «+» button" forbids the button and claims
// nothing about it, while the screen named before the keyword is still claimed,
// even when the button carries the screen's name.
func forbiddenAfter(line, subject string) bool {
	loc := prohibitionRe.FindStringIndex(line)
	return loc != nil && strings.Index(line, "«"+subject+"»") >= loc[1]
}

// codeCitations reports draft documents that code cites as its contract, and
// citations of documents that do not exist (cite-the-governing-document-from-code.rule).
// The loose "<slug> <type>" form counts only for a document that exists.
func (c *checkRun) codeCitations(all map[string]docs.Document, scope []string, citedBy, loose map[string][]string) {
	for cite, files := range loose {
		if _, ok := all[cite]; ok {
			citedBy[cite] = append(citedBy[cite], files...)
		}
	}
	for _, cite := range slices.Sorted(maps.Keys(citedBy)) {
		files := slices.Compact(slices.Sorted(slices.Values(citedBy[cite])))
		d, ok := all[cite]
		switch {
		case !ok:
			c.add(CheckFinding{Kind: CheckDanglingCodeCite, Subject: cite, Evidence: files[0], Count: len(files)})
		case d.Status == templates.StatusDraft && inCheckScope(d.Path, scope):
			c.add(CheckFinding{Kind: CheckDraftCitedByCode, Doc: d.Path, Evidence: files[0], Count: len(files)})
		}
	}
}

// duplicates reports document pairs that share runs of eight words outside
// code blocks. A run that four or more documents share is template boilerplate
// and does not count. Count is the number of distinct shared passages: one
// copied paragraph of twenty words is one passage, not thirteen overlapping runs.
//
// A run is keyed by a 64-bit hash of its words, not by its text: the text of
// every run of every document was the peak of the check's memory. A hash
// collision merges two runs; at 2^64 it is not expected on any corpus.
func (c *checkRun) duplicates(live []docs.Document, prose map[string][]string) {
	ids := map[uint64]int32{}
	// first is the document and position a run first appears at; more lists
	// the other documents, up to boilerplateShingleDocs in total.
	var first [][2]int32
	more := map[int32][]int32{}
	words := make([][]string, len(live))
	positions := make([][]int32, len(live))
	for i, d := range live {
		words[i] = wordRe.FindAllString(strings.ToLower(strings.Join(prose[d.Path], "\n")), -1)
		for j := 0; j+shingleWords <= len(words[i]); j++ {
			key := hashRun(words[i][j : j+shingleWords])
			id, ok := ids[key]
			if !ok {
				id = int32(len(first))
				ids[key] = id
				first = append(first, [2]int32{int32(i), int32(j)})
			}
			positions[i] = append(positions[i], id)
			o := more[id]
			if ok && int(first[id][0]) != i && (len(o) == 0 || int(o[len(o)-1]) != i) && len(o) < boilerplateShingleDocs-1 {
				more[id] = append(o, int32(i))
			}
		}
	}
	clear(ids)
	owners := func(id int32) []int32 { return append([]int32{first[id][0]}, more[id]...) }
	text := func(id int32) string {
		at := first[id]
		return strings.Join(words[at[0]][at[1]:at[1]+shingleWords], " ")
	}
	type pair struct{ a, b int }
	shared := map[pair]int{}
	sample := map[pair]string{}
	for id, docsWith := range more {
		// more holds the documents after the first, so one entry is two documents.
		if len(docsWith)+1 >= boilerplateShingleDocs {
			continue
		}
		all := owners(id)
		s := text(id)
		for x := 0; x < len(all); x++ {
			for y := x + 1; y < len(all); y++ {
				p := pair{int(all[x]), int(all[y])}
				shared[p]++
				if sample[p] == "" || s < sample[p] {
					sample[p] = s
				}
			}
		}
	}
	// A passage is a stretch of runs that follow each other in both documents
	// (corpus-check.spec#42). Each side keys its passages by their run ids, so
	// a passage a side repeats counts once; the pair keeps the smaller side,
	// which makes the count the same in either filename order.
	counted := func(id int32) bool { n := len(more[id]); return n > 0 && n+1 < boilerplateShingleDocs }
	type step struct{ doc, prev, id int32 }
	follows := map[step]bool{}
	for i, runs := range positions {
		for j := 1; j < len(runs); j++ {
			if counted(runs[j-1]) && counted(runs[j]) {
				follows[step{int32(i), runs[j-1], runs[j]}] = true
			}
		}
	}
	type open struct {
		at  int
		key uint64
	}
	seen := map[pair]map[uint64]bool{}
	current := map[pair]open{}
	closePassage := func(side pair) {
		if o, ok := current[side]; ok {
			if seen[side] == nil {
				seen[side] = map[uint64]bool{}
			}
			seen[side][o.key] = true
		}
	}
	for i, runs := range positions {
		for j, id := range runs {
			if !counted(id) {
				continue
			}
			for _, other := range owners(id) {
				o := int(other)
				if o == i || shared[pair{min(i, o), max(i, o)}] < minDuplicateShingles {
					continue
				}
				side := pair{i, o}
				passage, ok := current[side]
				if !ok || passage.at != j-1 || !follows[step{other, runs[j-1], id}] {
					closePassage(side)
					passage = open{key: 14695981039346656037}
				}
				current[side] = open{at: j, key: (passage.key ^ uint64(id)) * 1099511628211}
			}
		}
	}
	for side := range current {
		closePassage(side)
	}
	passages := map[pair]int{}
	for side, keys := range seen {
		if side.a < side.b {
			passages[side] = min(len(keys), len(seen[pair{side.b, side.a}]))
		}
	}
	pairs := slices.Collect(maps.Keys(passages))
	slices.SortFunc(pairs, func(p, q pair) int {
		return cmp.Or(cmp.Compare(shared[q], shared[p]), cmp.Compare(p.a, q.a), cmp.Compare(p.b, q.b))
	})
	for _, p := range pairs {
		c.add(CheckFinding{Kind: CheckDuplicateText, Doc: live[p.a].Path, Other: live[p.b].Path, Count: passages[p], Evidence: sample[p], Owner: owner(live[p.a], live[p.b])})
	}
}

// hashRun is FNV-1a over the words of a run, each followed by a space.
func hashRun(words []string) uint64 {
	const offset, prime = 14695981039346656037, 1099511628211
	h := uint64(offset)
	for _, w := range words {
		for k := 0; k < len(w); k++ {
			h = (h ^ uint64(w[k])) * prime
		}
		h = (h ^ ' ') * prime
	}
	return h
}

// ownerRank orders the types that keep a shared statement, a binding type
// first; a type absent here does not decide (content-kind-ownership.rule).
var ownerRank = map[templates.DocumentType]int{templates.TypeRule: 1, templates.TypeADR: 2, templates.TypeSpec: 3, templates.TypeDoc: 4}

// owner returns the path of the document of a or b whose type keeps a shared
// statement, or "" when neither type ranks or both rank the same.
func owner(a, b docs.Document) string {
	ra, rb := ownerRank[a.Type], ownerRank[b.Type]
	switch {
	case ra == rb:
		return ""
	case ra != 0 && (rb == 0 || ra < rb):
		return a.Path
	default:
		return b.Path
	}
}

type codeBlock struct {
	doc string
	// lines are the lines long enough to compare; total counts every non-empty line.
	lines []string
	total int
}

// collectBlocks returns the fenced code blocks of the documents, each line trimmed.
func collectBlocks(live []docs.Document) []codeBlock {
	var blocks []codeBlock
	for _, d := range live {
		inFence, total := false, 0
		var cur []string
		for line := range strings.SplitSeq(d.Content, "\n") {
			t := strings.TrimSpace(line)
			if strings.HasPrefix(t, "```") {
				if inFence && len(cur) >= minRestatedBlockLines {
					blocks = append(blocks, codeBlock{doc: d.Path, lines: cur, total: total})
				}
				inFence, cur, total = !inFence, nil, 0
				continue
			}
			if inFence && t != "" {
				total++
			}
			if inFence && len(t) >= minRestatedLineLength {
				cur = append(cur, t)
			}
		}
	}
	return blocks
}

// restatedCode reports fenced code blocks whose lines a tracked source file
// already holds: the document copies what the code itself states.
func (c *checkRun) restatedCode(blocks []codeBlock, found map[string]bool) {
	for _, b := range blocks {
		n := 0
		for _, l := range b.lines {
			if found[l] {
				n++
			}
		}
		// Most of the block, not a stray line, must already be in the code.
		if n >= minRestatedBlockLines && n*2 >= b.total {
			c.add(CheckFinding{Kind: CheckRestatedCode, Doc: b.doc, Count: n, Evidence: clip(b.lines[0])})
		}
	}
}

// maxLinkHops bounds the symbolic links one lookup follows, as the kernel does.
const maxLinkHops = 40

// treeLookup answers whether a path exists in a base tree the way os.Stat
// answers it in the working tree: through symbolic links, and without letter
// case where the working tree's file system ignores it. A path it cannot
// settle exists, so the base reports less and the head's finding stays new.
type treeLookup struct {
	entries map[string]bool
	links   map[string]string
	// opaque holds the submodules the working tree has checked out: the base
	// tree has no file below one, and os.Stat sees the checkout.
	opaque map[string]bool
	fold   func(string) string
}

func newTreeLookup(files []string, links map[string]string, gitlinks []string, head string) treeLookup {
	t := treeLookup{entries: map[string]bool{".": true}, links: map[string]string{}, opaque: map[string]bool{}, fold: func(s string) string { return s }}
	if caseInsensitive(head) {
		t.fold = strings.ToLower
	}
	for _, f := range files {
		for f = t.fold(f); f != "." && !t.entries[f]; f = path.Dir(f) {
			t.entries[f] = true
		}
	}
	for name, target := range links {
		t.links[t.fold(name)] = target
	}
	for _, name := range gitlinks {
		// An uninitialized submodule is an empty directory at head; the base
		// answers "missing" for it, as os.Stat does. An unreadable answer counts
		// as a checkout: the base then reports less.
		if _, err := os.Lstat(filepath.Join(head, filepath.FromSlash(name), ".git")); !errors.Is(err, os.ErrNotExist) {
			t.opaque[t.fold(name)] = true
		}
	}
	return t
}

func (t treeLookup) exists(rel string) bool {
	rel = path.Clean(rel)
	for range maxLinkHops {
		next, linked := t.follow(rel)
		if !linked {
			return t.entries[t.fold(rel)]
		}
		if next == "" {
			return true
		}
		rel = next
	}
	return true
}

// follow replaces the first symbolic link along rel with its target. It returns
// "" for a target outside the tree or a path in a submodule, and false when rel
// crosses neither.
func (t treeLookup) follow(rel string) (string, bool) {
	parts := strings.Split(rel, "/")
	for i := range parts {
		prefix := strings.Join(parts[:i+1], "/")
		if t.opaque[t.fold(prefix)] {
			return "", true
		}
		target, ok := t.links[t.fold(prefix)]
		if !ok {
			continue
		}
		next := path.Join(path.Dir(prefix), target, strings.Join(parts[i+1:], "/"))
		if path.IsAbs(target) || next == ".." || strings.HasPrefix(next, "../") {
			return "", true
		}
		return next, true
	}
	return "", false
}

// caseInsensitive reports whether the file system of dir ignores letter case.
// An unreadable answer reads as insensitive: folding only makes more paths exist.
func caseInsensitive(dir string) bool {
	lower, err := os.Stat(filepath.Join(dir, ".archcore"))
	if err != nil {
		return true
	}
	upper, err := os.Stat(filepath.Join(dir, ".ARCHCORE"))
	return err == nil && os.SameFile(lower, upper)
}
