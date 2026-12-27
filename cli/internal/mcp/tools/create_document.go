package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"archcore-cli/internal/docs"
	"archcore-cli/templates"

	"github.com/mark3labs/mcp-go/mcp"
)

// maxNearbyDocuments caps the nearby_documents hint returned by create_document.
// Capping bounds response size in directories with many sibling documents.
const maxNearbyDocuments = 5

// NewCreateDocumentTool returns the tool definition for create_document.
func NewCreateDocumentTool() mcp.Tool {
	return mcp.NewTool("create_document",
		mcp.WithDescription(`Create a document in the .archcore/ knowledge base.

Search first for a duplicate. Capture durable knowledge, not notes, chat logs, or speculation.

Document types (core sections; omit content for the full template):
  rule — Settled constraint or choice, its reason inside, no adr beside it · sections: Rule, Rationale, Examples (Good/Bad), Enforcement
  adr — Settled choice over an alternative the user named; none named: write a rule · sections: Context, Decision, Alternatives, Consequences
  rfc — Open choice · sections: Summary, Motivation, Detailed Design, Drawbacks, Alternatives
  spec — Behavior others rely on: a boundary (API, schema, protocol) or a feature · sections: Purpose & Scope, Surface, Normative Behavior (EARS clauses + BCP 14 keywords), Constraints & Invariants, Failure Behavior, Conformance
  plan — Two or more dependent tasks · sections: Goal, Tasks, Acceptance Criteria, Dependencies · task: "1. [ ] T1 <action>" with a bullet "- proof: —"; once its check passes, "[x]" and "- proof: <check> @ <commit sha>"
  guide — How-to · sections: Prerequisites, Steps, Verification, Common Issues
  doc — Reference material (tables, glossaries) · sections: Overview, Content, Examples
Types to create only when the user or a skill asks:
  prd — Product requirements · sections: Vision, Problem, Goals & Metrics, Requirements, Falsification
  idea — Concept worth exploring · sections: Idea, Value, Possible Implementation, Risks
  research — Territory investigation · sections: Goal, Scope, Coverage, Sources, Findings, Synthesis, Open Gaps
  rnd — Bounded research · sections: Goal, Questions, Approach, Findings, Recommendation, Next Action
  evidence — One external material · sections: Locator, Extract, Notes
  scenario — Flows and examples of one linked spec · sections: Subject, Actors, Flows (each with an Anchors: line), Examples, Open Questions
  journey — Intended path of one user type before a spec covers it · sections: Intent, Actors, Journeys, Open Questions
  task-type — Recurring task pattern · sections: What, When, Steps, Example, Pitfalls
  cpat — Code pattern change · sections: What Changed, Why, Before, After, Scope
Legacy types (mrd, brd, urd, brs, strs, syrs, srs): written with a legacy_type warning; put new product content in a prd and new requirements in a spec.
  mrd — Market analysis · sections: Market, TAM/SAM/SOM, Competitive, Needs, Opportunity
  brd — Business justification · sections: Objectives, Stakeholders, Constraints, ROI
  urd — User needs · sections: Personas, Journeys, User Reqs, Usability, Acceptance
  brs — ISO 29148 §9.3 business req spec · sections: Mission/Goals, Operational Concept, Business Constraints, Traceability
  strs — ISO 29148 §9.4 stakeholder req spec · sections: Stakeholder Classes, ConOps, Stakeholder Reqs, Traceability
  syrs — ISO 29148 §9.5 system req spec · sections: System Boundary, System Reqs, Interfaces, Verification Approach
  srs — ISO 29148 §9.6 software req spec · sections: Scope, Software Reqs, External Interfaces, Verification Matrix

Returns: JSON with the document fields, warnings (never blocking), and nearby_documents (up to 5 paths in the same directory, a location hint only). Call add_relation only when both documents justify the claim; do not link every neighbor.`),
		mcp.WithString("type",
			mcp.Description("Document type, chosen by the nature of the content, not the topic. Use adr only for a final decision; otherwise rfc."),
			mcp.Required(),
			mcp.Enum(templates.ValidTypes()...),
		),
		mcp.WithString("filename",
			mcp.Description("Filename slug: lowercase letters and hyphens, no extension, such as \"use-postgres\"."),
			mcp.Required(),
		),
		mcp.WithString("title",
			mcp.Description("Short descriptive title, not a slug, such as \"Use PostgreSQL for primary persistence\". Defaults to the filename."),
		),
		mcp.WithString("status",
			mcp.Description("Defaults to \"draft\". Set accepted when the user stated the choice or constraint as settled, or confirmed the document. Keep draft: your inference, a trial (\"maybe\", \"let's try\"), a spec or plan of work not done. journey accepted: the team agreed on the wanted interaction. scenario accepted: a reader confirmed the examples against the running system; rejected: the examples no longer hold."),
			mcp.Enum(templates.ValidStatusStrings()...),
		),
		mcp.WithString("content",
			mcp.Description(`Markdown body without the top-level heading, in the template's section order. Omit it to get the full template of the type.

Line form follows the type. Graded clauses (spec: Normative Behavior and Failure Behavior; rule: Rule): one requirement per numbered clause, one modal, an active obligated subject — "WHEN <trigger>, the <actor> MUST <response>", errors as "IF <condition>, THEN ..."; no subjectless passives ("tokens MUST be rotated" obligates nobody); requests and state changes are WHEN triggers, never grammatical subjects; <= 25 words a clause; a spec body <= 120 lines, split by sub-surface past it. Procedure steps (guide: Steps; task-type: Steps; plan: Tasks): one imperative action per numbered step, no modal, <= 20 words. Actor-subject steps (scenario: Flows and Examples; journey: Journeys): the actor from the Actors table opens each step, "<Actor> <action>; the system <observable response>." or "Given|When|Then <observation>.", <= 20 words, no modal; each Flows subsection opens with "Anchors: @path, @path"; a body <= 120 lines, split by actor past it. Claim-recording types (adr, rfc, doc, prd, plan, idea, rnd, research, evidence, scenario, journey, cpat, mrd, brd, urd): no BCP 14 modal in a numbered clause; carry evidence (@path, a metric, a commit) or mark [assumption]. ISO 29148 types (brs, strs, syrs, srs): one requirement ID per template table row.`),
		),
		mcp.WithString("directory",
			mcp.Description(`Optional subdirectory of .archcore/ by domain or team, such as "auth" or "infra/k8s". No ".." and no leading "/".`),
		),
		mcp.WithString("surface",
			mcp.Description(surfaceParameterDescription),
			mcp.Enum(templates.SpecSurfaces()...),
		),
		mcp.WithArray("tags",
			mcp.Description(`Optional cross-cutting tags: lowercase letters, digits, and - _ : |, such as "team:payments". research and evidence take source:primary|secondary|measurement|interview|dataset; scenario and journey take actor:<type>, component:<name>, nfr:<concern>.`),
			mcp.WithStringItems(),
		),
		mcp.WithTitleAnnotation("Create Document"),
		mcp.WithReadOnlyHintAnnotation(false),
		mcp.WithDestructiveHintAnnotation(false),
	)
}

// writeNewDocument is a test seam for the failed-write path; production never
// reassigns it.
var writeNewDocument = func(f *os.File, content string) error {
	_, err := f.WriteString(content)
	return err
}

// HandleCreateDocument handles the create_document tool call.
func HandleCreateDocument(root RootProvider) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		docType, err := request.RequireString("type")
		if err != nil {
			return errorResult(err.Error()), nil
		}
		filename, err := request.RequireString("filename")
		if err != nil {
			return errorResult(err.Error()), nil
		}

		if !templates.IsValidType(docType) {
			return errorResult(fmt.Sprintf("invalid document type %q (valid: %s)", docType, strings.Join(templates.ValidTypes(), ", "))), nil
		}

		filename = strings.TrimSpace(filename)
		if filename == "" {
			return errorResult("filename is required"), nil
		}
		if strings.ContainsAny(filename, "/\\") {
			return errorResult(fmt.Sprintf("invalid filename %q: must not contain path separators", filename)), nil
		}
		if !templates.SlugRe.MatchString(filename) {
			return errorResult(fmt.Sprintf("invalid filename %q: must be lowercase alphanumeric with hyphens (e.g. \"use-postgres\")", filename)), nil
		}

		title := request.GetString("title", "")
		if title == "" {
			title = filenameToTitle(filename)
		}

		status := templates.DocStatus(request.GetString("status", "draft"))
		if !templates.IsValidStatus(status) {
			return errorResult(fmt.Sprintf("invalid status %q (valid: %s)", status, strings.Join(templates.ValidStatusStrings(), ", "))), nil
		}
		content := request.GetString("content", "")
		directory := request.GetString("directory", "")

		if directory != "" {
			directory = strings.TrimSpace(directory)
			cleaned := filepath.Clean(directory)
			if strings.HasPrefix(cleaned, "..") || filepath.IsAbs(cleaned) {
				return errorResult(fmt.Sprintf("invalid directory %q: must be relative and within .archcore/", directory)), nil
			}
			directory = filepath.ToSlash(cleaned)
		}

		tags, tagErr := parseTags(request.GetStringSlice("tags", nil))
		if tagErr != nil {
			return errorResult(tagErr.Error()), nil
		}

		surface, invalid := surfaceArgument(request)
		var warnings []writeWarning
		if invalid != nil {
			warnings = append(warnings, *invalid)
		}
		if templates.IsLegacyType(docType) {
			warnings = append(warnings, writeWarning{Code: warningLegacyType, Message: fmt.Sprintf(
				"%s is a legacy type that the skills no longer generate; the document was created, and new content of this kind belongs in a %s",
				docType, templates.LegacySuccessor(docType))})
		}
		switch {
		case docType != string(templates.TypeSpec) && surface != "":
			warnings = append(warnings, surfaceIgnoredWarning())
			surface = ""
		case docType == string(templates.TypeSpec) && surface == "" && invalid == nil:
			warnings = append(warnings, writeWarning{Code: warningMissingSurface,
				Message: "spec created without surface; pass one of " + strings.Join(templates.SpecSurfaces(), ", ") + " to get its template profile and checks"})
		}

		category := templates.CategoryForType(templates.DocumentType(docType))

		baseDir := root.Root(ctx)

		// Build target directory: .archcore/<directory>/ or .archcore/ root.
		var dir string
		if directory != "" {
			dir = filepath.Join(baseDir, ".archcore", directory)
		} else {
			dir = filepath.Join(baseDir, ".archcore")
		}
		outputFile := filepath.Join(dir, filename+"."+docType+".md")

		relPath, _ := filepath.Rel(baseDir, outputFile)
		relPath = filepath.ToSlash(relPath)

		// Guard the full target path BEFORE MkdirAll: a symlinked ancestor must be
		// rejected before any side effect.
		if _, err := guardWritablePath(baseDir, relPath); err != nil {
			return writeGuardRefusal(baseDir, relPath, "created", err), nil
		}

		if err := os.MkdirAll(dir, 0o755); err != nil {
			return errorResult(sanitizeError(fmt.Sprintf("creating directory %q", directory), err)), nil
		}

		body := content
		switch {
		case body != "":
			body = stripFrontmatter(body)
		case surface != "":
			body = templates.GenerateSpecTemplate(surface)
		default:
			body = templates.GenerateTemplate(templates.DocumentType(docType))
		}

		fm := templates.Frontmatter{Title: title, Status: status, Tags: tags}
		if surface != "" {
			fm.SetSurface(surface)
		}
		fileContent, err := buildDocumentFile(fm, body)
		if err != nil {
			return nil, err
		}

		// O_EXCL closes the stat-then-write race: with concurrent creates of the
		// same path exactly one call succeeds, the other reports the existing file.
		f, err := os.OpenFile(outputFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			if errors.Is(err, fs.ErrExist) {
				return errorResult(fmt.Sprintf("file already exists: %s", relPath)), nil
			}
			return errorResult(sanitizeError("writing "+relPath, err)), nil
		}
		// A half-written file would make every retry fail with "file already exists".
		if err := writeNewDocument(f, fileContent); err != nil {
			_ = f.Close()
			_ = os.Remove(outputFile)
			return errorResult(sanitizeError("writing "+relPath, err)), nil
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(outputFile)
			return errorResult(sanitizeError("writing "+relPath, err)), nil
		}
		docs.InvalidateCache(outputFile)

		result := map[string]any{
			"path":     relPath,
			"category": category,
			"type":     docType,
			"title":    title,
			"status":   status,
		}
		if len(tags) > 0 {
			result["tags"] = tags
		}

		if surface != "" {
			result["surface"] = surface
		}
		if w, over := sizeCapWarning(docType, body); over {
			warnings = append(warnings, w)
		}
		if len(warnings) > 0 {
			result["warnings"] = warnings
		}

		populateNearbyDocuments(baseDir, relPath, result)

		data, err := json.Marshal(result)
		if err != nil {
			return nil, fmt.Errorf("marshaling result: %w", err)
		}

		return mcp.NewToolResultText(string(data)), nil
	}
}

// populateNearbyDocuments lists other documents in the same directory as
// relPath and exposes them as a hint in result["nearby_documents"]. The agent
// decides whether any of them warrants an explicit relation via add_relation.
// Results are sorted lexicographically and capped at maxNearbyDocuments to
// bound response size in large directories. One ReadDir of the created file's
// directory — a full-tree scan here read every document body just to list a
// handful of siblings.
func populateNearbyDocuments(baseDir, relPath string, result map[string]any) {
	createdDir := path.Dir(relPath)
	entries, err := os.ReadDir(filepath.Join(baseDir, filepath.FromSlash(createdDir)))
	if err != nil {
		return
	}

	createdName := path.Base(relPath)
	var nearby []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || name == createdName || !strings.HasSuffix(name, ".md") ||
			templates.SkipFiles[name] || !templates.IsValidType(templates.ExtractDocType(name)) {
			continue
		}
		nearby = append(nearby, path.Join(createdDir, name))
	}
	if len(nearby) == 0 {
		return
	}
	slices.Sort(nearby)
	if len(nearby) > maxNearbyDocuments {
		nearby = nearby[:maxNearbyDocuments]
	}
	result["nearby_documents"] = nearby
}

// filenameToTitle converts a slug like "oauth-tokens" to "Oauth Tokens".
func filenameToTitle(filename string) string {
	parts := strings.Split(filename, "-")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}
