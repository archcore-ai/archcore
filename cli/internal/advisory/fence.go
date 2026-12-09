package advisory

import (
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// fenceMask marks each line that sits inside a code block or is the marker line
// of a fenced one. A CommonMark parser decides, so a block nested in a list item
// or a block quote, an indented block, a longer closing run, and an unclosed
// fence all read as the spec says. Only checks introduced on the spec-surface
// branch use it; the checks of v0.15.13 keep isFence and fencedLines, so their
// findings stay byte-identical.
//
// shortcut: an empty fenced block has no content line to anchor its markers, so
// they stay unmarked; no caller reads a marker line as anything else.
func fenceMask(lines []string) []bool {
	source := []byte(strings.Join(lines, "\n"))
	starts := make([]int, len(lines))
	for i, off := 0, 0; i < len(lines); i++ {
		starts[i] = off
		off += len(lines[i]) + 1
	}
	lineOf := func(offset int) int {
		return sort.Search(len(starts), func(i int) bool { return starts[i] > offset }) - 1
	}

	mask := make([]bool, len(lines))
	_ = ast.Walk(goldmark.DefaultParser().Parse(text.NewReader(source)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		fenced := false
		switch n.(type) {
		case *ast.FencedCodeBlock:
			fenced = true
		case *ast.CodeBlock:
		default:
			return ast.WalkContinue, nil
		}
		segments := n.Lines()
		if segments.Len() == 0 {
			return ast.WalkContinue, nil
		}
		first, last := lineOf(segments.At(0).Start), lineOf(max(segments.At(segments.Len()-1).Stop-1, 0))
		for i := first; i <= last && i < len(lines); i++ {
			mask[i] = true
		}
		if fenced {
			mask[max(first-1, 0)] = true
			if last+1 < len(lines) && isFenceMarker(lines[last+1]) {
				mask[last+1] = true
			}
		}
		return ast.WalkSkipChildren, nil
	})
	return mask
}

func isFenceMarker(line string) bool {
	t := strings.TrimSpace(line)
	return strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")
}
