package docs

import (
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"archcore-cli/templates"
)

// Section is one H2 section of a document body: the heading text and the
// section's lines from the heading up to the next H2, heading included.
type Section struct {
	Heading string
	Text    string
}

// SplitSections returns the top-level H2 sections of a Markdown body in
// document order. A CommonMark parser decides what a heading is, so a "## "
// line inside a fenced block, a list item, or a block quote does not start a
// section. Text before the first H2 belongs to no section.
func SplitSections(body string) []Section {
	lines := strings.Split(body, "\n")
	starts := make([]int, len(lines))
	for i, off := 0, 0; i < len(lines); i++ {
		starts[i] = off
		off += len(lines[i]) + 1
	}
	lineOf := func(offset int) int {
		return sort.Search(len(starts), func(i int) bool { return starts[i] > offset }) - 1
	}

	source := []byte(body)
	type head struct {
		line int
		text string
	}
	var heads []head
	root := goldmark.DefaultParser().Parse(text.NewReader(source))
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok || h.Level != 2 || h.Lines().Len() == 0 {
			continue
		}
		var b strings.Builder
		for i := 0; i < h.Lines().Len(); i++ {
			seg := h.Lines().At(i)
			if i > 0 {
				b.WriteByte(' ')
			}
			b.Write(seg.Value(source))
		}
		heads = append(heads, head{line: lineOf(h.Lines().At(0).Start), text: strings.TrimSpace(b.String())})
	}

	sections := make([]Section, len(heads))
	for i, h := range heads {
		end := len(lines)
		if i+1 < len(heads) {
			end = heads[i+1].line
		}
		sections[i] = Section{Heading: h.text, Text: strings.TrimRight(strings.Join(lines[h.line:end], "\n"), "\n") + "\n"}
	}
	return sections
}

// SelectSections keeps the frontmatter of content and the H2 sections whose
// heading matches a name, compared case-insensitively after trimming, in
// document order. A name that ends in "…", the form a for_path outline gives a
// cut heading, matches every heading that starts with the text before it. It returns the names that matched no section, in request
// order. The frontmatter always stays, because clients parse it from content.
func SelectSections(content string, names []string) (string, []string) {
	normalized := strings.TrimPrefix(strings.ReplaceAll(content, "\r\n", "\n"), "\ufeff")
	_, body, _ := templates.SplitDocument([]byte(normalized))
	prefix := strings.TrimSuffix(normalized, body)

	found := make([]bool, len(names))
	var b strings.Builder
	b.WriteString(prefix)
	for _, s := range SplitSections(body) {
		hit := false
		for i, name := range names {
			if headingMatches(name, s.Heading) {
				found[i], hit = true, true
			}
		}
		if hit {
			b.WriteString(s.Text)
			b.WriteByte('\n')
		}
	}

	var missing []string
	for i, name := range names {
		if !found[i] {
			missing = append(missing, name)
		}
	}
	return strings.TrimRight(b.String(), "\n") + "\n", missing
}

// headingMatches compares a requested name with a heading case-insensitively;
// a trailing "…" turns the comparison into a prefix match.
func headingMatches(name, heading string) bool {
	name = strings.TrimSpace(name)
	if prefix, cut := strings.CutSuffix(name, "…"); cut {
		return strings.HasPrefix(strings.ToLower(heading), strings.ToLower(prefix))
	}
	return strings.EqualFold(name, heading)
}
