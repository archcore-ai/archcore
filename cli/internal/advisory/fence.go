package advisory

import "strings"

// fenceTracker reads fenced code blocks the CommonMark way: a fence opens on a
// run of at least three backticks or tildes, and closes only on a bare run of
// the same character at least as long. An unclosed fence runs to the end of the
// text. Only checks introduced on the spec-surface branch use it; the checks of
// v0.15.13 keep isFence and fencedLines, so their findings stay byte-identical.
type fenceTracker struct {
	open string
}

// fenceRun returns the fence run at the start of line, "" when the line has none.
func fenceRun(line string) (run string, bare bool) {
	// An opener or closer may be indented 0-3 spaces; 4 or more, or a tab, is content.
	if indent := len(line) - len(strings.TrimLeft(line, " ")); indent > 3 || strings.HasPrefix(line[indent:], "\t") {
		return "", false
	}
	t := strings.TrimSpace(line)
	if t == "" || (t[0] != '`' && t[0] != '~') {
		return "", false
	}
	run = t[:len(t)-len(strings.TrimLeft(t, t[:1]))]
	if len(run) < 3 {
		return "", false
	}
	return run, run == t
}

// next reports whether line is a fence marker or sits inside a fence.
func (f *fenceTracker) next(line string) bool {
	run, bare := fenceRun(line)
	switch {
	case f.open == "":
		if run == "" {
			return false
		}
		f.open = run
		return true
	case bare && run[0] == f.open[0] && len(run) >= len(f.open):
		f.open = ""
		return true
	}
	return true
}

// fenceMask marks each line that is a fence marker or sits inside a fence.
func fenceMask(lines []string) []bool {
	var f fenceTracker
	mask := make([]bool, len(lines))
	for i, line := range lines {
		mask[i] = f.next(line)
	}
	return mask
}
