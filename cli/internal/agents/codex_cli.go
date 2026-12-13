package agents

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

func codexCLIAgent() *Agent {
	return &Agent{
		ID:          CodexCLI,
		DisplayName: "Codex CLI",
		MCPConfigPath: func(baseDir string) string {
			return filepath.Join(baseDir, ".codex", "config.toml")
		},
		WriteMCPConfig: func(baseDir string) error {
			return writeCodexCLIMCPConfig(baseDir)
		},
		DetectFn: func(baseDir string) bool {
			return dirExists(filepath.Join(baseDir, ".codex"))
		},
		InstructionsPath:   agentsMDInstructionsPath,
		WriteInstructions:  writeAgentsMDInstructions,
		RemoveInstructions: removeAgentsMDInstructions,
	}
}

const codexArchcoreBlock = `
[mcp_servers.archcore]
command = "archcore"
args = ["mcp"]
`

func codexServerPresent(data []byte) (bool, error) {
	var cfg map[string]any
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return false, fmt.Errorf("parsing Codex TOML: %w", err)
	}
	servers, _ := cfg["mcp_servers"].(map[string]any)
	_, present := servers["archcore"]
	return present, nil
}

func writeCodexCLIMCPConfig(baseDir string) error {
	codexDir := filepath.Join(baseDir, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		return fmt.Errorf("creating .codex/ directory: %w", err)
	}

	configPath := filepath.Join(codexDir, "config.toml")

	data, err := os.ReadFile(configPath)
	if errors.Is(err, fs.ErrNotExist) {
		if _, statErr := os.Lstat(configPath); !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("resolving %s: %w", configPath, err)
		}
	} else if err != nil {
		return fmt.Errorf("reading %s: %w", configPath, err)
	}
	present, err := codexServerPresent(data)
	if err != nil {
		return fmt.Errorf("keeping %s unchanged: %w", configPath, err)
	}
	if present {
		return nil
	}

	// Appending retains comments and ordering. TOML forbids extending an
	// inline table, so validate the exact result before replacing the file.
	updated := []byte(strings.TrimRight(string(data), "\n") + codexArchcoreBlock)
	present, err = codexServerPresent(updated)
	if err != nil {
		return fmt.Errorf("cannot add archcore to %s: %w", configPath, err)
	}
	if !present {
		return fmt.Errorf("checking %s: added MCP server not found", configPath)
	}
	return writeFileAtomic(configPath, updated)
}
