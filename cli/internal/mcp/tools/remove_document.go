package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"

	"archcore-cli/internal/docs"
	"archcore-cli/internal/sync"

	"github.com/mark3labs/mcp-go/mcp"
)

// NewRemoveDocumentTool returns the tool definition for remove_document.
func NewRemoveDocumentTool() mcp.Tool {
	return mcp.NewTool("remove_document",
		mcp.WithDescription(`Remove a document from the .archcore/ knowledge base and clean up all its relations.

The file is deleted and cannot be recovered; every relation to or from it leaves the manifest.

Confirm the deletion with the user explicitly; never act on inferred intent. To keep history of an outdated decision or an abandoned plan, set status "rejected" instead. Delete only a wrong, duplicate, or mistaken document.

Returns: JSON with path, title, type, category, and relations_removed.`),
		mcp.WithString("path",
			mcp.Description("Document path a tool or hook returned; do not construct one."),
			mcp.Required(),
		),
		mcp.WithTitleAnnotation("Remove Document"),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(true),
	)
}

// HandleRemoveDocument handles the remove_document tool call.
func HandleRemoveDocument(root RootProvider) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		relPath, err := request.RequireString("path")
		if err != nil {
			return errorResult(err.Error()), nil
		}

		baseDir := root.Root(ctx)
		cleaned, err := guardWritablePath(baseDir, relPath)
		if err != nil {
			return writeGuardRefusal(baseDir, relPath, "removed", err), nil
		}
		relPath = cleaned

		defer lockDocument(filepath.Join(baseDir, relPath))()
		doc, err := readDocumentContent(baseDir, relPath)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return errorResult(fmt.Sprintf("document not found: %s", relPath)), nil
			}
			return errorResult(sanitizeError("reading "+relPath, err)), nil
		}

		absPath := filepath.Join(baseDir, relPath)
		if err := os.Remove(absPath); err != nil {
			return errorResult(sanitizeError("removing "+relPath, err)), nil
		}
		docs.InvalidateCache(absPath)

		// Clean up relations from manifest. relations_removed counts only the
		// deleted document's own edges; the stale-edge sweep still opportunistically
		// drops any other stale edge, but those are hygiene, not this deletion.
		relationsRemoved := 0
		archcoreDir := filepath.Join(baseDir, ".archcore")
		docRelPath := normalizeRelPath(relPath)
		// The endpoints are stat'ed before mutate, not inside it: every handler
		// contends for the store lock (process-and-concurrency-model.spec §10).
		// The deleted document is marked missing by hand: a relation added to it
		// between this snapshot and mutate would otherwise outlive the file.
		missing := map[string]bool{docRelPath: true}
		if snapshot, err := sharedManifestStore.load(baseDir); err == nil {
			maps.Copy(missing, sync.MissingEnds(archcoreDir, snapshot.Relations))
		}
		beforeRelationMutate()
		if err := sharedManifestStore.mutate(baseDir, func(m *sync.Manifest) bool {
			out, in := m.RelationsFor(docRelPath)
			relationsRemoved = len(out) + len(in)
			return m.DropRelationsTo(missing) > 0
		}); err != nil {
			return errorResult(sanitizeError("file deleted but failed to update manifest", err)), nil
		}

		result := map[string]any{
			"path":              relPath,
			"title":             doc.Title,
			"type":              doc.Type,
			"category":          doc.Category,
			"relations_removed": relationsRemoved,
		}
		jsonData, err := json.Marshal(result)
		if err != nil {
			return nil, fmt.Errorf("marshaling result: %w", err)
		}

		return mcp.NewToolResultText(string(jsonData)), nil
	}
}
