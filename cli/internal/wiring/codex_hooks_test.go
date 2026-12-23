package wiring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
			start := time.Now()
			notes := codexHookNotes(t.Context(), t.TempDir())
			if len(notes) != 1 || !strings.Contains(notes[0], "trust the project's .codex/ layer") {
				t.Errorf("notes = %q, want the generic trust line", notes)
			}
			if took := time.Since(start); took > codexQueryTimeout+3*time.Second {
				t.Errorf("took %s, past the %s bound", took, codexQueryTimeout)
			}
		})
	}
}

func TestDescribeCodexPluginHooks(t *testing.T) {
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
	note := DescribeCodexPluginHooks(t.Context(), t.TempDir())
	for _, w := range []string{"do not run", "/hooks", "archcore hooks install --agent codex-cli"} {
		if !strings.Contains(note, w) {
			t.Errorf("note %q lacks %q", note, w)
		}
	}

	seed(t, false)
	fakeCodex(t, pluginModified)
	if note := DescribeCodexPluginHooks(t.Context(), t.TempDir()); note != "" {
		t.Errorf("no plugin installed: note = %q, want none", note)
	}
	for name, answer := range map[string]string{
		"approved":     codexListing("plugin", id, "bin/x", "trusted", "true", codexHookEvents...),
		"none listed":  codexListing("project", "", "archcore hooks codex-cli x", "untrusted", "true", codexHookEvents...),
		"unanswerable": `exit 1`,
	} {
		seed(t, true)
		fakeCodex(t, answer)
		if note := DescribeCodexPluginHooks(t.Context(), t.TempDir()); note != "" {
			t.Errorf("%s: note = %q, want none", name, note)
		}
	}
}
