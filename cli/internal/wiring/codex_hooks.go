package wiring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Codex skips a hook the user has not approved and reports nothing, so the only
// reliable answer to "do these hooks run?" is Codex's own hook listing —
// report-effective-hook-state.rule §4.

// codexQueryTimeout bounds one exchange with the Codex app server. It protects
// the wait of `doctor` and `hooks install`; codex 0.180.0 answered in 0.1–0.3 s.
// A variable only so tests outwait a loaded machine; production never reassigns it.
var codexQueryTimeout = 3 * time.Second

// codexQueryWaitDelay bounds how long Wait blocks on pipes a grandchild of the
// codex launcher still holds, so the timeout above stays a bound.
const codexQueryWaitDelay = 100 * time.Millisecond

// maxCodexAnswer bounds the listing kept in memory; its size grows with the
// hooks the user configured, which this process does not control.
const maxCodexAnswer = 4 << 20

// codexPluginHookPrefix opens the plugin id of every hook the Archcore plugin
// ships, whichever marketplace delivered it.
const codexPluginHookPrefix = "archcore@"

// codexHookEvents are the events archcore registers on Codex, in Codex's spelling.
var codexHookEvents = []string{"sessionStart", "preToolUse", "postToolUse"}

// codexHook is one entry of the hooks/list answer. The struct reads a wire
// format Codex owns, so unknown fields and values pass through.
type codexHook struct {
	EventName   string `json:"eventName"`
	Command     string `json:"command"`
	Source      string `json:"source"`
	PluginID    string `json:"pluginId"`
	Enabled     bool   `json:"enabled"`
	TrustStatus string `json:"trustStatus"`
}

func (h codexHook) fromPlugin() bool { return strings.HasPrefix(h.PluginID, codexPluginHookPrefix) }

func (h codexHook) fromUser() bool { return h.Source == "user" && h.isArchcore() }

func (h codexHook) isArchcore() bool {
	return h.fromPlugin() || strings.Contains(h.Command, archcoreHookMarker)
}

func (h codexHook) approved() bool { return h.TrustStatus == "trusted" || h.TrustStatus == "managed" }

// listCodexHooks asks Codex which hooks it sees for a session in baseDir.
func listCodexHooks(ctx context.Context, baseDir string) ([]codexHook, error) {
	bin, err := exec.LookPath("codex")
	if err != nil {
		return nil, fmt.Errorf("locating codex: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, codexQueryTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, bin, "app-server")
	cmd.WaitDelay = codexQueryWaitDelay
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("opening codex stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("opening codex stdout: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting codex app-server: %w", err)
	}
	// The npm launcher starts the real binary as a child, so killing the launcher
	// leaves the pipe open and the read below blocked.
	stop := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer func() {
		stop()
		// Codex drops an unanswered request when stdin closes and exits on it.
		_ = stdin.Close()
		_ = cmd.Wait()
	}()

	requests := json.NewEncoder(stdin)
	for _, req := range []map[string]any{
		{"id": 1, "method": "initialize", "params": map[string]any{
			"clientInfo": map[string]string{"name": "archcore", "version": "0"},
		}},
		{"method": "initialized"},
		{"id": 2, "method": "hooks/list", "params": map[string]any{"cwds": []string{baseDir}}},
	} {
		if err := requests.Encode(req); err != nil {
			return nil, fmt.Errorf("asking codex for its hooks: %w", err)
		}
	}
	return readCodexHooks(stdout)
}

const codexDisabledNote = "Codex CLI: hooks are written but disabled in your user config. Set hooks = true under [features] or run `codex --enable hooks`."

var errCodexNoListing = errors.New("codex returned no hook listing")

// readCodexHooks reads the answer to request 2, past every other message.
func readCodexHooks(r io.Reader) ([]codexHook, error) {
	messages := json.NewDecoder(io.LimitReader(r, maxCodexAnswer))
	for {
		var msg struct {
			ID     any `json:"id"`
			Result struct {
				Data []struct {
					Hooks []codexHook `json:"hooks"`
				} `json:"data"`
			} `json:"result"`
		}
		if err := messages.Decode(&msg); err != nil {
			return nil, fmt.Errorf("reading the codex hook listing: %w", err)
		}
		if msg.ID != float64(2) {
			continue
		}
		if len(msg.Result.Data) == 0 {
			return nil, errCodexNoListing // a Codex without hooks/list answers with an error object
		}
		return msg.Result.Data[0].Hooks, nil
	}
}

// codexProjectNote says why no Archcore hook runs for an event in a wired
// project, or "" when every event has one. An approved plugin hook covers an
// event whose project hook still waits: the user gets the context either way.
func codexProjectNote(hooks []codexHook) string {
	hooks = slices.DeleteFunc(slices.Clone(hooks), func(h codexHook) bool { return !h.isArchcore() })
	idle := idleCodexEvents(hooks)
	if len(idle) == 0 {
		return ""
	}
	listed := slices.ContainsFunc(hooks, func(h codexHook) bool { return !h.fromPlugin() })
	if !listed {
		if codexHooksDisabled() {
			return codexDisabledNote
		}
		return "Codex CLI: hooks are written, but Codex does not load them. Trust this project in Codex, check that `codex features list` shows hooks as true, then approve the Archcore hooks in `/hooks`."
	}
	return "Codex CLI: Archcore hooks do not run (" + strings.Join(idle, ", ") + "). " + codexRemedy(hooks, idle, codexProjectInstall)
}

// idleCodexEvents returns the archcore events for which no hook in hooks runs.
func idleCodexEvents(hooks []codexHook) []string {
	return slices.DeleteFunc(slices.Clone(codexHookEvents), func(event string) bool {
		return slices.ContainsFunc(hooks, func(h codexHook) bool {
			return h.EventName == event && h.Enabled && h.approved()
		})
	})
}

// codexRemedy names the step that makes idle events run; install is the command
// that writes the hooks an event still lacks.
func codexRemedy(hooks []codexHook, idle []string, install string) string {
	waits := func(match func(codexHook) bool) bool {
		return slices.ContainsFunc(hooks, func(h codexHook) bool {
			return slices.Contains(idle, h.EventName) && match(h)
		})
	}
	switch {
	case waits(func(h codexHook) bool { return h.Enabled && !h.approved() }):
		return "Codex waits for your approval: open Codex in this project, run `/hooks`, and approve them."
	case waits(func(h codexHook) bool { return !h.Enabled }):
		return "They are switched off: open Codex in this project, run `/hooks`, and enable them."
	}
	return "Run `" + install + "` to write the missing ones."
}

// codexHooksDisabled explains a listing without Archcore hooks. An unreadable
// config explains nothing, so it reads as not disabled (advisory).
func codexHooksDisabled() bool {
	state, err := codexHooksSetting()
	return err == nil && state == "false"
}

// DescribeCodexGlobalHooks reports the hooks Codex should run in every project
// and does not: those in the user's hooks file, else those of the plugin. It
// returns "" when every event has a running Archcore hook in baseDir, or when
// the machine has neither — report-effective-hook-state.rule §10.
//
// A plugin hook is approved by a hash of the whole plugin, so each plugin
// update ends the approval. A user hook is approved by its own declaration and
// keeps it (observed on codex 0.180.0).
func DescribeCodexGlobalHooks(ctx context.Context, baseDir string) string {
	return codexGlobalNote(ctx, baseDir, codexHook.isArchcore)
}

// DescribeCodexUserHooks reports the hooks in the user's hooks file that Codex
// does not run, right after they were written. A plugin hook that runs today
// does not cover them: the next plugin update ends its approval —
// report-effective-hook-state.rule §11a.
func DescribeCodexUserHooks(ctx context.Context, baseDir string) string {
	return codexGlobalNote(ctx, baseDir, codexHook.fromUser)
}

// codexGlobalNote names the events for which no hook accepted by counts runs.
func codexGlobalNote(ctx context.Context, baseDir string, counts func(codexHook) bool) string {
	if !codexRunsHooks || !codexPluginInstalled() && !carriesCodexUserHooks() {
		return ""
	}
	hooks, err := listCodexHooks(ctx, baseDir)
	if errors.Is(err, exec.ErrNotFound) {
		return ""
	}
	if err != nil {
		return "Codex CLI: could not check whether the Archcore hooks run. Open Codex, run `/hooks`, and approve them if they wait."
	}
	hooks = slices.DeleteFunc(hooks, func(h codexHook) bool { return !h.isArchcore() })
	idle := idleCodexEvents(slices.DeleteFunc(slices.Clone(hooks), func(h codexHook) bool { return !counts(h) }))
	if len(idle) == 0 {
		return ""
	}
	events := strings.Join(idle, ", ")
	if user := slices.DeleteFunc(slices.Clone(hooks), func(h codexHook) bool { return !h.fromUser() }); len(user) > 0 {
		return "Codex CLI: the Archcore hooks in your user hooks.json do not run (" + events + "). " +
			codexRemedy(user, idle, codexUserInstall) + " One approval covers every project and survives plugin updates. If Codex later asks about the plugin's own copies, you can skip that."
	}
	if !slices.ContainsFunc(hooks, codexHook.fromPlugin) {
		if codexHooksDisabled() {
			return "Codex CLI: Archcore is installed, but hooks are disabled in your user config. Set hooks = true under [features] or run `codex --enable hooks`."
		}
		return "" // the plugin is switched off in Codex, which is the user's choice
	}
	return "Codex CLI: hooks of the Archcore plugin do not run (" + events + "), and each plugin update ends their approval. " +
		"To approve once for every project, run `" + codexUserInstall + "`, then open Codex, run `/hooks`, and approve the Archcore hooks."
}

const (
	codexProjectInstall = "archcore hooks install --agent codex-cli"
	codexUserInstall    = "archcore plugin install --agent codex-cli"
)

func codexPluginInstalled() bool {
	dir, err := codexConfigDir()
	if err != nil {
		return false
	}
	budget := pluginScanBudget
	_, found := scanForPlugin(filepath.Join(dir, "plugins"), "", pluginScanDepth, &budget)
	return found
}

// codexHookNotes reports what keeps a written Codex config inert. Codex's own
// listing decides; the generic notes stand in when Codex gives no answer.
func codexHookNotes(ctx context.Context, baseDir string) []string {
	if !codexRunsHooks {
		return []string{"Codex CLI: hooks are written but will not run — Codex does not support hooks on Windows."}
	}

	// Advisory read: without an answer the generic notes below stand.
	if hooks, err := listCodexHooks(ctx, baseDir); err == nil {
		if note := codexProjectNote(hooks); note != "" {
			return []string{note}
		}
		return nil
	}

	var notes []string
	switch state, err := codexHooksSetting(); {
	case err != nil:
		notes = append(notes, "Codex CLI: hooks are written. Treat them as inactive because the hooks setting could not be read. Repair config.toml, then run `codex features list`. If hooks are disabled, run `codex --enable hooks`.")
	case state == "false":
		notes = append(notes, codexDisabledNote)
	case state == "":
		notes = append(notes, "Codex CLI: hooks are written without an explicit hooks setting. Treat them as inactive until `codex features list` confirms they are enabled. If disabled, run `codex --enable hooks`.")
	}
	return append(notes,
		"Codex CLI: trust the project's .codex/ layer and approve the hooks in `/hooks` before using them.")
}
