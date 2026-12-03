package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"archcore-cli/internal/testsupport"
)

// TestCheck_GatesOnNewBlockingFindings pins corpus-check.spec#32-33.
func TestCheck_GatesOnNewBlockingFindings(t *testing.T) {
	t.Parallel()
	base := testsupport.NewGitRepo(t, t.TempDir())
	doc := "---\ntitle: A\nstatus: accepted\n---\n\nSee `/tmp/acme/old`.\n"
	testsupport.WriteFile(t, base, ".archcore/a.spec.md", doc)
	testsupport.GitCommit(t, base, "seed")
	testsupport.GitPublish(t, base)

	check := func() (map[string]json.RawMessage, string, error) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		cmd := newCheckCmd()
		cmd.SetArgs([]string{"--project", base})
		cmd.SetOut(&stdout)
		cmd.SetErr(&stderr)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		err := cmd.Execute()
		var report map[string]json.RawMessage
		if jsonErr := json.Unmarshal(stdout.Bytes(), &report); jsonErr != nil {
			t.Fatalf("stdout is not one JSON object: %v\n%s", jsonErr, stdout.String())
		}
		return report, stderr.String(), err
	}

	report, stderr, err := check()
	if err != nil || stderr != "" {
		t.Fatalf("base branch with an old finding: err = %v, stderr = %q", err, stderr)
	}
	for _, key := range []string{"documents", "totals", "findings", "new_totals", "base"} {
		if _, ok := report[key]; !ok {
			t.Errorf("output lacks %q", key)
		}
	}

	testsupport.RunGit(t, base, "checkout", "-b", "work")
	testsupport.WriteFile(t, base, "src/a.go", "package a\n\n// see missing-doc.rule\n")
	testsupport.GitCommit(t, base, "non-blocking")
	if _, _, err := check(); err != nil {
		t.Fatalf("a new dangling citation must not fail the gate: %v", err)
	}

	testsupport.WriteFile(t, base, ".archcore/b.spec.md", doc)
	_, stderr, err = check()
	if !errors.Is(err, ErrAlreadyReported) {
		t.Fatalf("err = %v, want ErrAlreadyReported", err)
	}
	if !strings.Contains(stderr, "machine_path 1") || strings.Count(stderr, "\n") != 1 {
		t.Errorf("stderr = %q, want one line naming the kind and count", stderr)
	}
}

// TestCheck_UnreadableTrackedListFailsTheGate pins that the gate refuses when
// git cannot list the tracked files of the repository.
func TestCheck_UnreadableTrackedListFailsTheGate(t *testing.T) {
	t.Parallel()
	base := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, base, ".archcore/a.spec.md", "---\ntitle: A\nstatus: accepted\n---\n\nPlain.\n")
	testsupport.GitCommit(t, base, "seed")
	testsupport.WriteFile(t, base, ".git/index", "not an index")

	var stdout, stderr bytes.Buffer
	cmd := newCheckCmd()
	cmd.SetArgs([]string{"--project", base})
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	if err := cmd.Execute(); !errors.Is(err, ErrAlreadyReported) {
		t.Fatalf("err = %v, want ErrAlreadyReported", err)
	}
	if !strings.Contains(stderr.String(), "gate incomplete, unresolved_path skipped") || !json.Valid(stdout.Bytes()) {
		t.Errorf("stderr = %q, stdout = %q", stderr.String(), stdout.String())
	}
}

// TestCheck_InterruptedRunSaysSo pins that a cancelled run fails without a
// report and without a gate verdict.
func TestCheck_InterruptedRunSaysSo(t *testing.T) {
	t.Parallel()
	base := testsupport.NewGitRepo(t, t.TempDir())
	testsupport.WriteFile(t, base, ".archcore/a.spec.md", "---\ntitle: A\nstatus: accepted\n---\n\nSee `/tmp/acme/old`.\n")
	testsupport.GitCommit(t, base, "seed")
	testsupport.RunGit(t, base, "checkout", "-q", "-b", "work")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	cmd := newCheckCmd()
	cmd.SetArgs([]string{"--project", base})
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	if err := cmd.ExecuteContext(ctx); !errors.Is(err, ErrAlreadyReported) {
		t.Fatalf("err = %v, want ErrAlreadyReported", err)
	}
	if !strings.Contains(stderr.String(), "interrupted") || strings.Contains(stderr.String(), "gate failed") || stdout.Len() != 0 {
		t.Errorf("stderr = %q, stdout = %q; want only the interruption", stderr.String(), stdout.String())
	}
}
