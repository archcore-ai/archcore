package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"archcore-cli/internal/stamp"
	"archcore-cli/templates"

	"github.com/mark3labs/mcp-go/mcp"
)

// NewUpdateDocumentTool returns the tool definition for update_document.
func NewUpdateDocumentTool() mcp.Tool {
	return mcp.NewTool("update_document",
		mcp.WithDescription(`Update an .archcore/ document. Read it with get_document first.

When the user's change makes a local document wrong, accepted or not, correct that part without asking and keep the status. A reversed decision gets a new adr that supersedes the old one, whose status stays. Ask before breaking an accepted rule or decision the user did not address. If the user did not order the new behavior, fix the code, not the document.

Omitted fields stay. For part of the body, pass edits.

Returns: JSON with document fields and warnings (never blocking).`),
		mcp.WithString("path",
			mcp.Description("Document path a tool or hook returned; do not construct one."),
			mcp.Required(),
		),
		mcp.WithString("title",
			mcp.Description("New title."),
		),
		mcp.WithString("status",
			mcp.Description("New status."),
			mcp.Enum(templates.ValidStatusStrings()...),
		),
		mcp.WithString("content",
			mcp.Description("New Markdown body; replaces everything after the frontmatter."),
		),
		mcp.WithArray("edits",
			mcp.Description("Exact-match replacements applied in order to the body. Each old_string must occur once; if any fails, nothing is written. Not with content."),
			mcp.Items(map[string]any{
				"type": "object",
				"properties": map[string]any{
					"old_string": map[string]any{"type": "string", "description": "Exact text from get_document."},
					"new_string": map[string]any{"type": "string", "description": "Replacement; empty deletes."},
				},
				"required": []string{"old_string", "new_string"},
			}),
		),
		mcp.WithString("surface",
			mcp.Description("Spec only; keeps the body."),
			mcp.Enum(templates.SpecSurfaces()...),
		),
		mcp.WithArray("tags",
			mcp.Description(`New tags: lowercase letters, digits, and - _ : |. An empty array clears them; omit to keep them.`),
			mcp.WithStringItems(),
		),
		mcp.WithTitleAnnotation("Update Document"),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

// documentWriteMus serializes the read-modify-write of update_document and the
// read-then-delete of remove_document, one mutex per absolute path: tools/call
// handlers run concurrently, and two parallel updates of one document would
// otherwise both edit the same version and the later rename would drop the
// earlier edit. Keyed by path rather than process-wide so writes to different
// documents, or different roots served by one process, never wait on each
// other (process-and-concurrency-model.spec clause 5).
var documentWriteMus sync.Map

// The file lock orders this process against another server on the same store,
// which holds a mutex of its own and would drop this edit with its rename.
func lockDocument(baseDir, absPath string) func() {
	mu, _ := documentWriteMus.LoadOrStore(absPath, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	release := stamp.Lock("documents", baseDir)
	return func() {
		release()
		mu.(*sync.Mutex).Unlock()
	}
}

// HandleUpdateDocument handles the update_document tool call.
func HandleUpdateDocument(root RootProvider) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		relPath, err := request.RequireString("path")
		if err != nil {
			return errorResult(err.Error()), nil
		}

		baseDir := root.Root(ctx)
		cleaned, err := guardWritablePath(baseDir, relPath)
		if err != nil {
			return writeGuardRefusal(baseDir, relPath, "updated", err), nil
		}
		relPath = cleaned

		// Require at least one update field.
		newTitle := request.GetString("title", "")
		newStatus := templates.DocStatus(request.GetString("status", ""))
		newContent := request.GetString("content", "")

		var newTags []string
		tagsProvided := false
		if _, ok := request.GetArguments()["tags"]; ok {
			tagsProvided = true
			var tagErr error
			newTags, tagErr = parseTags(request.GetStringSlice("tags", nil))
			if tagErr != nil {
				return errorResult(tagErr.Error()), nil
			}
		}

		var edits []bodyEdit
		editsRaw, editsProvided := request.GetArguments()["edits"]
		if editsProvided {
			if newContent != "" {
				return errorResult("pass either content or edits, not both"), nil
			}
			if edits, err = parseEdits(editsRaw); err != nil {
				return errorResult(err.Error()), nil
			}
		}

		newSurface, invalid := surfaceArgument(request)

		noOtherField := newTitle == "" && newStatus == "" && newContent == "" && !tagsProvided && !editsProvided
		if noOtherField && newSurface == "" && invalid == nil {
			return errorResult("at least one of title, status, content, edits, tags, or surface must be provided"), nil
		}

		if newStatus != "" && !templates.IsValidStatus(newStatus) {
			return errorResult(fmt.Sprintf("invalid status %q (valid: %s)", newStatus, strings.Join(templates.ValidStatusStrings(), ", "))), nil
		}

		absPath := filepath.Join(baseDir, relPath)
		defer lockDocument(baseDir, absPath)()
		data, err := os.ReadFile(absPath)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return errorResult(fmt.Sprintf("document not found: %s", relPath)), nil
			}
			return errorResult(sanitizeError("reading "+relPath, err)), nil
		}

		// Parse existing document. A broken frontmatter block must fail the
		// update: rebuilding the file from a zero Frontmatter would silently
		// erase the document's title, status, and tags.
		existingFM, existingBody, fmErr := templates.SplitDocument(data)
		if fmErr != nil {
			return errorResult(fmt.Sprintf("cannot update %s: existing frontmatter is not valid YAML — fix the file manually before updating", relPath)), nil
		}

		if newTitle != "" {
			existingFM.Title = newTitle
		}
		if newStatus != "" {
			existingFM.Status = newStatus
		}
		body := existingBody
		if newContent != "" {
			body = stripFrontmatter(newContent)
		}
		if editsProvided {
			if body, err = applyEdits(body, edits); err != nil {
				return errorResult(err.Error()), nil
			}
		}
		// Preserved tags keep their on-disk order — normalizing them here
		// would reorder the user's tags on a title-only update. Provided tags
		// are already validated and normalized by parseTags.
		if tagsProvided {
			existingFM.Tags = newTags
		}

		docType := templates.ExtractDocType(filepath.Base(relPath))
		var warnings []writeWarning
		if invalid != nil {
			warnings = append(warnings, *invalid)
		}
		if newSurface != "" {
			if docType == string(templates.TypeSpec) {
				existingFM.SetSurface(newSurface)
			} else {
				warnings = append(warnings, surfaceIgnoredWarning())
			}
		}

		onlyIgnoredSurface := noOtherField && (newSurface == "" || docType != string(templates.TypeSpec))

		fileContent, err := buildDocumentFile(existingFM, body)
		if err != nil {
			// YAML errors can quote document content; omit it from the refusal
			// to satisfy document-update-frontmatter.spec's path-disclosure constraint.
			return errorResult(fmt.Sprintf("cannot update %s: frontmatter cannot be preserved — repair frontmatter manually before updating", relPath)), nil
		}

		if !onlyIgnoredSurface {
			if err := writeFileAtomic(absPath, []byte(fileContent)); err != nil {
				return errorResult(sanitizeError("writing "+relPath, err)), nil
			}
		}

		// Derive category from document type, not directory.
		category := templates.CategoryForType(templates.DocumentType(docType))

		result := map[string]any{
			"path":     relPath,
			"category": category,
			"type":     docType,
			"title":    existingFM.Title,
			"status":   existingFM.Status,
		}
		if len(existingFM.Tags) > 0 {
			result["tags"] = existingFM.Tags
		}
		if surface := existingFM.Surface(); templates.IsValidSurface(surface) && docType == string(templates.TypeSpec) {
			result["surface"] = surface
		}
		if w, over := sizeCapWarning(docType, body); over && !onlyIgnoredSurface {
			warnings = append(warnings, w)
		}
		if w, finished := finishedPlanWarning(docType, existingFM.Status, body); finished {
			warnings = append(warnings, w)
		}
		if len(warnings) > 0 {
			result["warnings"] = warnings
		}
		jsonData, err := json.Marshal(result)
		if err != nil {
			return nil, fmt.Errorf("marshaling result: %w", err)
		}

		return mcp.NewToolResultText(string(jsonData)), nil
	}
}

type bodyEdit struct{ old, new string }

func parseEdits(raw any) ([]bodyEdit, error) {
	items, ok := raw.([]any)
	if !ok || len(items) == 0 {
		return nil, errors.New("edits must be a non-empty array of {old_string, new_string} objects")
	}
	edits := make([]bodyEdit, 0, len(items))
	for i, item := range items {
		m, _ := item.(map[string]any)
		oldText, _ := m["old_string"].(string)
		if oldText == "" {
			return nil, fmt.Errorf("edits[%d]: old_string must be a non-empty string", i)
		}
		newText, isString := m["new_string"].(string)
		if !isString {
			return nil, fmt.Errorf("edits[%d]: new_string must be a string", i)
		}
		// get_document returns the file's raw bytes, while SplitDocument hands
		// applyEdits a body with CRLF folded to LF; fold the edit the same way.
		edits = append(edits, bodyEdit{
			old: strings.ReplaceAll(oldText, "\r\n", "\n"),
			new: strings.ReplaceAll(newText, "\r\n", "\n"),
		})
	}
	return edits, nil
}

// Each old text must match exactly once in the body as the previous edits left
// it, so an edit never lands on the wrong occurrence. The caller writes nothing
// on error, so a failed batch leaves the document untouched.
func applyEdits(body string, edits []bodyEdit) (string, error) {
	for i, e := range edits {
		switch n := strings.Count(body, e.old); n {
		case 1:
			body = strings.Replace(body, e.old, e.new, 1)
		case 0:
			return "", fmt.Errorf("edits[%d]: old_string not found in the document body — call get_document and copy the text exactly", i)
		default:
			return "", fmt.Errorf("edits[%d]: old_string matches %d places — include more surrounding text so it matches once", i, n)
		}
	}
	return body, nil
}
