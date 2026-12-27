package cmd

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"archcore-cli/internal/advisory"
	"archcore-cli/internal/agents"
	"archcore-cli/internal/config"
	"archcore-cli/internal/docs"
	"archcore-cli/internal/git"
	"archcore-cli/internal/projectroot"
	"archcore-cli/internal/stamp"
	archsync "archcore-cli/internal/sync"
	"archcore-cli/templates"
)

// maxSessionTags keeps the top tags by frequency in SessionStart context: it
// bounds the static token overhead per session while still covering projects
// with rich tag namespaces.
const maxSessionTags = 20

// Session recap budget. Output size is a function of these caps, not of corpus
// size (session-start-context.spec).
const (
	// maxRecapDocs bounds the document lines across both blocks, so output size
	// is a function of the budget rather than of corpus size.
	maxRecapDocs = 24
	// acceptedFloor reserves room for recent decisions even when many drafts are
	// open; without it a repository mid-refactor would show only its own mess.
	acceptedFloor = 6
	// recentWindow bounds "recently accepted". Older decisions are still findable
	// through the MCP tools; they are just not news.
	recentWindow = 30 * 24 * time.Hour
)

// sessionDocCounts carries the banner counts out of buildSessionContext: the
// local corpus size and the mounted global document total.
type sessionDocCounts struct {
	local  int
	global int
}

// buildSessionContext generates the session-start context string
// that is injected into agents at session start.
//
// Callers embed the returned string in a per-host JSON envelope. This function
// owns the text inside that envelope and never the envelope itself — the plugin
// splices its own advisories into the same document on Copilot, and a change to
// the wrapper would break that splice silently.
func buildSessionContext(ctx context.Context, folder string) (string, sessionDocCounts) {
	// The session works on the nearest store at or above its folder
	// (session-project-is-nearest-store.adr); every block below describes it.
	baseDir := projectroot.ForSession(folder)
	// Local only, content included. Global content stays behind the MCP read
	// tools; scanning it here would read and parse every global document only
	// to discard the bodies. The GLOBALS block below needs counts, not content,
	// and takes them from the InspectGlobals walk. The local content is free —
	// the frontmatter parse already reads each file — and the staleness
	// correlation below needs it, which is what keeps this to one scan per
	// session start.
	corpus, _ := docs.ScanLocal(baseDir, true)
	corpus = datedByGit(ctx, baseDir, corpus)

	// Global health and counts come from InspectGlobals rather than from a scan
	// error: it classifies every failure mode the scan reports plus two the scan
	// cannot see — an empty source scans cleanly, and an invalid settings.json
	// makes the read path silently observe no globals at all.
	inspections, iErr := docs.InspectGlobals(baseDir)

	var b strings.Builder
	b.WriteString("[Archcore — Git-native context for AI coding agents]\n")
	b.WriteString(agents.ContextAddress + "\n")
	b.WriteString("You have MCP tools available: list_documents, get_document, search_documents, create_document, update_document, remove_document, add_relation, remove_relation, list_relations.\n")
	if iErr != nil {
		// Fail closed to a warning: no GLOBALS block renders on an unverifiable
		// declaration (session-globals-disclosure.spec clause 15).
		fmt.Fprintf(&b, "\n⚠ invalid .archcore/settings.json: %v — global sources not loaded; context limited to local documents\n", iErr)
	}

	if config.DirExists(baseDir) {
		writeProjectAboveLine(&b, baseDir, folder)
		writeCorpusLine(&b, corpus, len(inspections) > 0)
	} else {
		writeProjectInventory(&b, baseDir)
	}
	writeBranchLine(ctx, &b, baseDir)
	globalDocs := writeGlobalsBlock(&b, inspections)
	writeRecap(&b, corpus)
	writePlanProgress(&b, corpus)

	if advisory := advisory.Staleness(ctx, baseDir, stamp.DirFor("staleness-stamps"), corpus); advisory != "" {
		fmt.Fprintf(&b, "\n%s", advisory)
	}
	if advisory := instructionsAdvisory(baseDir, stamp.DirFor("instructions-stamps")); advisory != "" {
		fmt.Fprintf(&b, "\n%s", advisory)
	}

	// Tag frequencies cover every local document, rejected included: a tag used
	// only by a rejected document is still part of the project's vocabulary and
	// the agent should reuse it rather than invent a synonym.
	tagFreq := make(map[string]int)
	for _, doc := range corpus {
		for _, tag := range doc.Tags {
			tagFreq[tag]++
		}
	}
	if len(tagFreq) > 0 {
		type tagCount struct {
			tag   string
			count int
		}
		sorted := make([]tagCount, 0, len(tagFreq))
		for tag, count := range tagFreq {
			sorted = append(sorted, tagCount{tag, count})
		}
		slices.SortFunc(sorted, func(a, b tagCount) int {
			if c := cmp.Compare(b.count, a.count); c != 0 {
				return c
			}
			return cmp.Compare(a.tag, b.tag)
		})
		limit := min(maxSessionTags, len(sorted))
		tags := make([]string, limit)
		for i := range limit {
			tags[i] = sorted[i].tag
		}
		fmt.Fprintf(&b, "\nEXISTING TAGS: %s\n", strings.Join(tags, ", "))
	}

	if m, mErr := archsync.LoadManifest(baseDir); mErr == nil && len(m.Relations) > 0 {
		fmt.Fprintf(&b, "\nDOCUMENT RELATIONS: %d relation(s) stored.\n", len(m.Relations))
		b.WriteString("  Use list_relations, add_relation, remove_relation MCP tools to manage.\n")
	}

	// The local count is every local document, including rejected ones: it
	// feeds the "N docs" banner, which reports what the project holds, not what
	// this recap chose to show.
	return b.String(), sessionDocCounts{local: len(corpus), global: globalDocs}
}

// instructionsAdvisoryWindow rate-limits the stale-block advisory to once a day
// per project: the fix is one command a person runs once per repository, so a
// repeat in every session is noise.
const instructionsAdvisoryWindow = 24 * time.Hour

// instructionsAdvisory returns the stale-block lines, or an empty string when
// every block is current or a peer session already claimed today's notice. An
// empty stampDir disables rate limiting, which is what tests want.
func instructionsAdvisory(baseDir, stampDir string) string {
	notes := describeInstructionBlocks(baseDir)
	if len(notes) == 0 {
		return ""
	}
	if stampDir != "" && !stamp.Claim(stampDir, "instructions\x00"+baseDir, instructionsAdvisoryWindow) {
		return ""
	}
	var b strings.Builder
	for _, note := range notes {
		fmt.Fprintf(&b, "[Archcore Instructions] %s. With the user's consent, %s.\n", note.problem, note.fix)
	}
	return b.String()
}

// Ceilings for the GLOBALS block. Output size is a function of these and never
// of corpus size (session-globals-disclosure.spec clauses 8-9).
const (
	maxGlobalsSources = 8
	maxGlobalsDirs    = 6
)

// globalsPrecedenceLine is the exact sentence clause 13 of
// session-globals-disclosure.spec pins.
const globalsPrecedenceLine = "Local documents take precedence over same-topic globals; a matching global is still part of the answer."

// writeGlobalsBlock renders the GLOBALS block from the inspections and returns
// the mounted document total across healthy sources, for the banner.
//
// Every number is filename- or dirname-derived during the InspectGlobals walk —
// no global document content is read here (session-globals-disclosure.spec).
func writeGlobalsBlock(b *strings.Builder, inspections []docs.GlobalInspection) int {
	if len(inspections) == 0 {
		return 0
	}
	// The banner total sums every healthy source independently of the render
	// ceiling below: a source the block truncates away is still mounted, and
	// clause 15 of session-globals-disclosure.spec asks for the total.
	globalDocs := 0
	for _, in := range inspections {
		if in.State == docs.GlobalOK {
			globalDocs += in.Docs
		}
	}
	b.WriteString("\nGLOBALS (read with this project; write a source's documents through its project):\n")
	okLines := 0
	for i, in := range inspections {
		if i == maxGlobalsSources {
			fmt.Fprintf(b, "  … and %d more sources\n", len(inspections)-i)
			break
		}
		if in.State == docs.GlobalMissing {
			fmt.Fprintf(b, "  ⚠ %s — skipped until it is cloned; local documents are unaffected\n", in.Message())
			continue
		}
		if in.State.Fatal() {
			fmt.Fprintf(b, "  ⚠ %s — fix .archcore/settings.json\n", in.Message())
			continue
		}
		if in.State == docs.GlobalEmpty {
			fmt.Fprintf(b, "  ⚠ %s\n", in.Message())
			continue
		}
		okLines++
		fmt.Fprintf(b, "  - %s — %d docs (%s)%s%s\n", in.ID, in.Docs, categorySummary(in.DocsByCategory), dirSummary(in.TopDirs), rootSummary(in.Root))
	}
	if okLines > 0 {
		b.WriteString("  " + globalsPrecedenceLine + "\n")
	}
	return globalDocs
}

// rootSummary names the project argument that reaches a source, or nothing for
// a source that is not a project's .archcore/.
func rootSummary(root string) string {
	if root == "" {
		return ""
	}
	return fmt.Sprintf(" · project=%q", root)
}

// categorySummary renders per-category counts in the fixed category order the
// CORPUS line uses, skipping empty categories.
func categorySummary(byCategory map[templates.Category]int) string {
	var parts []string
	for _, cat := range []templates.Category{templates.CategoryKnowledge, templates.CategoryVision, templates.CategoryExperience} {
		if n := byCategory[cat]; n > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", cat, n))
		}
	}
	return strings.Join(parts, ", ")
}

// dirSummary renders the top-level directory counts — the topical map that lets
// an agent phrase a query against a corpus it has never read. Ordered by count
// descending, ties alphabetical, cut at maxGlobalsDirs with the drop named.
func dirSummary(topDirs map[string]int) string {
	if len(topDirs) == 0 {
		return ""
	}
	type dirCount struct {
		dir   string
		count int
	}
	sorted := make([]dirCount, 0, len(topDirs))
	for dir, count := range topDirs {
		sorted = append(sorted, dirCount{dir, count})
	}
	slices.SortFunc(sorted, func(a, c dirCount) int {
		if d := cmp.Compare(c.count, a.count); d != 0 {
			return d
		}
		return cmp.Compare(a.dir, c.dir)
	})
	limit := min(maxGlobalsDirs, len(sorted))
	parts := make([]string, limit)
	for i := range limit {
		parts[i] = fmt.Sprintf("%s/ %d", sorted[i].dir, sorted[i].count)
	}
	out := " · " + strings.Join(parts, ", ")
	if rest := len(sorted) - limit; rest > 0 {
		out += fmt.Sprintf(" … and %d more dirs", rest)
	}
	return out
}

// writeCorpusLine summarizes the whole corpus in one line: what exists, by
// category and by status. The rejected count appears here and nowhere else —
// enough to tell the agent refused work exists without pushing it as guidance.
//
// hasGlobals switches the label to "local documents" so the CORPUS count and
// the GLOBALS totals cannot read as a contradiction
// (session-globals-disclosure.spec clause 12).
func writeCorpusLine(b *strings.Builder, corpus []docs.Document, hasGlobals bool) {
	label := "documents"
	if hasGlobals {
		label = "local documents"
	}
	if len(corpus) == 0 {
		fmt.Fprintf(b, "\nCORPUS: no %s yet — use create_document to record the first one.\n", label)
		return
	}

	byCategory := make(map[templates.Category]int, 3)
	byStatus := make(map[templates.DocStatus]int, 3)
	for _, d := range corpus {
		byCategory[d.Category]++
		byStatus[effectiveStatus(d)]++
	}

	var statuses []string
	for _, st := range []templates.DocStatus{templates.StatusDraft, templates.StatusAccepted, templates.StatusRejected} {
		if n := byStatus[st]; n > 0 {
			statuses = append(statuses, fmt.Sprintf("%s %d", st, n))
		}
	}

	fmt.Fprintf(b, "\nCORPUS: %d %s — %s · %s\n",
		len(corpus), label, categorySummary(byCategory), strings.Join(statuses, ", "))
}

// writeBranchLine names the checked-out branch. It is omitted entirely outside a
// git working tree, on a detached HEAD, or when git is unavailable — an absent
// line is better than one that says "unknown".
func writeBranchLine(ctx context.Context, b *strings.Builder, baseDir string) {
	branch, err := git.CurrentBranch(ctx, baseDir)
	if err != nil || branch == "" {
		return
	}
	fmt.Fprintf(b, "BRANCH: %s\n", branch)
}

// datingBudget bounds the git calls of datedByGit together: Copilot and Gemini
// CLI end the whole session-start hook after 3 seconds.
const datingBudget = 500 * time.Millisecond

// datedByGit returns corpus with each ModTime set to the time of the last commit
// that touched the document: a clone or a new worktree gives every file one
// fresh mtime. A document git holds no commit for, or an uncommitted change to,
// keeps its mtime. Advisory read: without git history every mtime stays
// (session-start-context.spec §5a).
func datedByGit(ctx context.Context, baseDir string, corpus []docs.Document) []docs.Document {
	ctx, cancel := context.WithTimeout(ctx, datingBudget)
	defer cancel()
	dir := filepath.Join(baseDir, ".archcore")
	touched, err := git.LastTouched(ctx, dir)
	if err != nil || len(touched) == 0 {
		return corpus
	}
	dirty, err := git.DirtyFiles(ctx, dir)
	if err != nil {
		return corpus
	}
	dated := slices.Clone(corpus)
	for i := range dated {
		rel := docs.NormalizeRelPath(dated[i].Path)
		if when := touched[rel]; !when.IsZero() && !slices.Contains(dirty, rel) {
			dated[i].ModTime = when
		}
	}
	return dated
}

// writeRecap emits the two blocks that carry the moving parts of the project:
// what is open, and what was decided recently. Rejected documents appear in
// neither — pushing a refused decision reads as guidance and invites the agent
// to re-walk a dead end. The read tools still return them on request.
func writeRecap(b *strings.Builder, corpus []docs.Document) {
	var drafts, accepted recapBlock
	cutoff := time.Now().Add(-recentWindow)
	for _, d := range corpus {
		if !d.InAgentContext() {
			continue
		}
		// A rejected document is excluded from the recap upstream; naming it here would imply it can reach this switch.
		//exhaustive:ignore
		switch effectiveStatus(d) {
		case templates.StatusDraft:
			drafts.add(d)
		case templates.StatusAccepted:
			if d.ModTime.After(cutoff) {
				accepted.add(d)
			}
		}
	}

	// Drafts claim the budget first — open work is what a session resumes — but
	// recent decisions keep a floor so a busy repository still shows them.
	nDraft := min(len(drafts.named), maxRecapDocs-min(len(accepted.named), acceptedFloor))
	nAccepted := min(len(accepted.named), maxRecapDocs-nDraft)

	drafts.write(b, "IN PROGRESS (draft, newest first)", nDraft, "status=\"draft\"")
	accepted.write(b, "RECENTLY ACCEPTED (last 30 days)", nAccepted, "status=\"accepted\"")
}

type recapBlock struct {
	named   []docs.Document
	counted int
}

// add counts an idea or a research instead of naming it: material to look up,
// not work a session resumes.
func (r *recapBlock) add(d docs.Document) {
	if d.Type == templates.TypeIdea || d.Type == templates.TypeResearch {
		r.counted++
		return
	}
	r.named = append(r.named, d)
}

// write renders the newest documents up to limit and counts the rest, so a
// truncated list never reads as a complete one.
func (r *recapBlock) write(b *strings.Builder, heading string, limit int, filterHint string) {
	if len(r.named)+r.counted == 0 {
		return
	}
	slices.SortStableFunc(r.named, func(a, c docs.Document) int { return c.ModTime.Compare(a.ModTime) })
	fmt.Fprintf(b, "\n%s:\n", heading)
	for _, d := range r.named[:limit] {
		// The full path, not the filename: it is what get_document takes.
		if d.Title != "" {
			fmt.Fprintf(b, "  - %s — %q\n", d.Path, d.Title)
			continue
		}
		fmt.Fprintf(b, "  - %s\n", d.Path)
	}
	if rest := len(r.named) - limit + r.counted; rest > 0 {
		fmt.Fprintf(b, "  … and %d more — list_documents(%s)\n", rest, filterHint)
	}
}

// effectiveStatus resolves a document's status, treating an absent or unknown
// value as draft — the documented default for a new document.
func effectiveStatus(d docs.Document) templates.DocStatus {
	if templates.IsValidStatus(d.Status) {
		return d.Status
	}
	return templates.StatusDraft
}

// localDocuments returns only documents owned by the primary project, dropping
// declared global sources. Globals are surfaced exclusively through the
// MCP read tools (list/get/search), never in CLI status or session-start context.
func localDocuments(corpus []docs.Document) []docs.Document {
	out := make([]docs.Document, 0, len(corpus))
	for _, d := range corpus {
		if d.IsLocal() {
			out = append(out, d)
		}
	}
	return out
}

const (
	// maxPlanProgressLines bounds each half of the PLAN PROGRESS block, finished
	// and open plans, so a backlog of finished plans never hides the active one.
	maxPlanProgressLines = 3
	listDraftPlans       = `— list_documents(types=["plan"], status="draft")`
	// maxPlanTextRunes bounds the phase name and the task text one progress line quotes.
	maxPlanTextRunes = 120
)

// planRow is one proof-tracked plan with the state its Tasks section records.
type planRow struct {
	doc      docs.Document
	progress docs.PlanProgress
}

// writePlanProgress names the finished plans first, then, for each open draft
// plan, the frontier and its next task, so a resumed session starts where the
// plan stopped, and counts the draft plans it cannot read
// (session-start-context.spec#21-22).
func writePlanProgress(b *strings.Builder, corpus []docs.Document) {
	var finished, open []planRow
	untracked := 0
	for _, d := range corpus {
		if d.Type != templates.TypePlan || !d.InAgentContext() || effectiveStatus(d) == templates.StatusRejected {
			continue
		}
		p, tracked := docs.ParsePlanProgress(d.Content)
		switch {
		case !tracked:
			if effectiveStatus(d) == templates.StatusDraft {
				untracked++
			}
		case p.Phase == "":
			finished = append(finished, planRow{d, p})
		case effectiveStatus(d) == templates.StatusDraft:
			open = append(open, planRow{d, p})
		}
	}
	if len(finished)+len(open)+untracked == 0 {
		return
	}
	b.WriteString("\nPLAN PROGRESS (finished plans, then open ones, newest first; a checked task counts only with `proof: <check> @ <sha>`, where <sha> is the first commit that passes the check and ends the line; when a phase is proven, expand the next one):\n")
	writePlanRows(b, finished, "finished — archcore check")
	writePlanRows(b, open, listDraftPlans)
	if untracked > 0 {
		fmt.Fprintf(b, "  - not tracked: %d draft plan(s) with no \"[ ] T<n>\" task %s\n", untracked, listDraftPlans)
	}
}

// writePlanRows writes the newest rows and names the call that lists the rest.
func writePlanRows(b *strings.Builder, rows []planRow, moreCall string) {
	slices.SortStableFunc(rows, func(a, c planRow) int {
		if n := c.doc.ModTime.Compare(a.doc.ModTime); n != 0 {
			return n
		}
		return cmp.Compare(a.doc.Path, c.doc.Path)
	})
	for _, r := range rows[:min(len(rows), maxPlanProgressLines)] {
		fmt.Fprintf(b, "  - %s — %s\n", r.doc.Path, planProgressText(r.progress))
	}
	if rest := len(rows) - maxPlanProgressLines; rest > 0 {
		fmt.Fprintf(b, "  … and %d more %s\n", rest, moreCall)
	}
}

func planProgressText(p docs.PlanProgress) string {
	var parts []string
	switch {
	case p.Phase == "":
		parts = append(parts, "every task proven; ready for closeout")
	case p.Total == 0:
		parts = append(parts, fmt.Sprintf("%q: expand this phase", truncateRunes(p.Phase, maxPlanTextRunes)))
	default:
		parts = append(parts, fmt.Sprintf("%q: %d of %d proven", truncateRunes(p.Phase, maxPlanTextRunes), p.Proven, p.Total))
		if p.Next != "" {
			parts = append(parts, fmt.Sprintf("next: %q", truncateRunes(p.Next, maxPlanTextRunes)))
		}
	}
	if p.Claimed > 0 {
		parts = append(parts, fmt.Sprintf("%d checked without a proof in that form", p.Claimed))
	}
	if p.Waiting > 0 {
		parts = append(parts, fmt.Sprintf("waiting on %d", p.Waiting))
	}
	return strings.Join(parts, "; ")
}

func truncateRunes(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit]) + "…"
}
