package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"archcore-cli/internal/config"

	"github.com/mark3labs/mcp-go/mcp"
)

func NewInitProjectTool() mcp.Tool {
	return mcp.NewTool("init_project",
		mcp.WithDescription(`Initialize .archcore/ for this session's project or the one project names. Call it once, before creating documents, when list_documents reports "initialized": false; it is idempotent.

Below an existing project, a call without project returns that project and creates nothing; name the folder in project to create a store there. Creates .archcore/ and settings.json only; host wiring is install_host_config, in an explicit setup flow.

Returns: JSON with { initialized: true, settings: {...}, already_initialized: bool }.`),
		mcp.WithString("language",
			mcp.Description(`Optional BCP-47 code for generated content, such as "en" (default) or "ru". Frontmatter stays English.`),
		),
		mcp.WithString("sync_mode",
			mcp.Description(`"none" (default) keeps everything local; prefer it in a session. "cloud" and "on-prem" need CLI setup.`),
			mcp.Enum(config.ValidSyncTypeStrings()...),
		),
		mcp.WithString("archcore_url",
			mcp.Description(`On-prem server URL; required only with sync_mode="on-prem".`),
		),
		mcp.WithTitleAnnotation("Initialize Project"),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithIdempotentHintAnnotation(true),
	)
}

func HandleInitProject(root RootProvider) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		language := strings.TrimSpace(request.GetString("language", ""))
		if strings.Contains(language, " ") {
			return errorResult(`invalid language: must not contain spaces`), nil
		}
		if language == "en" {
			language = ""
		}

		syncMode := config.SyncType(strings.TrimSpace(request.GetString("sync_mode", "")))
		if syncMode == "" {
			syncMode = config.SyncTypeNone
		}

		baseDir := root.Root(ctx)
		existing, err := config.Load(baseDir)
		switch {
		case err == nil:
			return initResultPayload(existing, true)
		case !errors.Is(err, fs.ErrNotExist):
			return errorResult(sanitizeError("existing settings unreadable", err)), nil
		}

		var settings *config.Settings
		switch syncMode {
		case config.SyncTypeNone:
			settings = config.NewNoneSettings()
		case config.SyncTypeCloud:
			settings = config.NewCloudSettings()
		case config.SyncTypeOnPrem:
			url := strings.TrimSpace(request.GetString("archcore_url", ""))
			if url == "" {
				return errorResult(`sync_mode="on-prem" requires archcore_url`), nil
			}
			settings = config.NewOnPremSettings(url)
		default:
			return errorResult(fmt.Sprintf("unknown sync_mode %q (valid: %s)", syncMode, strings.Join(config.ValidSyncTypeStrings(), ", "))), nil
		}

		settings.Language = language

		if err := config.Save(baseDir, settings); err != nil {
			return errorResult(sanitizeError("saving settings", err)), nil
		}

		return initResultPayload(settings, false)
	}
}

func initResultPayload(s *config.Settings, alreadyInitialized bool) (*mcp.CallToolResult, error) {
	payload := map[string]any{
		"initialized":         true,
		"already_initialized": alreadyInitialized,
		"settings":            s,
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshaling result: %w", err)
	}
	return mcp.NewToolResultText(string(data)), nil
}
