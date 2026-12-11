package advisory

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"archcore-cli/internal/git"
	"archcore-cli/templates"
)

// CorpusBase names the merge base the findings were compared against, or why
// they were compared against an empty base.
type CorpusBase struct {
	Ref    string `json:"ref,omitempty"`
	Commit string `json:"commit,omitempty"`
	Error  string `json:"error,omitempty"`
}

type findingID struct {
	kind                CheckKind
	doc, other, subject string
}

func identify(f CheckFinding) findingID {
	id := findingID{kind: f.Kind, doc: f.Doc, other: f.Other, subject: f.Subject}
	// The subject of a line_anchor is only the first anchor of the document.
	if f.Kind == CheckLineAnchor {
		id.subject = ""
	}
	return id
}

// compare marks the head findings the branch added. It is a guard: any failure
// to read the base compares against an empty one, so nothing new passes unseen
// (corpus-check.spec failure rules 4–7).
func (c *checkRun) compare(scope, tracked []string) {
	base, err := git.BranchBase(c.ctx, c.base)
	if err != nil {
		c.markNew(nil)
		c.out.Base = CorpusBase{Error: err.Error()}
		return
	}
	found := CorpusBase{Ref: base.Ref, Commit: base.Commit}
	// A status failure reads as dirty, which only costs the base pass. Status
	// does not list an ignored document, so one outside the tracked list does too.
	if clean, err := git.IsClean(c.ctx, c.base); err == nil && clean && base.Commit == base.Head && c.allTracked(tracked) {
		c.out.Base, c.out.NewTotals = found, map[CheckKind]int{}
		return
	}
	before, err := c.baseFindings(base.Commit, scope)
	if err != nil {
		c.markNew(nil)
		c.out.Base = CorpusBase{Error: "reading the base tree of " + base.Ref + ": " + err.Error()}
		return
	}
	c.markNew(before)
	c.out.Base = found
}

// baseFindings runs the checks over an export of commit and returns them uncapped.
func (c *checkRun) baseFindings(commit string, scope []string) ([]CheckFinding, error) {
	tmp, err := os.MkdirTemp("", "archcore-check-*")
	if err != nil {
		return nil, err
	}
	// A leftover temporary directory changes no verdict.
	defer func() { _ = os.RemoveAll(tmp) }()
	tree, err := git.ExportTree(c.ctx, c.base, commit, tmp, readByCheck)
	if err != nil {
		return nil, err
	}
	run := &checkRun{ctx: c.ctx, base: filepath.Join(tmp, git.ExportDir), head: c.base, links: tree.Links, gitlinks: tree.Gitlinks}
	if err := run.run(scope, tree.Files, nil); err != nil {
		return nil, err
	}
	return run.out.Findings, nil
}

// readByCheck admits the files a check run opens: the documents and the scanned
// code. Every other path is answered from the tracked list.
func readByCheck(rel string) bool {
	ext := strings.ToLower(path.Ext(rel))
	return strings.HasPrefix(rel, ".archcore/") || ext == ".md" || scannedExtensions[ext]
}

// allTracked reports whether every head document is in tracked.
func (c *checkRun) allTracked(tracked []string) bool {
	if tracked == nil {
		return false
	}
	set := make(map[string]bool, len(tracked))
	for _, f := range tracked {
		set[f] = true
	}
	for doc := range c.status {
		if !set[doc] {
			return false
		}
	}
	return true
}

func (c *checkRun) markNew(before []CheckFinding) {
	c.dropUnlanded(before)
	counts := make(map[findingID]int, len(before))
	for _, f := range before {
		id := identify(f)
		counts[id] = max(counts[id], f.Count)
	}
	c.out.NewTotals = map[CheckKind]int{}
	for i := range c.out.Findings {
		f := &c.out.Findings[i]
		count, seen := counts[identify(*f)]
		grown := false
		//exhaustive:ignore
		switch f.Kind {
		case CheckLineAnchor, CheckDraftCitedByCode, CheckDanglingCodeCite, CheckJournal:
			grown = f.Count > count
		}
		if seen && !grown {
			continue
		}
		f.New = true
		c.out.NewTotals[f.Kind]++
		if blocks(*f, c.types[f.Doc]) {
			if c.out.Blocking == nil {
				c.out.Blocking = map[CheckKind]int{}
			}
			c.out.Blocking[f.Kind]++
		}
	}
}

// dropUnlanded removes each landed finding that the merge base did not report
// as landed for the same plan bytes. With no base to read, none is kept:
// nothing shows the plan was already merged.
func (c *checkRun) dropUnlanded(before []CheckFinding) {
	inBase := make(map[findingID]string, len(before))
	for _, f := range before {
		if f.landed {
			inBase[identify(f)] = f.plan
		}
	}
	c.out.Findings = slices.DeleteFunc(c.out.Findings, func(f CheckFinding) bool {
		if plan, seen := inBase[identify(f)]; !f.landed || seen && plan == f.plan {
			return false
		}
		if c.out.Totals[f.Kind]--; c.out.Totals[f.Kind] == 0 {
			delete(c.out.Totals, f.Kind)
		}
		return true
	})
}

// blocks reports whether a new finding fails the gate. The set is fixed.
func blocks(f CheckFinding, docType templates.DocumentType) bool {
	if f.Historical {
		return false
	}
	//exhaustive:ignore
	switch f.Kind {
	case CheckLineAnchor, CheckMachinePath, CheckFinishedPlan:
		return true
	case CheckUnresolvedPath:
		return claimTypes[docType]
	default:
		return false
	}
}
