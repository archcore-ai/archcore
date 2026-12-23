package wiring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const foreignCodexGroup = `{"matcher":"","hooks":[{"type":"command","command":"other-tool","timeout":5}]}`

func seedCodexUserHooks(t *testing.T, content string) string {
	t.Helper()
	seedCodexConfig(t, "")
	path := filepath.Join(os.Getenv("CODEX_HOME"), "hooks.json")
	if content == "" {
		return path
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// compact drops the layout, so a test compares content and order only.
func compact(s string) string { return strings.Join(strings.Fields(s), "") }

// TestInstallCodexUserHooks_KeepsPositions: Codex keys an approval by the index
// of the entry, so another tool's entry must stay where it is.
func TestInstallCodexUserHooks_KeepsPositions(t *testing.T) {
	if !codexRunsHooks {
		t.Skip("Codex runs no hooks here")
	}
	path := seedCodexUserHooks(t, `{"note":"mine","hooks":{"PreToolUse":[`+foreignCodexGroup+`],"Stop":[`+foreignCodexGroup+`]}}`)
	if err := InstallCodexUserHooks(); err != nil {
		t.Fatal(err)
	}
	first := readString(t, path)
	got := compact(first)
	for _, want := range []string{
		`"note":"mine"`,
		`"PreToolUse":[` + foreignCodexGroup + `,{"matcher":"Write|Edit|apply_patch"`,
		`"Stop":[` + foreignCodexGroup + `]`,
		"archcorehookscodex-clisession-start", "archcorehookscodex-clipost-tool-use",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("hooks.json lacks %s:\n%s", want, first)
		}
	}
	if err := InstallCodexUserHooks(); err != nil {
		t.Fatal(err)
	}
	if again := readString(t, path); again != first {
		t.Errorf("a second install rewrote the file:\n%s", again)
	}
}

func TestRemoveCodexUserHooks(t *testing.T) {
	const own = `{"matcher":"x","hooks":[{"type":"command","command":"archcore hooks codex-cli pre-tool-use"}]}`
	const mixed = `{"hooks":[{"type":"command","command":"archcore hooks codex-cli pre-tool-use"},{"type":"command","command":"other-tool"}]}`
	tests := []struct {
		name, before, after string
		removed             bool
	}{
		{"last entry goes", foreignCodexGroup + "," + own, foreignCodexGroup, true},
		{"an entry with a neighbor behind it keeps the position", own + "," + foreignCodexGroup, `{"hooks":[]},` + foreignCodexGroup, true},
		{"a hand-merged group stays", mixed, mixed, false},
		{"nothing of ours", foreignCodexGroup, foreignCodexGroup, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := seedCodexUserHooks(t, `{"hooks":{"PreToolUse":[`+tt.before+`]}}`)
			removed, err := RemoveCodexUserHooks()
			if err != nil || removed != tt.removed {
				t.Fatalf("RemoveCodexUserHooks() = %v, %v; want %v", removed, err, tt.removed)
			}
			if got, want := compact(readString(t, path)), compact(`{"hooks":{"PreToolUse":[`+tt.after+`]}}`); got != want {
				t.Errorf("hooks.json = %s\nwant %s", got, want)
			}
		})
	}
	t.Run("no file", func(t *testing.T) {
		path := seedCodexUserHooks(t, "")
		if removed, err := RemoveCodexUserHooks(); removed || err != nil {
			t.Errorf("RemoveCodexUserHooks() = %v, %v; want nothing", removed, err)
		}
		if _, err := os.Stat(path); err == nil {
			t.Error("removal created the file")
		}
	})
	t.Run("broken file stays as it is", func(t *testing.T) {
		path := seedCodexUserHooks(t, "{broken")
		if _, err := RemoveCodexUserHooks(); err == nil {
			t.Error("a broken file must be reported")
		}
		if got := readString(t, path); got != "{broken" {
			t.Errorf("the broken file was changed: %s", got)
		}
	})
}

// TestDescribeCodexGlobalHooks_UserHooks: the user's hooks need no plugin, and
// one approval covers the plugin hooks an update switched off.
func TestDescribeCodexGlobalHooks_UserHooks(t *testing.T) {
	if !codexRunsHooks {
		t.Skip("Codex runs no hooks here")
	}
	const own = "archcore hooks codex-cli x"
	list := func(trust, pluginTrust string) string {
		return `echo '{"id":2,"result":{"data":[{"hooks":[` + hookJSON(t, "user", "", own, trust) + "," +
			hookJSON(t, "plugin", "archcore@archcore-plugins", "bin/x", pluginTrust) + `]}]}}'`
	}
	seedCodexUserHooks(t, "")
	if err := InstallCodexUserHooks(); err != nil {
		t.Fatal(err)
	}
	fakeCodex(t, list("untrusted", "modified"))
	note := DescribeCodexGlobalHooks(t.Context(), t.TempDir())
	if !strings.Contains(note, "run `/hooks`, and approve them") || !strings.Contains(note, "survives plugin updates") {
		t.Errorf("waiting user hooks: note = %q", note)
	}
	if notes := codexHookNotes(t.Context(), t.TempDir()); len(notes) != 1 || strings.Contains(notes[0], "Trust this project") {
		t.Errorf("waiting user hooks in a wired project: notes = %q", notes)
	}
	fakeCodex(t, list("untrusted", "trusted"))
	if note := DescribeCodexGlobalHooks(t.Context(), t.TempDir()); note != "" {
		t.Errorf("approved plugin hooks cover the events: note = %q, want none", note)
	}
	if note := DescribeCodexUserHooks(t.Context(), t.TempDir()); !strings.Contains(note, "run `/hooks`, and approve them") {
		t.Errorf("an install beside approved plugin hooks must still ask for the approval: note = %q", note)
	}
	fakeCodex(t, list("trusted", "modified"))
	if note := DescribeCodexUserHooks(t.Context(), t.TempDir()); note != "" {
		t.Errorf("approved user hooks after an install: note = %q, want none", note)
	}
	if note := DescribeCodexGlobalHooks(t.Context(), t.TempDir()); note != "" {
		t.Errorf("approved user hooks: note = %q, want none", note)
	}
}
