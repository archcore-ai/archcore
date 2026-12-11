package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"archcore-cli/internal/sync"

	"github.com/mark3labs/mcp-go/mcp"
)

// listRelationsLimit keeps an unfiltered listing near the response budget the
// other read tools hold (searchResponseByteBudget): one relation with the
// usual two-level paths encodes to about 120 bytes. A path-filtered listing is
// never cut, so every edge of one document stays reachable.
const listRelationsLimit = 300

func NewListRelationsTool() mcp.Tool {
	return mcp.NewTool("list_relations",
		mcp.WithDescription(`List document relations stored in the sync manifest.

Omit "path" for the whole graph, or pass one document path, with or without ".archcore/", for all of its relations.

Returns JSON {total, truncated, relations}: unfiltered, manifest order capped at 300; filtered by path, complete, outgoing first.`),
		mcp.WithString("path",
			mcp.Description("Optional document path."),
		),
		mcp.WithTitleAnnotation("List Relations"),
		mcp.WithReadOnlyHintAnnotation(true),
	)
}

func HandleListRelations(root RootProvider) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		path := request.GetString("path", "")

		baseDir := root.Root(ctx)
		// A present-but-invalid manifest is a tool error — silently reporting an
		// empty graph hides real relation state (missing file = empty manifest).
		m, err := sharedManifestStore.load(baseDir)
		if err != nil {
			return errorResult(sanitizeError("loading manifest", err)), nil
		}

		var relations []sync.Relation
		if path == "" {
			relations = m.Relations
		} else {
			path = normalizeRelPath(path)
			out, in := m.RelationsFor(path)
			seen := make(map[string]bool)
			for _, r := range slices.Concat(out, in) {
				key := r.Source + "|" + r.Target + "|" + string(r.Type)
				if !seen[key] {
					relations = append(relations, r)
					seen[key] = true
				}
			}
		}

		if relations == nil {
			relations = []sync.Relation{}
		}

		total := len(relations)
		listed := total
		if path == "" {
			listed = min(total, listRelationsLimit)
		}
		result := map[string]any{
			"total":     total,
			"truncated": listed < total,
			"relations": relations[:listed],
		}
		data, err := json.Marshal(result)
		if err != nil {
			return nil, fmt.Errorf("marshaling result: %w", err)
		}
		return mcp.NewToolResultText(string(data)), nil
	}
}
