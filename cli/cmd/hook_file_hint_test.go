package cmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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
	id    string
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
	s := &hintSession{t: t, base: setupArchcoreDir(t), host: "claude-code", id: "s1"}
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
		"session_id": s.id, "tool_use_id": strconv.Itoa(s.calls), "tool_name": tool, "tool_input": input, "agent_id": s.agent,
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
	for _, source := range []string{"compact", "clear"} {
		s.start(source)
		if s.edit("src/api/old.go") == "" {
			t.Errorf("after %s the hint must show again", source)
		}
	}
	s.id = "s2"
	if s.edit("src/api/old.go") == "" {
		t.Error("another conversation has not seen the hint")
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
	if strings.Index(got, "Pathless Rule") < strings.LastIndex(got, "API Rule") {
		t.Errorf("a general rule stands before the rules of a changed file:\n%s", got)
	}

	s.write("src/api/old.go", 0)
	if got := s.bash() + s.edit("src/api/old.go"); got != "" {
		t.Errorf("a file already named was named again:\n%s", got)
	}
}

func TestShellHint_CoversAFailedCommandThroughTheNextCall(t *testing.T) {
	s := newHintSession(t)
	s.bash()
	marks, err := filepath.Glob(filepath.Join(sessionMarkDir(), "*"))
	if err != nil || len(marks) == 0 {
		t.Fatalf("no mark of the first call: %v", err)
	}
	for _, m := range marks {
		at := time.Now().Add(-time.Hour)
		if err := os.Chtimes(m, at, at); err != nil {
			t.Fatal(err)
		}
	}
	s.write("src/api/old.go", 10*time.Minute) // the failed call reports through no post event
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

// TestShellHint_FirstWindowCoversTheWholeCommand: no earlier call marks the
// start, so the reported duration does.
func TestShellHint_FirstWindowCoversTheWholeCommand(t *testing.T) {
	s := newHintSession(t)
	s.write("src/api/old.go", 5*time.Minute)
	req := s.request("Bash", map[string]any{"command": "make"}, map[string]any{"duration_ms": 600000})
	if got := postToolUseHandler(bg(), req).context; !strings.Contains(got, "src/api/old.go changed.") {
		t.Errorf("a file written early in a long command was lost:\n%s", got)
	}
}

// TestShellHint_OneAnswerPerCall: the plugin and the project config can both
// register the hook, and one call must not be answered twice.
func TestShellHint_OneAnswerPerCall(t *testing.T) {
	s := newHintSession(t)
	req := s.request("Bash", map[string]any{"command": "make"}, map[string]any{"duration_ms": 1000})
	s.write("src/api/old.go", 0)
	if postToolUseHandler(bg(), req).context == "" {
		t.Fatal("the first registration must answer")
	}
	s.write("src/api/later.go", 0) // the second registration would find work of its own
	if got := postToolUseHandler(bg(), req).context; got != "" {
		t.Errorf("the second registration answered too:\n%s", got)
	}
}

func TestShellHint_StopsAtItsTimeBudget(t *testing.T) {
	prev := changedHintBudget
	changedHintBudget = 0
	t.Cleanup(func() { changedHintBudget = prev })
	s := newHintSession(t)
	s.write("src/api/old.go", 0)
	if got := s.bash(); !strings.Contains(got, "1 more changed files not checked") {
		t.Errorf("a spent budget must leave only the count:\n%s", got)
	}
}

// TestShellHint_KeepsTheWindowWhenGitFails: a listing that failed must not
// close the window over changes nobody named.
func TestShellHint_KeepsTheWindowWhenGitFails(t *testing.T) {
	s := newHintSession(t)
	s.write("src/api/old.go", 0)
	hidden := filepath.Join(s.base, ".git-off")
	if err := os.Rename(filepath.Join(s.base, ".git"), hidden); err != nil {
		t.Fatal(err)
	}
	if got := s.bash(); got != "" {
		t.Fatalf("without git there is nothing to list, got:\n%s", got)
	}
	if marks, err := os.ReadDir(sessionMarkDir()); err != nil || len(marks) != 0 {
		t.Errorf("a failed listing closed the window: %v, %v", marks, err)
	}
}

func TestShellHint_GeneralRulesOfANestedProject(t *testing.T) {
	s := newHintSession(t)
	writeAlignmentHandlerDoc(t, filepath.Join(s.base, "pkg/x"), "knowledge/nested.rule.md", "Nested Rule", "Applies everywhere here.")
	s.write("src/api/old.go", 0)
	s.bash()
	s.write("pkg/x/src/b.go", 0)
	if got := s.bash(); !strings.Contains(got, "Nested Rule") {
		t.Errorf("the general rule of the nested project was lost:\n%s", got)
	}
}

// TestShellHint_GeneralRulesTakeNoFileSlot: files that only general rules cover
// show those rules once and leave the three hints to files a rule names.
func TestShellHint_GeneralRulesTakeNoFileSlot(t *testing.T) {
	s := newHintSession(t)
	for _, rel := range []string{"a/x.txt", "b/x.txt", "c/x.txt", "d/x.txt", "src/api/old.go"} {
		s.write(rel, 0)
	}
	got := s.bash()
	if !strings.Contains(got, "src/api/old.go changed.") || strings.Contains(got, "a/x.txt changed.") {
		t.Errorf("the hint must name only the file a rule names:\n%s", got)
	}
	if n := strings.Count(got, "Pathless Rule"); n != 1 {
		t.Errorf("the general rules appear %d times, want 1:\n%s", n, got)
	}
}

// TestShellHint_NamesEveryChangedArea: in plain path order the three hints went
// to the first directory, and a change in a second one was never named.
func TestShellHint_NamesEveryChangedArea(t *testing.T) {
	s := newHintSession(t)
	writeAlignmentHandlerDoc(t, s.base, "knowledge/web.rule.md", "Web Rule", "Applies to web/ code.")
	for _, rel := range []string{"src/api/a.go", "src/api/b.go", "src/api/c.go", "web/panel.ts"} {
		s.write(rel, 0)
	}
	if got := s.bash(); !strings.Contains(got, "web/panel.ts changed.") || !strings.Contains(got, "Web Rule") {
		t.Errorf("the second area is not named:\n%s", got)
	}
}

// TestShellHint_ChecksADocumentTheShellWrote: the write guard does not see a
// shell write, so a broken document is reported after it.
func TestShellHint_ChecksADocumentTheShellWrote(t *testing.T) {
	s := newHintSession(t)
	s.write(".archcore/knowledge/broken.adr.md", 0)
	if got := s.bash(); !strings.Contains(got, "[Archcore Validation]") || !strings.Contains(got, "broken.adr.md") {
		t.Errorf("a document written through the shell was not checked:\n%s", got)
	}
	if got := s.bash(); got != "" {
		t.Errorf("an unchanged document was reported again:\n%s", got)
	}
}
