package docs

import (
	"regexp"
	"strings"
)

// PlanProgress is the state of a proof-tracked plan as its Tasks section records it.
type PlanProgress struct {
	// Phase is the heading text of the frontier phase, or empty when every task is proven.
	Phase string
	// Proven counts the frontier tasks that are checked and carry a proof line in the pinned form.
	Proven int
	// Total counts the numbered tasks of the frontier phase.
	Total int
	// Claimed counts checked tasks in any phase whose proof line is missing or not in the pinned form.
	Claimed int
	// Next is the line of the first unchecked frontier task, from its T<n> on.
	Next string
	// Waiting counts the bullets of the Waiting on section.
	Waiting int
}

var (
	planTaskRe        = regexp.MustCompile(`^\s*[0-9]+\.\s+\[([ xX])\]\s+(T[0-9]+[a-z]?\b.*)$`)
	planLetteredRe    = regexp.MustCompile(`(?m)^(\s*[0-9]+)[a-z](\.\s+\[)`)
	planProofRe       = regexp.MustCompile(`^\s*-\s*proof:\s*(.*)$`)
	planInlineProofRe = regexp.MustCompile(`^(.*)\s+proof:\s*(.*)$`)
	planPhaseRe       = regexp.MustCompile(`^###\s+(.+?)\s*$`)
	planSectionRe     = regexp.MustCompile(`^##\s+(.+?)\s*$`)
	planCheckboxRe    = regexp.MustCompile(`^\s*(?:[-*]|[0-9]+\.)\s+\[([ xX])\]`)
	planBulletRe      = regexp.MustCompile(`^\s*[-*]\s+\S`)
	// planProvenRe is the pinned proof form, `<check> @ <commit sha>`, with nothing after the sha.
	planProvenRe = regexp.MustCompile(`^[^\s—-].*\s@\s*[0-9a-fA-F]{7,40}$`)
)

type planTask struct {
	checked bool
	proven  bool
	text    string
}

type planPhase struct {
	name  string
	tasks []planTask
}

// ParsePlanProgress reads the Tasks and Waiting on sections of a plan body. It
// reports false for a legacy plan — one with no `[ ] T<n>` task in Tasks — so a
// caller shows no progress for it (session-start-context.spec#21-22).
func ParsePlanProgress(content string) (PlanProgress, bool) {
	var phases []planPhase
	var progress PlanProgress
	section := ""
	content = strings.ReplaceAll(content, "\r\n", "\n")
	// Markdown reads no `11a.` list item, so the proof bullet under one would be an indented code block.
	lines := strings.Split(planLetteredRe.ReplaceAllString(content, "$1$2"), "\n")
	code := CodeMask(lines)
	for i, line := range lines {
		if code[i] {
			continue
		}
		if m := planSectionRe.FindStringSubmatch(line); m != nil {
			section = m[1]
			continue
		}
		switch section {
		case "Tasks":
			phases = readTaskLine(phases, line)
		case "Waiting on":
			if planBulletRe.MatchString(line) {
				progress.Waiting++
			}
		}
	}
	tracked := false
	for _, phase := range phases {
		for _, task := range phase.tasks {
			tracked = true
			if task.checked && !task.proven {
				progress.Claimed++
			}
		}
	}
	if !tracked {
		return PlanProgress{}, false
	}
	for _, phase := range phases {
		open := ""
		proven := 0
		for _, task := range phase.tasks {
			if task.checked && task.proven {
				proven++
			}
			if !task.checked && open == "" {
				open = task.text
			}
		}
		if proven < len(phase.tasks) || len(phase.tasks) == 0 {
			progress.Phase, progress.Proven, progress.Total, progress.Next = phase.name, proven, len(phase.tasks), open
			break
		}
	}
	return progress, true
}

// PlanFinished reports whether the Tasks section leaves no work open: every
// task of a proof-tracked plan is proven, or every checkbox of a legacy plan is
// checked (corpus-check.spec#24-25).
func PlanFinished(content string) bool {
	if progress, tracked := ParsePlanProgress(content); tracked {
		return progress.Phase == ""
	}
	return allTasksChecked(content)
}

// allTasksChecked reports whether the Tasks section holds a checkbox and no
// unchecked one. A checkbox inside a fence or outside Tasks is not a task.
func allTasksChecked(content string) bool {
	section, checked := "", 0
	lines := strings.Split(content, "\n")
	fenced := CodeMask(lines)
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		if fenced[i] {
			continue
		}
		if m := planSectionRe.FindStringSubmatch(line); m != nil {
			section = m[1]
			continue
		}
		if section != "Tasks" {
			continue
		}
		if m := planCheckboxRe.FindStringSubmatch(line); m != nil {
			if m[1] == " " {
				return false
			}
			checked++
		}
	}
	return checked > 0
}

func readTaskLine(phases []planPhase, line string) []planPhase {
	if m := planPhaseRe.FindStringSubmatch(line); m != nil {
		return append(phases, planPhase{name: m[1]})
	}
	if m := planTaskRe.FindStringSubmatch(line); m != nil {
		if len(phases) == 0 {
			phases = append(phases, planPhase{name: "Tasks"})
		}
		task := planTask{checked: m[1] != " ", text: m[2]}
		if m := planInlineProofRe.FindStringSubmatch(task.text); m != nil && (m[2] == "—" || isProof(m[2])) {
			task.text, task.proven = m[1], m[2] != "—"
		}
		last := &phases[len(phases)-1]
		last.tasks = append(last.tasks, task)
		return phases
	}
	if m := planProofRe.FindStringSubmatch(line); m != nil && len(phases) > 0 {
		last := &phases[len(phases)-1]
		if n := len(last.tasks); n > 0 {
			last.tasks[n-1].proven = last.tasks[n-1].proven || isProof(m[1])
		}
	}
	return phases
}

func isProof(s string) bool {
	return planProvenRe.MatchString(strings.TrimSpace(s))
}
