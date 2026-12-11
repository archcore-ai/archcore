package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"

	"archcore-cli/internal/config"
	"archcore-cli/internal/docs"

	"github.com/mark3labs/mcp-go/mcp"
)

// NewGetDocumentTool returns the tool definition for get_document.
func NewGetDocumentTool() mcp.Tool {
	return mcp.NewTool("get_document",
		mcp.WithDescription(`Read the full content of a single .archcore/ document by its file path.

Pass a path an Archcore tool or hook returned — list_documents, search_documents, the session-start context, or the pre-edit hint. Do not construct one.

Returns: the document's YAML frontmatter (title, type, status), its full Markdown body, and any outgoing_relations and incoming_relations from the knowledge graph.

To read part of a long document, pass sections with H2 heading names, such as a for_path row's outline lists: content keeps the frontmatter and only those sections, and sections_missing names each heading not found.

Use this tool when you need to:
- Read the reasoning or content of a specific document
- Verify what a document says before creating a related one
- Retrieve a document to summarize or reference in a response`),
		mcp.WithString("path",
			mcp.Description(`Relative path to the document from the project root. Use a path an Archcore tool or hook returned — list_documents, search_documents, the session-start context, or the pre-edit hint. Do not construct one. Example: ".archcore/knowledge/use-postgres.adr.md"`),
			mcp.Required(),
		),
		mcp.WithArray("sections",
			mcp.Description(`Optional. H2 heading names to return, without "## ", matched case-insensitively. Omit to read the whole document.`),
			mcp.WithStringItems(),
		),
		mcp.WithTitleAnnotation("Get Document"),
		mcp.WithReadOnlyHintAnnotation(true),
		alwaysLoad(),
	)
}

// sectionedDocument is the get_document reply when sections is given; without
// sections the reply stays the plain EnrichedDocument (get-document.spec).
type sectionedDocument struct {
	EnrichedDocument
	SectionsMissing []string `json:"sections_missing,omitempty"`
}

// HandleGetDocument handles the get_document tool call.
func HandleGetDocument(root RootProvider) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		reqPath, err := request.RequireString("path")
		if err != nil {
			return errorResult(err.Error()), nil
		}

		baseDir := root.Root(ctx)
		// Validate path safety. Reads additionally allow a document that resolves
		// inside a declared external source, the path list_documents returns for
		// it; a write to that document goes through its project instead.
		// Globals are loaded once per request and reused for annotation.
		globals := config.ReadGlobals(baseDir)
		cleanPath, err := validateReadPath(baseDir, reqPath, globals)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return errorResult("document not found: " + reqPath), nil
			}
			return errorResult(err.Error()), nil
		}

		doc, err := readDocumentContent(baseDir, cleanPath)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return errorResult("document not found: " + cleanPath), nil
			}
			return errorResult(sanitizeError("reading "+cleanPath, err)), nil
		}

		// Annotate source metadata based on path and declared globals.
		annotateSource(&doc, baseDir, globals)

		enriched := EnrichedDocument{Document: doc}

		// Load relations from the manifest. A present-but-invalid manifest is a
		// tool error — silently reporting "no relations" hides real graph state.
		relPath := normalizeRelPath(cleanPath)
		m, mErr := sharedManifestStore.load(baseDir)
		if mErr != nil {
			return errorResult(sanitizeError("loading manifest", mErr)), nil
		}
		outgoing, incoming := m.RelationsFor(relPath)
		for _, r := range outgoing {
			enriched.OutgoingRelations = append(enriched.OutgoingRelations, DocumentRelation{
				Path: ".archcore/" + r.Target,
				Type: string(r.Type),
			})
		}
		for _, r := range incoming {
			enriched.IncomingRelations = append(enriched.IncomingRelations, DocumentRelation{
				Path: ".archcore/" + r.Source,
				Type: string(r.Type),
			})
		}

		var payload any = enriched
		if names := request.GetStringSlice("sections", nil); len(names) > 0 {
			sectioned := sectionedDocument{EnrichedDocument: enriched}
			sectioned.Content, sectioned.SectionsMissing = docs.SelectSections(doc.Content, names)
			payload = sectioned
		}

		data, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("marshaling result: %w", err)
		}

		return mcp.NewToolResultText(string(data)), nil
	}
}
