package tools

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"archcore-cli/internal/config"
	"archcore-cli/internal/docs"
	"archcore-cli/internal/sync"
	"archcore-cli/templates"

	"github.com/mark3labs/mcp-go/mcp"
	"go.yaml.in/yaml/v3"
)

// otherProjectRefusal answers a write whose path climbs out of the call root:
// that document belongs to another project, reached through its project
// argument (source-mounts.spec, behavior 12). It names the declared source the
// path falls under, and never the path itself (no-absolute-paths-in-mcp-errors.rule).
func otherProjectRefusal(baseDir, relPath string) string {
	const refusal = "path belongs to another project: pass that project's absolute root as project, and the document path relative to it, starting with .archcore/"
	doc := LocalDocument{Path: relPath}
	annotateSource(&doc, baseDir, config.ReadGlobals(baseDir))
	if doc.SourceKind == docs.SourceKindGlobal && doc.SourceRoot != "" {
		return fmt.Sprintf("%s — this document belongs to source %q", refusal, doc.SourceID)
	}
	return refusal
}

// validateTags checks that every tag matches the required format.
func validateTags(tags []string) error {
	for _, tag := range tags {
		if !templates.TagRe.MatchString(tag) {
			hint := strings.ToLower(tag)
			if hint != tag && templates.TagRe.MatchString(hint) {
				return fmt.Errorf("invalid tag %q — did you mean %q?", tag, hint)
			}
			return fmt.Errorf("invalid tag %q — must be lowercase alphanumeric with hyphens, underscores, colons, or pipes (e.g. \"frontend\", \"team-platform\", \"team:payments\", \"payment_team\", \"some|flag\")", tag)
		}
	}
	return nil
}

// parseTags validates and normalizes a tag list. Returns nil for empty input.
func parseTags(tags []string) ([]string, error) {
	if len(tags) == 0 {
		return nil, nil
	}
	if err := validateTags(tags); err != nil {
		return nil, err
	}
	return normalizeTags(tags), nil
}

// normalizeTags sorts and deduplicates tags. Returns nil for empty input.
// Always operates on a clone to avoid mutating the caller's slice.
func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	out := slices.Clone(tags)
	slices.Sort(out)
	out = slices.Compact(out)
	return out
}

func errorResult(msg string) *mcp.CallToolResult {
	return mcp.NewToolResultError(msg)
}

// writeGuardRefusal renders a guardWritablePath error for a tool that would
// have <verb> the document ("created", "updated", "removed").
func writeGuardRefusal(baseDir, relPath, verb string, err error) *mcp.CallToolResult {
	switch {
	case errors.Is(err, errPathOtherProject):
		return errorResult(otherProjectRefusal(baseDir, relPath))
	case errors.Is(err, errPathNotDocument):
		return errorResult("invalid path: not a document — only .md document files can be " + verb)
	default:
		return errorResult(err.Error())
	}
}

// parseTypes reads and validates the optional types filter.
func parseTypes(request mcp.CallToolRequest) ([]templates.DocumentType, *mcp.CallToolResult) {
	rawTypes := request.GetStringSlice("types", nil)
	types := make([]templates.DocumentType, len(rawTypes))
	for i, t := range rawTypes {
		if !templates.IsValidType(t) {
			return nil, errorResult(fmt.Sprintf("invalid type %q (valid: %s)", t, strings.Join(templates.ValidTypes(), ", ")))
		}
		types[i] = templates.DocumentType(t)
	}
	return types, nil
}

// sanitizeError builds a client-safe error message "<action>: <detail>". When
// err (anywhere in its chain) is a *fs.PathError or *os.LinkError, detail is a
// fixed I/O class instead of err.Error(), which embeds an absolute filesystem
// path (no-absolute-paths-in-mcp-errors.rule). Any other error keeps its own
// text — validation errors are built from relative manifest/settings keys and
// are safe and valuable diagnostics.
func sanitizeError(action string, err error) string {
	_, isPathErr := errors.AsType[*fs.PathError](err)
	_, isLinkErr := errors.AsType[*os.LinkError](err)
	if isPathErr || isLinkErr {
		return action + ": " + describeIOClass(err)
	}
	return action + ": " + err.Error()
}

// SanitizeError exposes sanitizeError to injected executors (the cmd-layer
// host-wiring installer) so per-item error strings embedded in a tool's
// success payload obey the same no-absolute-paths rule as top-level errors.
func SanitizeError(action string, err error) string {
	return sanitizeError(action, err)
}

// describeIOClass maps an OS-level error to a short, path-free description.
func describeIOClass(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "file not found"
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.Is(err, fs.ErrExist):
		return "file already exists"
	default:
		return "file system error"
	}
}

// buildDocumentFile reconstructs a full document file from frontmatter fields and body.
func buildDocumentFile(fm templates.Frontmatter, body string) (string, error) {
	var buf strings.Builder
	buf.WriteString("---\n")
	fmt.Fprintf(&buf, "title: %q\n", fm.Title)
	fmt.Fprintf(&buf, "status: %s\n", fm.Status)
	if len(fm.Tags) > 0 {
		buf.WriteString("tags:\n")
		for _, tag := range fm.Tags {
			fmt.Fprintf(&buf, "  - %q\n", tag)
		}
	} else {
		for i := 0; i < len(fm.Extra); i += 2 {
			if fm.Extra[i].Tag == "!!merge" {
				// An explicit empty value prevents a retained YAML merge from restoring cleared tags.
				buf.WriteString("tags: []\n")
				break
			}
		}
	}
	if len(fm.Extra) > 0 {
		retained := make(map[*yaml.Node]bool, len(fm.Extra))
		nodes := slices.Clone(fm.Extra)
		for i := 0; i < len(nodes); i++ {
			retained[nodes[i]] = true
			nodes = append(nodes, nodes[i].Content...)
		}
		// Checking identity prevents a reused anchor name from silently rebinding
		// an alias after its original owned target disappears — document-update-frontmatter.spec.
		for _, node := range nodes {
			if node.Kind == yaml.AliasNode && !retained[node.Alias] {
				return "", errors.New("retained frontmatter aliases an owned field")
			}
		}
		extra, err := yaml.Marshal(&yaml.Node{Kind: yaml.MappingNode, Content: fm.Extra})
		if err != nil {
			return "", fmt.Errorf("encoding retained frontmatter: %w", err)
		}
		buf.Write(extra)
		// Owned fields are emitted manually: a preserved status can become invalid
		// unquoted YAML. Refuse before writing — document-update-frontmatter.spec.
		var root yaml.Node
		if err := yaml.Unmarshal([]byte(buf.String()), &root); err != nil {
			return "", fmt.Errorf("validating retained frontmatter: %w", err)
		}
	}
	buf.WriteString("---\n\n")
	buf.WriteString(body)
	return buf.String(), nil
}

// stripFrontmatter removes YAML frontmatter from content if present.
// This prevents duplicate frontmatter when callers (e.g. AI agents)
// include frontmatter in the content parameter despite the tool
// description specifying body-only content.
func stripFrontmatter(content string) string {
	if !strings.HasPrefix(strings.ReplaceAll(content, "\r\n", "\n"), "---\n") {
		return content
	}
	_, body, _ := templates.SplitDocument([]byte(content))
	return body
}

// parseRelationArgs reads and validates the source, target and type arguments
// shared by add_relation and remove_relation.
func parseRelationArgs(request mcp.CallToolRequest) (source, target, relType string, refusal *mcp.CallToolResult) {
	var err error
	if source, err = request.RequireString("source"); err != nil {
		return "", "", "", errorResult(err.Error())
	}
	if target, err = request.RequireString("target"); err != nil {
		return "", "", "", errorResult(err.Error())
	}
	if relType, err = request.RequireString("type"); err != nil {
		return "", "", "", errorResult(err.Error())
	}
	if !sync.IsValidRelationType(relType) {
		return "", "", "", errorResult("invalid relation type: " + relType)
	}
	source = normalizeRelPath(source)
	target = normalizeRelPath(target)
	if filepath.IsAbs(source) || filepath.IsAbs(target) {
		return "", "", "", errorResult("relation paths must be relative and within .archcore/")
	}
	if strings.Contains(source, "..") {
		return "", "", "", errorResult("source path must not contain '..'")
	}
	if strings.Contains(target, "..") {
		return "", "", "", errorResult("target path must not contain '..'")
	}
	return source, target, relType, nil
}

// guardRelationEndpoints runs both endpoints through the write guard and
// returns them cleaned.
func guardRelationEndpoints(baseDir, source, target string) (string, string, *mcp.CallToolResult) {
	endpoints := []string{source, target}
	for i, endpoint := range endpoints {
		cleaned, err := guardWritablePath(baseDir, ".archcore/"+endpoint)
		if err != nil {
			if errors.Is(err, errPathNotDocument) {
				return "", "", errorResult("relation endpoints must be .md document files")
			}
			return "", "", errorResult(err.Error())
		}
		endpoints[i] = normalizeRelPath(cleaned)
	}
	return endpoints[0], endpoints[1], nil
}

// alwaysLoad asks Claude Code to keep the tool schema out of tool search
// (read-tools-load-upfront-in-claude-code.adr).
func alwaysLoad() mcp.ToolOption {
	return func(t *mcp.Tool) {
		t.Meta = &mcp.Meta{AdditionalFields: map[string]any{"anthropic/alwaysLoad": true}}
	}
}

// writeWarningCode names one advisory a write tool attaches to a successful
// response. A warning never blocks the write — spec-surface-and-legacy-types.spec.
type writeWarningCode string

const (
	warningMissingSurface writeWarningCode = "missing_surface"
	warningSurfaceIgnored writeWarningCode = "surface_ignored"
	warningInvalidSurface writeWarningCode = "invalid_surface"
	warningLegacyType     writeWarningCode = "legacy_type"
	warningSizeCap        writeWarningCode = "size_cap"
	warningFinishedPlan   writeWarningCode = "finished_plan"
)

// writeWarning has the shape of the add_relation warnings, so a host reads both
// the same way.
type writeWarning struct {
	Code    writeWarningCode `json:"code"`
	Message string           `json:"message"`
}

const surfaceParameterDescription = "Optional, spec only: the main surface, which selects the template profile. Tie order: protocol > schema > interface > runtime > behavior."

// surfaceArgument returns the surface argument, "" when absent. A supplied
// value that is not exactly one of SpecSurfaces — empty, padded, null, or not a
// string — reads as absent and returns an invalid_surface warning, so a call the
// old server accepted still writes — spec-surface-and-legacy-types.spec. The
// warning does not echo the rejected value, which bounds the response.
func surfaceArgument(request mcp.CallToolRequest) (string, *writeWarning) {
	raw, supplied := request.GetArguments()["surface"]
	if !supplied {
		return "", nil
	}
	if surface, ok := raw.(string); ok && templates.IsValidSurface(surface) {
		return surface, nil
	}
	return "", &writeWarning{Code: warningInvalidSurface, Message: fmt.Sprintf(
		"surface argument ignored; valid values are %s", strings.Join(templates.SpecSurfaces(), ", "))}
}

// sizeCapWarning reports a body over the cap of its type; ok is false when the
// type has no cap or the body fits.
func sizeCapWarning(docType, body string) (writeWarning, bool) {
	limit, capped := templates.MaxBodyLines[templates.DocumentType(docType)]
	if !capped {
		return writeWarning{}, false
	}
	n := templates.BodyLines(body)
	if n <= limit {
		return writeWarning{}, false
	}
	return writeWarning{Code: warningSizeCap, Message: fmt.Sprintf("%s body is %d lines (cap %d); split the document by sub-surface or by actor", docType, n, limit)}, true
}

// finishedPlanWarning tells the agent that closed the last task to remove the
// plan: at any later moment no session owns it (plan-discharge-by-deletion.adr).
func finishedPlanWarning(docType string, status templates.DocStatus, body string) (writeWarning, bool) {
	if docType != string(templates.TypePlan) || status == templates.StatusRejected || !docs.PlanFinished(body) {
		return writeWarning{}, false
	}
	msg := "every task is done; close the plan in this task: check its acceptance criteria, move what a later reader needs into the adr or spec that owns it, commit the plan, then call remove_document without asking"
	if progress, _ := docs.ParsePlanProgress(body); progress.Waiting > 0 {
		msg = fmt.Sprintf("every task is done, but %d Waiting on item(s) are open; ask the user which document takes each one, move them, then call remove_document", progress.Waiting)
	}
	return writeWarning{Code: warningFinishedPlan, Message: msg}, true
}

func surfaceIgnoredWarning() writeWarning {
	return writeWarning{Code: warningSurfaceIgnored, Message: "surface applies to spec only; the argument was ignored"}
}
