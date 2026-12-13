package agents

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCodexCLI_WriteMCPConfig_NewFile(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	agent := ByID(CodexCLI)

	if err := agent.WriteMCPConfig(base); err != nil {
		t.Fatalf("WriteMCPConfig: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(base, ".codex", "config.toml"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	content := string(data)
	if !strings.Contains(content, "[mcp_servers.archcore]") {
		t.Error("missing [mcp_servers.archcore] section")
	}
	if !strings.Contains(content, `command = "archcore"`) {
		t.Error("missing command line")
	}
	if !strings.Contains(content, `args = ["mcp"]`) {
		t.Error("missing args line")
	}
}

func TestCodexCLI_WriteMCPConfig_Idempotent(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	agent := ByID(CodexCLI)

	if err := agent.WriteMCPConfig(base); err != nil {
		t.Fatalf("first WriteMCPConfig: %v", err)
	}
	if err := agent.WriteMCPConfig(base); err != nil {
		t.Fatalf("second WriteMCPConfig: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(base, ".codex", "config.toml"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)
	count := strings.Count(content, "[mcp_servers.archcore]")
	if count != 1 {
		t.Errorf("expected 1 archcore block, got %d", count)
	}
}

func TestCodexCLI_WriteMCPConfig_AppendsToTOML(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	codexDir := filepath.Join(base, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	existing := `[model]
name = "gpt-4"

[mcp_servers.other]
command = "other"
`
	if err := os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte(existing), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	agent := ByID(CodexCLI)
	if err := agent.WriteMCPConfig(base); err != nil {
		t.Fatalf("WriteMCPConfig: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(codexDir, "config.toml"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, `[model]`) {
		t.Error("existing [model] section lost")
	}
	if !strings.Contains(content, `[mcp_servers.other]`) {
		t.Error("existing [mcp_servers.other] section lost")
	}
	if !strings.Contains(content, `[mcp_servers.archcore]`) {
		t.Error("archcore section not added")
	}
}

func TestCodexCLI_WriteMCPConfig_EmptyFile(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	codexDir := filepath.Join(base, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte(""), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	agent := ByID(CodexCLI)
	if err := agent.WriteMCPConfig(base); err != nil {
		t.Fatalf("WriteMCPConfig: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(codexDir, "config.toml"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(data), "[mcp_servers.archcore]") {
		t.Error("archcore section not added to empty file")
	}
}

func TestCodexCLI_Detect_True(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, ".codex"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	if !ByID(CodexCLI).DetectFn(base) {
		t.Error("expected detection")
	}
}

func TestCodexCLI_Detect_False(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	if ByID(CodexCLI).DetectFn(base) {
		t.Error("expected no detection")
	}
}

func TestCodexCLI_WriteMCPConfig_IgnoresCommentedHeader(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	codexDir := filepath.Join(base, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	path := filepath.Join(codexDir, "config.toml")
	if err := os.WriteFile(path, []byte("# [mcp_servers.archcore]\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if err := ByID(CodexCLI).WriteMCPConfig(base); err != nil {
		t.Fatalf("WriteMCPConfig: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(data), "\n[mcp_servers.archcore]\n") {
		t.Errorf("a commented-out header was taken as configured:\n%s", data)
	}
}

func TestCodexCLI_WriteMCPConfig_KeepsSymlinkedConfig(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	base := t.TempDir()
	codexDir := filepath.Join(base, ".codex")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(base, "dotfiles-config.toml")
	if err := os.WriteFile(target, []byte("model = \"x\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(codexDir, "config.toml")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if err := ByID(CodexCLI).WriteMCPConfig(base); err != nil {
		t.Fatalf("WriteMCPConfig: %v", err)
	}

	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("config.toml link was replaced by a regular file: %v %v", info, err)
	}
	data, _ := os.ReadFile(target)
	if !strings.Contains(string(data), "[mcp_servers.archcore]") {
		t.Errorf("the link target did not receive the entry:\n%s", data)
	}
}

func TestCodexCLILeavesDanglingConfigLink(t *testing.T) {
	base := t.TempDir()
	path := ByID(CodexCLI).MCPConfigPath(base)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing.toml", path); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := writeCodexCLIMCPConfig(base); err == nil {
		t.Fatal("expected the unresolved link to stop installation")
	}
	if target, err := os.Readlink(path); err != nil || target != "missing.toml" {
		t.Fatalf("changed symlink: %q, %v", target, err)
	}
}

func TestCodexCLIRespectsExistingServerDefinitions(t *testing.T) {
	for _, tc := range []struct {
		input   string
		wantErr bool
	}{
		{`[mcp_servers."archcore"]`, false},
		{`[ 'mcp_servers' . 'archcore' ] # user settings`, false},
		{"[mcp_servers]\n\"archcore\" = { command = 'custom' }", false},
		{`mcp_servers = { archcore = { command = 'custom' } }`, false},
		{`mcp_servers.archcore.command = 'custom'`, false},
		{`[mcp_servers."\u0061rchcore"]`, false},
		{`mcp_servers = { other = { command = 'custom' } }`, true},
		{`[broken`, true},
		{"[mcp_servers.archcore]\n[mcp_servers.archcore]", true},
	} {
		t.Run(tc.input, func(t *testing.T) {
			base := t.TempDir()
			path := ByID(CodexCLI).MCPConfigPath(base)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, path, tc.input)
			if err := writeCodexCLIMCPConfig(base); (err != nil) != tc.wantErr {
				t.Fatalf("unexpected result %v", err)
			}
			if readFile(t, path) != tc.input {
				t.Fatal("changed existing server definition")
			}
		})
	}
}

func TestCodexConfigTableInsideString(t *testing.T) {
	base := t.TempDir()
	path := ByID(CodexCLI).MCPConfigPath(base)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const original = "developer_instructions = \"\"\"\n[mcp_servers.archcore]\n\"\"\"\n# keep this comment"
	writeFile(t, path, original)
	if err := writeCodexCLIMCPConfig(base); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); got != original+codexArchcoreBlock {
		t.Fatalf("unexpected TOML: %q", got)
	}
}
