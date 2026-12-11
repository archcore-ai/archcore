package docs

import (
	"reflect"
	"testing"
)

func TestSplitSections(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want []Section
	}{
		{
			name: "two sections after a preamble",
			body: "intro\n\n## Context\n\nA.\n\n## Decision\n\nB.\n",
			want: []Section{{Heading: "Context", Text: "## Context\n\nA.\n"}, {Heading: "Decision", Text: "## Decision\n\nB.\n"}},
		},
		{
			name: "heading inside a fence is not a section",
			body: "## Example\n\n```md\n## Not a heading\n```\n\n## Next\n",
			want: []Section{{Heading: "Example", Text: "## Example\n\n```md\n## Not a heading\n```\n"}, {Heading: "Next", Text: "## Next\n"}},
		},
		{
			name: "H3 stays inside its H2",
			body: "## Surface\n\n### Inputs\n\nx\n",
			want: []Section{{Heading: "Surface", Text: "## Surface\n\n### Inputs\n\nx\n"}},
		},
		{
			name: "setext H2 is a section",
			body: "Goal\n----\n\ntext\n",
			want: []Section{{Heading: "Goal", Text: "Goal\n----\n\ntext\n"}},
		},
		{
			name: "no H2",
			body: "# Title\n\ntext\n",
			want: []Section{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := SplitSections(tt.body); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("SplitSections() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestSelectSections(t *testing.T) {
	t.Parallel()
	content := "---\ntitle: T\nstatus: draft\n---\n\n## Context\n\nA.\n\n## Decision\n\nB.\n\n## Consequences\n\nC.\n"

	got, missing := SelectSections(content, []string{"consequences", "Context", "Nope"})
	want := "---\ntitle: T\nstatus: draft\n---\n\n## Context\n\nA.\n\n## Consequences\n\nC.\n"
	if got != want {
		t.Errorf("content = %q, want %q", got, want)
	}
	if !reflect.DeepEqual(missing, []string{"Nope"}) {
		t.Errorf("missing = %v, want [Nope]", missing)
	}
}

func TestSelectSections_NoFrontmatter(t *testing.T) {
	t.Parallel()
	got, missing := SelectSections("## A\n\nx\n\n## B\n\ny\n", []string{"B"})
	if got != "## B\n\ny\n" || missing != nil {
		t.Errorf("got %q, missing %v", got, missing)
	}
}

func TestSelectSections_AllMissingKeepsFrontmatter(t *testing.T) {
	t.Parallel()
	got, missing := SelectSections("---\ntitle: T\n---\n\n## A\n\nx\n", []string{"B", "C"})
	if got != "---\ntitle: T\n---\n" || !reflect.DeepEqual(missing, []string{"B", "C"}) {
		t.Errorf("got %q, missing %v", got, missing)
	}
}
