package tools

import (
	"context"

	"archcore-cli/internal/agents"

	"github.com/mark3labs/mcp-go/mcp"
)

// HostWiringFunc executes the host-wiring installation for one agent id (plus,
// optionally, every agent auto-detected in the project) under baseDir, and
// returns a marshaled JSON report. The implementation is injected by the cmd
// layer — the installers live there next to the CLI commands that share them —
// which also keeps this package free of an import cycle (cmd → internal/mcp).
//
// baseDir is passed per call rather than captured: the tool writes host config
// under the project root the session is on now, which a worktree switch can
// move (project-root-resolution.spec §3).
type HostWiringFunc func(baseDir, host string, allDetected bool) ([]byte, error)

func agentIDStrings() []string {
	ids := agents.AllIDs()
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

func NewInstallHostConfigTool() mcp.Tool {
	return mcp.NewTool("install_host_config",
		mcp.WithDescription(`GATED — call ONLY when the user explicitly asked to wire Archcore into this coding agent AND confirmed a plan you stated first (which agent, which files). Never call it proactively: not for missing hooks or MCP config, not for a generic "set up my project" request, not in document work. When in doubt, ask.

Writes the artifacts 'archcore init' writes, under this call's project root: the MCP server entry, the SessionStart hook where the host supports hooks, and the usage hint in the agent's instructions file. Idempotent: archcore entries converge in place; foreign config is never touched.

Returns: JSON report per agent — project-relative paths written, hook support, and per-artifact errors.`),
		mcp.WithString("host",
			mcp.Required(),
			mcp.Description(`Agent id of the current host to install wiring for.`),
			mcp.Enum(agentIDStrings()...),
		),
		mcp.WithBoolean("all_detected",
			mcp.Description(`Also wire every agent whose marker directory exists in the project. Default false.`),
		),
		mcp.WithTitleAnnotation("Install Host Config"),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
	)
}

func HandleInstallHostConfig(root RootProvider, wire HostWiringFunc) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		host := request.GetString("host", "")
		if host == "" {
			return errorResult(`missing required parameter "host"`), nil
		}
		allDetected := request.GetBool("all_detected", false)

		report, err := wire(root.Root(ctx), host, allDetected)
		if err != nil {
			return errorResult(sanitizeError("installing host config", err)), nil
		}
		return mcp.NewToolResultText(string(report)), nil
	}
}
