package agents

import (
	"path/filepath"

	"archcore-cli/internal/jsonfile"
)

func openCodeAgent() *Agent {
	return &Agent{
		ID:          OpenCode,
		DisplayName: "OpenCode",
		MCPConfigPath: func(baseDir string) string {
			return filepath.Join(baseDir, "opencode.json")
		},
		WriteMCPConfig: func(baseDir string) error {
			return writeOpenCodeMCPConfig(baseDir)
		},
		DetectFn: func(baseDir string) bool {
			return fileExists(filepath.Join(baseDir, "opencode.json")) ||
				dirExists(filepath.Join(baseDir, ".opencode"))
		},
		InstructionsPath:   agentsMDInstructionsPath,
		WriteInstructions:  writeAgentsMDInstructions,
		RemoveInstructions: removeAgentsMDInstructions,
	}
}

type openCodeMCPEntry struct {
	Type    string   `json:"type"`
	Command []string `json:"command"`
}

func writeOpenCodeMCPConfig(baseDir string) error {
	path := filepath.Join(baseDir, "opencode.json")
	entry := openCodeMCPEntry{Type: "local", Command: []string{"archcore", "mcp"}}
	backedUp, err := jsonfile.EnsureJSONCEntry(path, "mcp", "archcore", entry)
	if backedUp {
		warnConfigBackup(path)
	}
	return err
}
