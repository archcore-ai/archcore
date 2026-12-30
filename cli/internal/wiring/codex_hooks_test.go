package wiring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"archcore-cli/internal/agents"
)

// fakeCodex puts a codex on PATH that answers hooks/list with answer once it
// has read the three requests, as the real app server does. A real child
// process holds the pipe, so the timeout path is exercised too.
func fakeCodex(t *testing.T, answer string) {
	t.Helper()
	if !codexRunsHooks {
		t.Skip("the fake codex is a #!/bin/sh script")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\nread a; read b; read c\n" +
		"case \"$c\" in *hooks/list*) ;; *) exit 1 ;; esac\n" +
		"echo '{\"id\":1,\"result\":{}}'\necho '{\"method\":\"status/changed\",\"params\":{}}'\n" + answer + "\n"
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"/usr/bin:/bin")
	setCodexQueryTimeout(t, time.Minute) // a loaded machine starts the script late
}

func setCodexQueryTimeout(t *testing.T, limit time.Duration) {
	t.Helper()
	prev := codexQueryTimeout
	codexQueryTimeout = limit
	t.Cleanup(func() { codexQueryTimeout = prev })
}

// codexListing renders the answer for one hook per event, all from one source.
func codexListing(source, pluginID, command, trust string, enabled string, events ...string) string {
	var hooks []string
	for _, e := range events {
		hooks = append(hooks, `{"eventName":"`+e+`","command":"`+command+`","source":"`+source+`","pluginId":"`+pluginID+
			`","enabled":`+enabled+`,"trustStatus":"`+trust+`"}`)
	}
	return `echo '{"id":2,"result":{"data":[{"cwd":"/p","hooks":[` + strings.Join(hooks, ",") + `]}]}}'`
}

func TestCodexHookNotes_AskCodex(t *testing.T) {
	const own = "archcore hooks codex-cli x"
	tests := []struct {
		name   string
		answer string
		want   []string // substrings of the one note; none means silence
	}{
		{"approved project hooks are silent", codexListing("project", "", own, "trusted", "true", codexHookEvents...), nil},
		{"approved plugin hooks cover the project", codexListing("plugin", "archcore@archcore-plugins", "bin/x", "managed", "true", codexHookEvents...), nil},
		{"unapproved", codexListing("project", "", own, "untrusted", "true", codexHookEvents...),
			[]string{"do not run (sessionStart, preToolUse, postToolUse)", "/hooks", "approve"}},
		{"changed since approval", codexListing("project", "", own, "modified", "true", "preToolUse"), []string{"approve"}},
		{"switched off", codexListing("project", "", own, "trusted", "false", codexHookEvents...), []string{"switched off", "enable"}},
		{"one event missing", codexListing("project", "", own, "trusted", "true", "sessionStart", "preToolUse"),
			[]string{"do not run (postToolUse)", "archcore hooks install --agent codex-cli"}},
		{"project layer not trusted", codexListing("user", "", "other-tool", "trusted", "true", codexHookEvents...),
			[]string{"does not load them", "Trust this project"}},
		{"another tool's hooks prove nothing", codexListing("project", "", "other-tool", "trusted", "true", codexHookEvents...),
			[]string{"does not load them"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			seedCodexConfig(t, "")
			fakeCodex(t, tt.answer)
			notes := codexHookNotes(t.Context(), t.TempDir())
			if len(tt.want) == 0 {
				if len(notes) != 0 {
					t.Errorf("notes = %q, want none", notes)
				}
				return
			}
			if len(notes) != 1 {
				t.Fatalf("notes = %q, want one line", notes)
			}
			for _, w := range tt.want {
				if !strings.Contains(notes[0], w) {
					t.Errorf("note %q lacks %q", notes[0], w)
				}
			}
		})
	}
}

// TestCodexHookNotes_FallBack: a Codex that cannot answer leaves the generic
// notes, and one that hangs costs the timeout and no more.
func TestCodexHookNotes_FallBack(t *testing.T) {
	for name, answer := range map[string]string{
		"no hooks/list": `echo '{"id":2,"error":{"code":-32601,"message":"unknown"}}'`,
		"garbage":       `echo not-json`,
		"hangs":         `sleep 30`,
	} {
		t.Run(name, func(t *testing.T) {
			seedCodexConfig(t, "features.hooks = true\n")
			fakeCodex(t, answer)
			if name == "hangs" {
				setCodexQueryTimeout(t, 300*time.Millisecond)
			}
			start := time.Now()
			notes := codexHookNotes(t.Context(), t.TempDir())
			if len(notes) != 1 || !strings.Contains(notes[0], "trust the project's .codex/ layer") {
				t.Errorf("notes = %q, want the generic trust line", notes)
			}
			if took := time.Since(start); name == "hangs" && took > 20*time.Second {
				t.Errorf("took %s: the %s timeout did not end the 30 s hang", took, codexQueryTimeout)
			}
		})
	}
}

func TestDescribeCodexGlobalHooks(t *testing.T) {
	const id = "archcore@archcore-plugins"
	pluginModified := codexListing("plugin", id, "bin/x", "modified", "true", codexHookEvents...)
	seed := func(t *testing.T, installed bool) {
		t.Helper()
		seedCodexConfig(t, "")
		if installed {
			dir := filepath.Join(os.Getenv("CODEX_HOME"), "plugins", "cache", "archcore-plugins")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}

	seed(t, true)
	fakeCodex(t, pluginModified)
	note := DescribeCodexGlobalHooks(t.Context(), t.TempDir())
	for _, w := range []string{"do not run", "/hooks", "archcore plugin install --agent codex-cli"} {
		if !strings.Contains(note, w) {
			t.Errorf("note %q lacks %q", note, w)
		}
	}

	seed(t, false)
	fakeCodex(t, pluginModified)
	if note := DescribeCodexGlobalHooks(t.Context(), t.TempDir()); note != "" {
		t.Errorf("no plugin installed: note = %q, want none", note)
	}
	for name, answer := range map[string]string{
		"approved":    codexListing("plugin", id, "bin/x", "trusted", "true", codexHookEvents...),
		"none listed": codexListing("project", "", "archcore hooks codex-cli x", "untrusted", "true", codexHookEvents...),
		"project hooks cover it": `echo '{"id":2,"result":{"data":[{"hooks":[` + strings.Join([]string{
			hookJSON(t, "project", "", "archcore hooks codex-cli x", "trusted"), hookJSON(t, "plugin", id, "bin/x", "modified"),
		}, ",") + `]}]}}'`,
	} {
		seed(t, true)
		fakeCodex(t, answer)
		if note := DescribeCodexGlobalHooks(t.Context(), t.TempDir()); note != "" {
			t.Errorf("%s: note = %q, want none", name, note)
		}
	}

	seed(t, true)
	fakeCodex(t, `exit 1`)
	if note := DescribeCodexGlobalHooks(t.Context(), t.TempDir()); !strings.Contains(note, "could not check") {
		t.Errorf("unanswerable: note = %q, want the generic line", note)
	}
	seed(t, true) // and no codex on PATH
	if note := DescribeCodexGlobalHooks(t.Context(), t.TempDir()); note != "" {
		t.Errorf("no codex: note = %q, want none", note)
	}
	seed(t, true)
	disableCodexHooks(t)
	fakeCodex(t, codexListing("plugin", id, "bin/x", "trusted", "true"))
	if note := DescribeCodexGlobalHooks(t.Context(), t.TempDir()); !strings.Contains(note, "disabled in your user config") {
		t.Errorf("hooks feature off: note = %q, want the disabled feature", note)
	}
}

// hookJSON renders one source's hooks for every event, without the envelope.
func hookJSON(t *testing.T, source, pluginID, command, trust string) string {
	t.Helper()
	_, rest, _ := strings.Cut(codexListing(source, pluginID, command, trust, "true", codexHookEvents...), `"hooks":[`)
	hooks, _, ok := strings.Cut(rest, "]}]}}")
	if !ok {
		t.Fatal("codexListing changed its shape")
	}
	return hooks
}

func disableCodexHooks(t *testing.T) {
	t.Helper()
	dir := os.Getenv("CODEX_HOME")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("features.hooks = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestCodexHookNotes_ListingOutranksUserConfig: a trusted project layer can
// switch hooks on over the user config, and only Codex knows the result.
func TestCodexHookNotes_ListingOutranksUserConfig(t *testing.T) {
	seedCodexConfig(t, "features.hooks = false\n")
	fakeCodex(t, codexListing("project", "", "archcore hooks codex-cli x", "trusted", "true", codexHookEvents...))
	if notes := codexHookNotes(t.Context(), t.TempDir()); len(notes) != 0 {
		t.Errorf("running hooks: notes = %q, want none", notes)
	}
	fakeCodex(t, codexListing("project", "", "", "", "true"))
	if notes := codexHookNotes(t.Context(), t.TempDir()); len(notes) != 1 || !strings.Contains(notes[0], "disabled in your user config") {
		t.Errorf("nothing listed: notes = %q, want the disabled feature", notes)
	}
}

// TestPostToolMatcher_ShellOnClaudeCodeOnly: file-context-resolution.spec §25.
func TestPostToolMatcher_ShellOnClaudeCodeOnly(t *testing.T) {
	for id, want := range map[agents.AgentID]bool{agents.ClaudeCode: true, agents.CodexCLI: false} {
		base := t.TempDir()
		if err := os.Mkdir(filepath.Join(base, ".archcore"), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := InstallHooksForAgent(base, agents.ByID(id)); err != nil {
			t.Fatal(err)
		}
		path, ok := HookConfigPath(base, id)
		if !ok {
			t.Fatalf("%s has no hook config path", id)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(string(data), "^Bash$"); got != want {
			t.Errorf("%s: shell matcher written = %v, want %v:\n%s", id, got, want, data)
		}
	}
}
