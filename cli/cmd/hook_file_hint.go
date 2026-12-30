package cmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"archcore-cli/internal/advisory"
	"archcore-cli/internal/config"
	"archcore-cli/internal/docs"
	"archcore-cli/internal/git"
	"archcore-cli/internal/projectroot"
	"archcore-cli/internal/stamp"
)

// One file-context hint per file, per conversation, whether the file changed
// through an edit tool or through a shell command
// (file-context-resolution.spec §15, §25–28).

const (
	// fileHintWindow bounds how long a shown hint silences the next one, and how
	// long its stamp is kept. It covers a working day in one session.
	fileHintWindow = 24 * time.Hour
	// maxChangedHints bounds the hints one shell command adds to the context.
	maxChangedHints = 3
	// shellStartSlack widens the first window of a session past the reported
	// duration, to cover the launcher that runs between the command and this hook.
	shellStartSlack = 2 * time.Second
	// claudeShellTool is the name Claude Code gives its shell tool.
	claudeShellTool = "Bash"
)

// changedHintBudget protects the 3-second post-tool budget: a command that
// rewrites a whole tree stops here, however many files it touched. Tests spend
// it at once; production never reassigns it.
var changedHintBudget = time.Second

// fileHintDir and sessionMarkDir are seams so tests isolate the stamps;
// production never reassigns them. Two directories, because a sweep belongs to
// one scope (hook-runtime.spec §13).
var (
	fileHintDir    = func() string { return stamp.DirFor("file-hints") }
	sessionMarkDir = func() string { return stamp.DirFor("session-marks") }
)

// noteContextLoss records that the host dropped the conversation's context, so
// every hint shown before it may be shown again.
func noteContextLoss(r hookRequest) {
	source, id := r.payload.source(), r.payload.sessionID()
	if id != "" && (source == "compact" || source == "clear") {
		stamp.Mark(sessionMarkDir(), contextLossKey(id), time.Now(), fileHintWindow)
	}
}

func contextLossKey(sessionID string) string { return "context-loss\x00" + sessionID }

// fileHint is the once-per-conversation claim on the hint of one file. The zero
// value is always free: without a session id, or on a host that gives no
// compaction signal, a repeated hint is cheaper than a lost one.
type fileHint struct{ key string }

func newFileHint(r hookRequest, root, target string) fileHint {
	id := r.payload.sessionID()
	if id == "" || !r.dialect.compactSignal {
		return fileHint{}
	}
	if rel, ok := docs.RelativeToBase(root, target); ok {
		target = rel
	}
	lost := stamp.MarkedAt(sessionMarkDir(), contextLossKey(id), fileHintWindow)
	return fileHint{key: strings.Join([]string{
		id, r.payload.agentID(), lost.UTC().Format(time.RFC3339Nano), projectroot.Canonical(root), target,
	}, "\x00")}
}

func (h fileHint) shown() bool {
	return h.key != "" && stamp.Fresh(fileHintDir(), h.key, fileHintWindow)
}

// claim reports whether this call is the one that shows the hint.
func (h fileHint) claim() bool {
	return h.key == "" || stamp.Claim(fileHintDir(), h.key, fileHintWindow)
}

// changedFilesHandler names the documents that govern the files a shell command
// changed. It reads the working tree, never the command text: a command names
// its targets in too many ways to parse, and the tree says what changed.
//
// The window opens at the previous shell call of the conversation, so a command
// that changed files and then failed, which the host reports through another
// event, is caught by the next call. A change committed by the same command is
// not in the tree any more and stays unnamed.
func changedFilesHandler(ctx context.Context, r hookRequest) hookDecision {
	id, root := r.payload.sessionID(), r.project()
	if id == "" || os.Getenv("ARCHCORE_DISABLE_INJECTION") == "1" ||
		!config.DirExists(root) || !claimToolAdvisory(r, r.payload.toolUseID()) {
		return allowHook()
	}
	now := time.Now()
	mark := strings.Join([]string{"shell-call", id, r.payload.agentID(), projectroot.Canonical(root)}, "\x00")
	since := stamp.MarkedAt(sessionMarkDir(), mark, fileHintWindow)
	if since.IsZero() {
		since = now.Add(-r.payload.duration() - shellStartSlack)
	}
	// Advisory read: without git there is no list, and nothing to say. The window
	// stays open, so the next call covers what this one could not list.
	dirty, err := git.DirtyFiles(ctx, root)
	if err != nil {
		return allowHook()
	}
	stamp.Mark(sessionMarkDir(), mark, now, fileHintWindow)

	roots := newHookRoots(root, root)
	var notes, generalNotes []string
	rest := 0
	docsChanged := false
	for _, rel := range spreadAcrossAreas(slices.Sorted(slices.Values(dirty))) {
		file := filepath.Join(root, filepath.FromSlash(rel))
		if !changedSince(file, since) {
			continue
		}
		if strings.HasPrefix(rel, ".archcore/") {
			docsChanged = docsChanged || strings.HasSuffix(rel, ".md")
			continue
		}
		owner := roots.rootOf(file)
		hint := newFileHint(r, owner, file)
		if hint.shown() {
			continue
		}
		if len(notes) == maxChangedHints || time.Since(now) > changedHintBudget {
			rest++
			continue
		}
		note, general := advisory.ChangedFileAlignment(owner, file)
		if note != "" && hint.claim() {
			notes = append(notes, note)
		}
		// Each project has general rules of its own, shown once.
		if general != "" && newFileHint(r, owner, "").claim() {
			generalNotes = append(generalNotes, general)
		}
	}
	notes = append(notes, generalNotes...)
	if rest > 0 {
		notes = append(notes, fmt.Sprintf("[Archcore Context] %d more changed files not checked — call search_documents with for_path for the ones you will keep.", rest))
	}
	// The write guard sees no shell write, so a document the shell changed is
	// checked here, after the fact.
	if docsChanged {
		if note := validationAdvisory(root); note != "" {
			notes = append(notes, note)
		}
	}
	if len(notes) == 0 {
		return allowHook()
	}
	return adviseHook(strings.Join(notes, "\n"))
}

// spreadAcrossAreas reorders sorted paths so that each top-level directory
// gives one path before any gives a second. The hint names few files, and in
// plain path order a change in two areas named only the first one.
func spreadAcrossAreas(sorted []string) []string {
	var areas []string
	byArea := map[string][]string{}
	for _, rel := range sorted {
		area, _, _ := strings.Cut(rel, "/")
		if _, seen := byArea[area]; !seen {
			areas = append(areas, area)
		}
		byArea[area] = append(byArea[area], rel)
	}
	out := make([]string, 0, len(sorted))
	for round := 0; len(out) < len(sorted); round++ {
		for _, area := range areas {
			if round < len(byArea[area]) {
				out = append(out, byArea[area][round])
			}
		}
	}
	return out
}

// changedSince reports whether a regular file was written at or after since. A
// deleted file has no content left to check against a document.
func changedSince(path string, since time.Time) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && !info.ModTime().Before(since)
}
