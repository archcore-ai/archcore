package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"archcore-cli/internal/agents"
	"archcore-cli/internal/config"
	"archcore-cli/internal/display"
	"archcore-cli/internal/wiring"

	"github.com/spf13/cobra"
)

func newInstructionsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "instructions",
		Short: "Manage the Archcore usage hint in agent instruction files",
		Long: "Writes a short, always-on \"use Archcore\" hint into each detected agent's " +
			"instruction file (AGENTS.md, GEMINI.md, or CLAUDE.md) so agents " +
			"discover and use the Archcore MCP tools even without the Archcore plugin.",
	}
	cmd.AddCommand(newInstructionsInstallCmd(), newInstructionsRemoveCmd())
	return cmd
}

func newInstructionsInstallCmd() *cobra.Command {
	var (
		agentFlag   string
		projectFlag string
	)

	cmd := &cobra.Command{
		Use:   "install",
		Short: "Write the Archcore usage hint into agent instruction files",
		// Agent selection is via --agent, never a positional arg. Reject stray
		// args so a mistyped `install cursor` fails loudly instead of silently
		// falling through to auto-detect and ignoring the intended scope.
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := resolveProjectRoot(projectFlag, os.Getenv("ARCHCORE_PROJECT_ROOT"))
			if err != nil {
				return err
			}
			if !config.DirExists(cwd) {
				return errors.New(".archcore/ not found — run 'archcore init' first")
			}

			if agentFlag != "" {
				return runInstructionsInstallForAgent(cwd, agents.AgentID(agentFlag))
			}
			return runInstructionsInstallAutoDetect(cwd)
		},
	}

	cmd.Flags().StringVar(&agentFlag, "agent", "", "install for a single agent (e.g. cursor, gemini-cli); not repeatable — the last value wins")
	cmd.Flags().StringVar(&projectFlag, "project", "",
		"project root containing .archcore/ (default: current directory; env: ARCHCORE_PROJECT_ROOT)")
	return cmd
}

// newInstructionsRemoveCmd resolves its root exactly as install does. The two
// are one command to the user, and an uninstall that reads a different project
// than the install did strips a hint from a repository nobody named.
func newInstructionsRemoveCmd() *cobra.Command {
	var (
		agentFlag   string
		projectFlag string
	)

	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove the Archcore usage hint from agent instruction files",
		// Unlike install, remove does not require .archcore/ — it is an uninstall
		// step that must still work after the project has been de-initialized.
		// removeFencedBlock only touches archcore's marked span, so it is safe
		// to run anywhere.
		//
		// Reject positional args: without this, `remove claude-code` silently
		// ignores the arg (it is not --agent), falls into the no-flag branch,
		// and strips the hint from EVERY target instead of the one named.
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := resolveProjectRoot(projectFlag, os.Getenv("ARCHCORE_PROJECT_ROOT"))
			if err != nil {
				return err
			}

			if agentFlag != "" {
				return runInstructionsRemoveForAgent(cwd, agents.AgentID(agentFlag))
			}
			// No --agent: clean up every possible target. removeFencedBlock only
			// touches archcore's marked span, so this never harms user content.
			removeInstructionsForAgents(cwd, agents.All())
			return nil
		},
	}

	cmd.Flags().StringVar(&agentFlag, "agent", "", "remove for a specific agent (e.g. cursor, gemini-cli)")
	cmd.Flags().StringVar(&projectFlag, "project", "",
		"project root to clean (default: current directory; env: ARCHCORE_PROJECT_ROOT)")
	return cmd
}

// runInstructionsInstallForAgent installs the usage hint for a specific agent.
func runInstructionsInstallForAgent(baseDir string, id agents.AgentID) error {
	agent, err := agentByID(id)
	if err != nil {
		return err
	}
	return installInstructionsForAgent(baseDir, agent)
}

// runInstructionsInstallAutoDetect detects agents and writes the usage hint for
// all found. If none detected, prompts the user to pick.
func runInstructionsInstallAutoDetect(baseDir string) error {
	sel, err := resolveAgents(baseDir)
	if err != nil {
		fmt.Println(display.WarnLine(fmt.Sprintf("agent picker failed: %v", err)))
		fmt.Println(display.Dim.Render(
			"  Run 'archcore instructions install --agent <id>' to install for a specific agent."))
		return nil
	}
	if len(sel.agents) == 0 {
		printInstructionsAgentSelectionStatus(sel)
		return nil
	}

	installInstructionsForAgents(baseDir, sel.agents)
	return nil
}

// runInstructionsRemoveForAgent removes the usage hint for a specific agent.
func runInstructionsRemoveForAgent(baseDir string, id agents.AgentID) error {
	agent, err := agentByID(id)
	if err != nil {
		return err
	}
	return removeInstructionsForAgent(baseDir, agent)
}

func printInstructionsAgentSelectionStatus(sel agentSelection) {
	// outcomePicked is the success path and prints nothing — this switch reports only the ways selection ended without one.
	//exhaustive:ignore
	switch sel.outcome {
	case outcomeAborted:
		fmt.Println(display.Dim.Render(
			"  Cancelled. Run 'archcore instructions install --agent <id>' later."))
	case outcomeSkipped:
		fmt.Println(display.Dim.Render(
			"  Skipped Archcore usage hint. Run 'archcore instructions install --agent <id>' later."))
	case outcomeNonInteractive:
		fmt.Println(display.Dim.Render(
			"  No AI agent selected (non-interactive). Run 'archcore instructions install --agent <id>' later."))
	}
}

// installInstructionsForAgents writes the Archcore usage hint for each agent in
// list, deduped by instruction-file path so the six AGENTS.md agents trigger a
// single write. Per-file failures are warnings, not aborts.
func installInstructionsForAgents(baseDir string, list []*agents.Agent) {
	for _, agent := range wiring.DedupeByInstructionsPath(baseDir, list) {
		if err := installInstructionsForAgent(baseDir, agent); err != nil {
			fmt.Println(display.WarnLine(err.Error()))
		}
	}
}

func installInstructionsForAgent(baseDir string, agent *agents.Agent) error {
	if err := agent.WriteInstructions(baseDir); errors.Is(err, agents.ErrLegacyClaudeRulesKept) {
		fmt.Println(display.WarnLine(err.Error()))
	} else if err != nil {
		return fmt.Errorf("writing %s instructions: %w", agent.DisplayName, err)
	}
	// Name every file the write touched, not just the primary target.
	paths := make([]string, 0, 2)
	for _, p := range agent.AllInstructionsPaths(baseDir) {
		paths = append(paths, wiring.DisplayPath(baseDir, p))
	}
	fmt.Println(display.CheckLine(fmt.Sprintf(
		"Added Archcore usage hint to %s", strings.Join(paths, " and "))))
	return nil
}

// removeInstructionsForAgents strips the Archcore usage hint for each agent in
// list, deduped by instruction-file path.
func removeInstructionsForAgents(baseDir string, list []*agents.Agent) {
	for _, agent := range wiring.DedupeByInstructionsPath(baseDir, list) {
		if err := removeInstructionsForAgent(baseDir, agent); err != nil {
			fmt.Println(display.WarnLine(err.Error()))
		}
	}
}

func removeInstructionsForAgent(baseDir string, agent *agents.Agent) error {
	paths := agents.RemovableInstructionPaths(agent, baseDir)
	if err := agent.RemoveInstructions(baseDir); errors.Is(err, agents.ErrLegacyClaudeRulesKept) {
		fmt.Println(display.WarnLine(err.Error()))
	} else if err != nil {
		return fmt.Errorf("removing %s instructions: %w", agent.DisplayName, err)
	}
	if len(paths) == 0 {
		fmt.Println(display.HintLine(fmt.Sprintf(
			"No Archcore usage hint in %s", wiring.DisplayPath(baseDir, agent.InstructionsPath(baseDir)))))
		return nil
	}
	for i, path := range paths {
		paths[i] = wiring.DisplayPath(baseDir, path)
	}
	fmt.Println(display.CheckLine(fmt.Sprintf(
		"Removed Archcore usage hint from %s", strings.Join(paths, " and "))))
	return nil
}

// instructionBlockNote is one stale-block finding: what is wrong, and the step
// that closes it. Each surface phrases the pair for its own reader.
type instructionBlockNote struct {
	problem string
	fix     string
}

// describeInstructionBlocks names each managed block that differs from the one
// this binary writes, with the step that closes the gap. Session start and
// doctor share it, so both surfaces report the same findings
// (managed-block-version-and-staleness-advisory.adr).
func describeInstructionBlocks(baseDir string) []instructionBlockNote {
	var notes []instructionBlockNote
	for _, block := range agents.InspectInstructionBlocks(baseDir) {
		file := wiring.DisplayPath(baseDir, block.Path)
		switch block.State {
		case agents.BlockCurrent:
		case agents.BlockOutdated:
			problem := fmt.Sprintf("%s holds an older Archcore block (v%d; this CLI writes v%d)",
				file, block.Version, agents.InstructionsBlockVersion)
			if block.Version == agents.InstructionsBlockVersion {
				problem = fmt.Sprintf("%s holds an Archcore block that differs from the one this CLI writes", file)
			}
			// The bare command refreshes only detected hosts, so a file whose host
			// left no marker in the repository would stay stale.
			notes = append(notes, instructionBlockNote{problem: problem,
				fix: fmt.Sprintf("run 'archcore instructions install --agent %s'", block.Agent)})
		case agents.BlockNewer:
			notes = append(notes, instructionBlockNote{
				problem: fmt.Sprintf("%s holds an Archcore block from a newer CLI (v%d; this CLI writes v%d)",
					file, block.Version, agents.InstructionsBlockVersion),
				fix: "run 'archcore update'"})
		}
		if block.PastCodexBudget {
			notes = append(notes, instructionBlockNote{
				problem: fmt.Sprintf("%s: the Archcore block ends past 32 KiB, where Codex stops reading", file),
				fix:     "move the block to the top of the file"})
		}
	}
	return notes
}
