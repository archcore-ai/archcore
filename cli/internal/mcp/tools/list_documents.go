package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"archcore-cli/templates"

	"github.com/mark3labs/mcp-go/mcp"
)

const (
	// listDefaultLimit bounds an unfiltered listing to roughly 10K tokens at
	// the measured ~98 tokens per document row.
	listDefaultLimit = 100
	listMaxLimit     = 500
	// listResponseByteBudget protects the host's inline tool-result limit, the
	// same one searchResponseByteBudget protects
	// (read-tool-responses-survive-host-truncation.adr). A cut page is
	// recoverable: the next offset is offset + returned.
	listResponseByteBudget = 40_000
)

// listDocumentsResult is the response envelope. A bare array cannot carry a
// truncation signal, so the page metadata rides alongside the documents.
// BySource counts the full filtered set per source id, so a truncation that
// removes one source's rows stays visible (global-recall-guarantees.rfc).
type listDocumentsResult struct {
	BySource  map[string]int  `json:"by_source"`
	Total     int             `json:"total"`
	Offset    int             `json:"offset"`
	Returned  int             `json:"returned"`
	Truncated bool            `json:"truncated"`
	Documents []LocalDocument `json:"documents"`
}

// NewListDocumentsTool returns the tool definition for list_documents.
func NewListDocumentsTool() mcp.Tool {
	return mcp.NewTool("list_documents",
		mcp.WithDescription(`Discover and filter documents in the .archcore/ knowledge base.

Use it to check that a document exists before you create one, and to get the paths get_document takes.

Returns JSON, counts first: by_source, total, offset, returned, truncated, documents. Each document carries path, title, type, category, status, tags, and source_kind; sources are interleaved so each appears on the first page. by_source counts the whole filtered set per source. When truncated is true, narrow the filters or request offset + returned.`),
		mcp.WithArray("types",
			mcp.Description("Filter by document types, such as [\"adr\", \"rule\"]."),
			mcp.WithStringItems(),
		),
		mcp.WithString("category",
			mcp.Description(`Filter by category, derived from the type.`),
			mcp.Enum(templates.ValidCategoryStrings()...),
		),
		mcp.WithString("status",
			mcp.Description("Filter by status."),
			mcp.Enum(templates.ValidStatusStrings()...),
		),
		mcp.WithArray("tags",
			mcp.Description("Filter by tags; a document matches with any one of them."),
			mcp.WithStringItems(),
		),
		mcp.WithNumber("limit",
			mcp.Description("Page size. Default 100, max 500; 0 maps to the default."),
		),
		mcp.WithNumber("offset",
			mcp.Description("Matching documents to skip. Default 0."),
		),
		mcp.WithString("source",
			mcp.Description("\"local\", \"global\" (every mounted source), or a declared source id."),
		),
		mcp.WithTitleAnnotation("List Documents"),
		mcp.WithReadOnlyHintAnnotation(true),
	)
}

// HandleListDocuments handles the list_documents tool call.
func HandleListDocuments(root RootProvider) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		types, typesErr := parseTypes(request)
		if typesErr != nil {
			return typesErr, nil
		}
		category := templates.Category(request.GetString("category", ""))
		if category != "" && !templates.IsValidCategory(category) {
			return errorResult(fmt.Sprintf("invalid category %q (valid: %s)", category, strings.Join(templates.ValidCategoryStrings(), ", "))), nil
		}
		status := templates.DocStatus(request.GetString("status", ""))
		if status != "" && !templates.IsValidStatus(status) {
			return errorResult(fmt.Sprintf("invalid status %q (valid: %s)", status, strings.Join(templates.ValidStatusStrings(), ", "))), nil
		}
		filterTags := request.GetStringSlice("tags", nil)
		if len(filterTags) > 0 {
			if err := validateTags(filterTags); err != nil {
				return errorResult(err.Error()), nil
			}
		}

		// Pagination, mirroring search_documents' limit semantics: 0/omitted →
		// default, above the cap → silent clamp, negative → error.
		limit := request.GetInt("limit", 0)
		if limit < 0 {
			return errorResult("limit must be non-negative"), nil
		}
		if limit == 0 {
			limit = listDefaultLimit
		}
		if limit > listMaxLimit {
			limit = listMaxLimit
		}
		offset := request.GetInt("offset", 0)
		if offset < 0 {
			return errorResult("offset must be non-negative"), nil
		}
		sourceFilter := strings.TrimSpace(request.GetString("source", ""))
		baseDir := root.Root(ctx)

		// Validate the scope before scanning ("validate then act"): a typo'd
		// source must fail loudly, not return an empty page that an agent could
		// read as an empty corpus.
		if !validSourceScope(baseDir, sourceFilter) {
			return errorResult(fmt.Sprintf("invalid source %q (valid: \"local\", \"global\", or a declared global source id)", sourceFilter)), nil
		}

		docs, err := scanDocuments(baseDir)
		if err != nil {
			return errorResult(sanitizeError("scanning documents", err)), nil
		}

		bySource := make(map[string]int)
		var filtered []LocalDocument
		for _, doc := range docs {
			if !sourceAdmits(sourceFilter, doc.SourceID, doc.SourceKind) {
				continue
			}
			if len(types) > 0 && !slices.Contains(types, doc.Type) {
				continue
			}
			if category != "" && doc.Category != category {
				continue
			}
			if status != "" && doc.Status != status {
				continue
			}
			if len(filterTags) > 0 && !hasAnyTag(doc.Tags, filterTags) {
				continue
			}
			bySource[doc.SourceID]++
			filtered = append(filtered, doc)
		}

		// Interleave sources so a page cut can never remove one source
		// entirely — pure walk order made every global row unreachable once the
		// local corpus outgrew the page (global-recall-guarantees.rfc).
		filtered = interleaveBySource(filtered)

		total := len(filtered)
		if offset > total {
			offset = total
		}
		end := min(offset+limit, total)
		page := filtered[offset:end]
		if page == nil {
			page = []LocalDocument{}
		}
		page, err = fitListPage(page, bySource, projectFieldBytes(ctx, baseDir))
		if err != nil {
			return nil, err
		}

		data, err := json.Marshal(listDocumentsResult{
			Documents: page,
			Total:     total,
			Offset:    offset,
			Returned:  len(page),
			Truncated: offset+len(page) < total,
			BySource:  bySource,
		})
		if err != nil {
			return nil, fmt.Errorf("marshaling result: %w", err)
		}

		return mcp.NewToolResultText(string(data)), nil
	}
}

// interleaveBySource reorders the filtered documents into a deterministic
// sequence that every page cut samples fairly: first one leading document per
// source in scan order (local first, then declaration order), then a smooth
// weighted round-robin proportional to each source's remaining count. Within a
// source the walk order is preserved. A single-source corpus returns unchanged,
// so a project without globals keeps today's ordering exactly.
// fitListPage cuts page from the tail until the response, with reserved bytes
// the server appends after the handler returns, fits listResponseByteBudget.
// One row always stays.
func fitListPage(page []LocalDocument, bySource map[string]int, reserved int) ([]LocalDocument, error) {
	head, err := json.Marshal(listDocumentsResult{BySource: bySource, Total: len(page), Offset: len(page), Returned: len(page), Truncated: false, Documents: []LocalDocument{}})
	if err != nil {
		return nil, fmt.Errorf("marshaling result head: %w", err)
	}
	// Total and offset can each print wider than the page length does.
	const counterSlack = 16
	used := len(head) + counterSlack + reserved
	for i, doc := range page {
		data, mErr := json.Marshal(doc)
		if mErr != nil {
			return nil, fmt.Errorf("measuring document %s: %w", doc.Path, mErr)
		}
		used += len(data) + len(",")
		if used > listResponseByteBudget && i > 0 {
			return page[:i], nil
		}
	}
	return page, nil
}

func interleaveBySource(docs []LocalDocument) []LocalDocument {
	// The common case is a single-source corpus; detect it without building
	// the groups, so a project without globals pays one comparison per row.
	multiSource := false
	for i := 1; i < len(docs); i++ {
		if docs[i].SourceID != docs[0].SourceID {
			multiSource = true
			break
		}
	}
	if !multiSource {
		return docs
	}

	order := make([]string, 0, 4)
	groups := make(map[string][]LocalDocument, 4)
	for _, d := range docs {
		if _, ok := groups[d.SourceID]; !ok {
			order = append(order, d.SourceID)
		}
		groups[d.SourceID] = append(groups[d.SourceID], d)
	}

	out := make([]LocalDocument, 0, len(docs))
	next := make(map[string]int, len(order))

	// Seed: every source's first document, in scan order — the floor-of-one
	// guarantee for the first page.
	for _, id := range order {
		out = append(out, groups[id][0])
		next[id] = 1
	}

	// Smooth weighted round-robin over the remainder, weights = remaining
	// counts. Iteration follows the order slice, never a map, so ties resolve
	// to the earlier source and the sequence is deterministic.
	weights := make(map[string]int, len(order))
	for _, id := range order {
		weights[id] = len(groups[id]) - 1
	}
	current := make(map[string]int, len(order))
	for len(out) < len(docs) {
		best := ""
		activeTotal := 0
		for _, id := range order {
			if next[id] >= len(groups[id]) {
				continue
			}
			current[id] += weights[id]
			activeTotal += weights[id]
			if best == "" || current[id] > current[best] {
				best = id
			}
		}
		if best == "" {
			break
		}
		current[best] -= activeTotal
		out = append(out, groups[best][next[best]])
		next[best]++
	}
	return out
}

// hasAnyTag returns true if docTags contains at least one of filterTags (OR semantics).
func hasAnyTag(docTags, filterTags []string) bool {
	for _, ft := range filterTags {
		if slices.Contains(docTags, ft) {
			return true
		}
	}
	return false
}
