package wiring

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"archcore-cli/internal/jsonfile"
	"archcore-cli/internal/xdg"

	orderedmap "github.com/wk8/go-ordered-map/v2"
)

// The hooks of the Codex plugin live in the user's own hooks file, because
// Codex ends the approval of a plugin hook with every plugin update and keeps
// the approval of a user hook — codex-hooks-live-in-the-user-config.adr.

// codexConfigDir is the directory Codex reads its user config from.
func codexConfigDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locating the Codex config: %w", err)
	}
	return xdg.HostConfigDir("CODEX_HOME", filepath.Join(home, ".codex")), nil
}

func codexUserHooksPath() (string, error) {
	dir, err := codexConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "hooks.json"), nil
}

// InstallCodexUserHooks writes the Archcore hooks into the user's Codex hooks
// file. Codex keys an approval by the position of the entry, so a new entry
// goes last and leaves every other approval in place.
func InstallCodexUserHooks() error {
	if !codexRunsHooks {
		return nil
	}
	path, err := codexUserHooksPath()
	if err != nil {
		return err
	}
	return installHookEvents(codexHookSpec("Codex CLI, all projects", path))
}

// emptyCodexGroup holds the position of a removed entry.
var emptyCodexGroup = json.RawMessage(`{"hooks":[]}`)

// RemoveCodexUserHooks takes back what InstallCodexUserHooks wrote and reports
// whether there was anything. An entry with another tool's entry behind it
// leaves an empty group, so that tool keeps its position and its approval.
func RemoveCodexUserHooks() (bool, error) {
	path, err := codexUserHooksPath()
	if err != nil {
		return false, err
	}
	doc, err := jsonfile.Read(path) // no backup: an unreadable file has nothing to take back
	if err != nil {
		return false, err
	}
	hooks := orderedmap.New[string, []json.RawMessage]()
	if err := jsonfile.UnmarshalSection(doc, "hooks", hooks); err != nil {
		return false, err
	}

	removed := false
	for pair := hooks.Oldest(); pair != nil; pair = pair.Next() {
		entries := pair.Value
		for i := len(entries) - 1; i >= 0; i-- {
			if !isArchcoreGroup(entries[i]) {
				continue
			}
			removed = true
			if i == len(entries)-1 {
				entries = entries[:i]
			} else {
				entries[i] = emptyCodexGroup
			}
		}
		pair.Value = entries
	}
	if !removed {
		return false, nil
	}
	data, err := json.Marshal(hooks)
	if err != nil {
		return false, fmt.Errorf("marshaling hooks section: %w", err)
	}
	doc.Set("hooks", json.RawMessage(data))
	return true, jsonfile.SaveDoc(path, doc)
}

// isArchcoreGroup reports whether every command of a matcher group is ours. A
// group the user merged by hand holds another hook too and stays.
func isArchcoreGroup(entry json.RawMessage) bool {
	var group struct {
		Hooks []hookEntry `json:"hooks"`
	}
	if json.Unmarshal(entry, &group) != nil || len(group.Hooks) == 0 {
		return false
	}
	for _, h := range group.Hooks {
		if !isArchcoreHookCommand(h.Command) {
			return false
		}
	}
	return true
}

// carriesCodexUserHooks reports whether the user's hooks file names an Archcore
// hook. Advisory read: an unreadable file only costs a note.
func carriesCodexUserHooks() bool {
	path, err := codexUserHooksPath()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(path)
	return err == nil && strings.Contains(string(data), archcoreHookMarker)
}
