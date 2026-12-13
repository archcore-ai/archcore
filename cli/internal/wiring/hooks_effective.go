package wiring

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"archcore-cli/internal/agents"
	"archcore-cli/internal/xdg"

	"github.com/pelletier/go-toml/v2"
)

// Effective-state reporting: say what was written, then whether it can take
// effect, and name the fix when it cannot.

// DescribeEffectiveHooks returns what the user needs to know about hooks just
// written for one agent. An empty result means the wiring works as installed.
//
// Nothing here depends on the other agents, so a caller installing several
// reports the plugin overlap separately (DescribePluginConflict) rather than
// repeating it per agent.
func DescribeEffectiveHooks(baseDir string, id agents.AgentID) []string {
	// Only hosts with a documented limitation have a note; the rest return nil, which is the default arm.
	//exhaustive:ignore
	switch id {
	case agents.CodexCLI:
		return codexHookNotes()
	case agents.Copilot:
		notes := []string{
			"Copilot: pre-write context injection is unavailable — its preToolUse event carries only a permission decision, so the write guard runs but the code-alignment hint does not.",
		}
		// Copilot reads .claude/settings.json too, so in a repository wired for
		// both hosts one event can start two processes.
		if CarriesArchcoreHooks(baseDir, agents.ClaudeCode) {
			notes = append(notes,
				"Copilot also reads .claude/settings.json, which carries archcore hooks for Claude Code in this project. Copilot therefore runs the hook twice per event: once in its own dialect and once in Claude Code's, which it ignores. Expect duplicate output, not a wrong verdict.")
		}
		return notes
	case agents.GeminiCLI:
		return []string{
			"Gemini CLI: tool events (BeforeTool / AfterTool) are wired from the published reference and not yet confirmed against a running host.",
		}
	}
	return nil
}

// DescribePluginConflict reports an installed Archcore plugin whose own hooks
// may fire alongside these, or "" when none is found. It describes the machine,
// not one agent, so a caller installing several reports it once.
func DescribePluginConflict() string {
	p, found := detectInstalledPlugin()
	if !found {
		return ""
	}
	return fmt.Sprintf(
		"An Archcore plugin is installed (%s). Until it is updated, its own hooks and these may both fire and you will see duplicated context. Updating the plugin resolves it.", p)
}

// DescribeSelfCausedPluginConflict reports the same overlap for a run that
// installed or updated the plugin itself, or "" when none is found —
// plugin-delivery.spec §15.
//
// The sentence above is false right after this surface acted: the plugin is the
// current one, so "until it is updated" points the user at work that is already
// done. What remains is the host session that started before the plugin
// changed, and the action that ends it is a restart, not an update.
//
// It is a sibling rather than a parameter on DescribePluginConflict because the
// two have different callers with different obligations. Requirement 4 of
// plugin-cli-compatibility.rule binds the original wording for `doctor` and
// `hooks install`, which detect a plugin this process did not touch, and those
// callers must not change.
func DescribeSelfCausedPluginConflict() string {
	p, found := detectInstalledPlugin()
	if !found {
		return ""
	}
	return fmt.Sprintf(
		"The Archcore plugin is installed and current (%s). Its own hooks and these may both fire in the session that is already open, so expect duplicated context there. Restart the host session to clear it.", p)
}

// codexHookNotes reports the three conditions that can leave a written Codex
// config inert.
func codexHookNotes() []string {
	var notes []string

	if !codexRunsHooks {
		notes = append(notes,
			"Codex CLI: hooks are written but will not run — Codex does not support hooks on Windows.")
		return notes
	}

	switch state, err := codexHooksSetting(); {
	case err != nil:
		notes = append(notes, "Codex CLI: hooks are written. Treat them as inactive because the hooks setting could not be read. Repair config.toml, then run `codex features list`. If hooks are disabled, run `codex --enable hooks`.")
	case state == "false":
		notes = append(notes, "Codex CLI: hooks are written but disabled in your user config. Set hooks = true under [features] or run `codex --enable hooks`.")
	case state == "":
		notes = append(notes, "Codex CLI: hooks are written without an explicit hooks setting. Treat them as inactive until `codex features list` confirms they are enabled. If disabled, run `codex --enable hooks`.")
	}
	notes = append(notes,
		"Codex CLI: trust the project's .codex/ layer and approve the hooks in `/hooks` before using them.")
	return notes
}

func codexHooksSetting() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locating Codex config: %w", err)
	}
	data, err := os.ReadFile(filepath.Join(xdg.HostConfigDir("CODEX_HOME", filepath.Join(home, ".codex")), "config.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading Codex config: %w", err)
	}

	var cfg map[string]any
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return "", fmt.Errorf("parsing Codex config: %w", err)
	}
	features, ok := cfg["features"].(map[string]any)
	if !ok && cfg["features"] != nil {
		return "", errors.New("reading Codex features: expected a table")
	}
	for _, key := range []string{"hooks", "codex_hooks"} {
		if raw, found := features[key]; found {
			value, ok := raw.(bool)
			if !ok {
				return "", fmt.Errorf("reading Codex features.%s: expected boolean", key)
			}
			return strconv.FormatBool(value), nil
		}
	}
	return "", nil
}

// pluginInstallDirs are the caches the Archcore plugin installs into, per host.
// env names the variable that relocates the host's home directory, if any.
var pluginInstallDirs = []struct{ env, home, cache string }{
	{"CLAUDE_CONFIG_DIR", ".claude", "plugins"},
	{"", ".cursor", "plugins"},
	{"CODEX_HOME", ".codex", "plugins"},
	{"", ".copilot", "installed-plugins"},
}

const (
	// pluginScanDepth is how far below an install root to look. Hosts nest a
	// checkout as cache/<marketplace>/<plugin>/<version>, so a depth-1 scan sees
	// only "cache" and never fires.
	pluginScanDepth = 3
	// pluginScanBudget bounds the walk. The notice is informational, so a large
	// cache must cost a miss rather than real time on a path that runs during
	// `hooks install` and `doctor`.
	pluginScanBudget = 400
)

// detectInstalledPlugin looks for an installed Archcore plugin. Detection is
// best-effort and informational only: a miss costs a missing notice, never a
// change in what the CLI writes. Gating behavior on it would make the CLI
// depend on the layout of someone else's cache.
func detectInstalledPlugin() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	budget := pluginScanBudget
	for _, d := range pluginInstallDirs {
		root := filepath.Join(xdg.HostConfigDir(d.env, filepath.Join(home, d.home)), d.cache)
		if found, ok := scanForPlugin(root, d.home+"/"+d.cache, pluginScanDepth, &budget); ok {
			return found, true
		}
	}
	return "", false
}

// scanForPlugin walks up to depth levels below root, returning the display path
// of the first directory whose name names archcore.
func scanForPlugin(root, display string, depth int, budget *int) (string, bool) {
	if depth == 0 || *budget <= 0 {
		return "", false
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		if *budget <= 0 {
			return "", false
		}
		*budget--
		if !e.IsDir() {
			continue
		}
		child := filepath.Join(display, e.Name())
		if strings.Contains(strings.ToLower(e.Name()), "archcore") {
			return child, true
		}
		if found, ok := scanForPlugin(filepath.Join(root, e.Name()), child, depth-1, budget); ok {
			return found, true
		}
	}
	return "", false
}
