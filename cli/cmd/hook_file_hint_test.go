package cmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// hintSession is one conversation in a git repository whose src/api/ a rule
// governs, with stamps of its own.
type hintSession struct {
	t     *testing.T
	base  string
	host  string
	agent string
	calls int
}

func newHintSession(t *testing.T) *hintSession {
	t.Helper()
	for _, dir := range []*func() string{&toolStampDir, &fileHintDir, &sessionMarkDir} {
		state, prev := t.TempDir(), *dir
		*dir = func() string { return state }
		t.Cleanup(func() { *dir = prev })
	}
	s := &hintSession{t: t, base: setupArchcoreDir(t), host: "claude-code"}
	writeAlignmentHandlerDoc(t, s.base, "knowledge/api.rule.md", "API Rule", "Applies to src/api/ code.")
	writeAlignmentHandlerDoc(t, s.base, "knowledge/all.rule.md", "Pathless Rule", "Applies everywhere.")
	s.write("src/api/old.go", time.Hour)
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-qm", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", s.base}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return s
}

// write changes a file as of age ago.
func (s *hintSession) write(rel string, age time.Duration) {
	s.t.Helper()
	path := filepath.Join(s.base, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(time.Now().String()), 0o644); err != nil {
		s.t.Fatal(err)
	}
	at := time.Now().Add(-age)
	if err := os.Chtimes(path, at, at); err != nil {
		s.t.Fatal(err)
	}
}

func (s *hintSession) request(tool string, input, extra map[string]any) hookRequest {
	s.t.Helper()
	s.calls++
	payload := map[string]any{
		"session_id": "s1", "tool_use_id": s.calls, "tool_name": tool, "tool_input": input, "agent_id": s.agent,
	}
	for k, v := range extra {
		payload[k] = v
	}
	data, err := json.Marshal(payload)
	if err != nil {
		s.t.Fatal(err)
	}
	return reqFor(s.t, s.host, s.base, string(data))
}

func (s *hintSession) edit(rel string) string {
	return preToolUseHandler(bg(), s.request("Edit", map[string]any{"file_path": rel}, nil)).context
}

func (s *hintSession) bash() string {
	return postToolUseHandler(bg(), s.request("Bash", map[string]any{"command": "make"}, map[string]any{"duration_ms": 1000})).context
}

func (s *hintSession) start(source string) {
	sessionStartHandler("test")(bg(), s.request("", nil, map[string]any{"source": source}))
}

func TestFileHint_OncePerFileUntilTheContextIsLost(t *testing.T) {
	s := newHintSession(t)
	if !strings.Contains(s.edit("src/api/old.go"), "Read these before editing src/api/old.go") {
		t.Fatal("the first edit must show the hint")
	}
	if got := s.edit(filepath.Join(s.base, "src/api/old.go")); got != "" {
		t.Errorf("a second edit of the file, by absolute path, repeated the hint:\n%s", got)
	}
	if s.edit("src/api/new.go") == "" {
		t.Error("another file must get its own hint")
	}
	s.agent = "sub-1"
	if s.edit("src/api/old.go") == "" {
		t.Error("a subagent has not seen the hint of the main conversation")
	}
	s.agent = ""
	s.start("resume")
	if got := s.edit("src/api/old.go"); got != "" {
		t.Errorf("resume keeps the context, yet the hint repeated:\n%s", got)
	}
	s.start("compact")
	if s.edit("src/api/old.go") == "" {
		t.Error("after compaction the hint must show again")
	}
}

// TestFileHint_RepeatsWithoutACompactionSignal: a host that never reports a
// compaction would lose a hint shown once.
func TestFileHint_RepeatsWithoutACompactionSignal(t *testing.T) {
	s := newHintSession(t)
	s.host = "cursor"
	for range 2 {
		if s.edit("src/api/old.go") == "" {
			t.Error("the hint must show on every edit")
		}
	}
}

func TestShellHint_NamesTheFilesTheCommandChanged(t *testing.T) {
	s := newHintSession(t)
	s.write("src/api/dirty.go", time.Minute) // dirty before the command ran
	if got := s.bash(); got != "" {
		t.Errorf("a command that changed nothing got a hint:\n%s", got)
	}

	s.write("src/api/old.go", 0)
	s.write("src/api/new dir/файл.go", 0)
	got := s.bash()
	for _, want := range []string{"src/api/old.go changed.", "src/api/new dir/файл.go changed.", "API Rule"} {
		if !strings.Contains(got, want) {
			t.Errorf("hint lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "dirty.go") {
		t.Errorf("a file changed before the command was named:\n%s", got)
	}
	if n := strings.Count(got, "Pathless Rule"); n != 1 {
		t.Errorf("the general rules appear %d times, want 1:\n%s", n, got)
	}

	s.write("src/api/old.go", 0)
	if got := s.bash() + s.edit("src/api/old.go"); got != "" {
		t.Errorf("a file already named was named again:\n%s", got)
	}
}

func TestShellHint_CoversAFailedCommandThroughTheNextCall(t *testing.T) {
	s := newHintSession(t)
	s.bash()
	s.write("src/api/old.go", 0)
	time.Sleep(20 * time.Millisecond) // the failed call reports through no post event
	if !strings.Contains(s.bash(), "src/api/old.go changed.") {
		t.Error("the change of a failed command was lost")
	}
}

func TestShellHint_BoundsAndSilence(t *testing.T) {
	s := newHintSession(t)
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		s.write("src/api/"+name+".go", 0)
	}
	s.write(".archcore/knowledge/other.doc.md", 0)
	got := s.bash()
	if n := strings.Count(got, " changed. Read these"); n != maxChangedHints {
		t.Errorf("%d hints, want %d:\n%s", n, maxChangedHints, got)
	}
	if !strings.Contains(got, "2 more changed files not checked") {
		t.Errorf("the remainder is not stated:\n%s", got)
	}

	t.Setenv("ARCHCORE_DISABLE_INJECTION", "1")
	s.write("src/api/z.go", 0)
	if got := s.bash(); got != "" {
		t.Errorf("injection is disabled, got:\n%s", got)
	}
	t.Setenv("ARCHCORE_DISABLE_INJECTION", "")
	s.host = "codex-cli"
	if got := s.bash(); got != "" {
		t.Errorf("Codex edits through apply_patch, got a shell hint:\n%s", got)
	}
}
