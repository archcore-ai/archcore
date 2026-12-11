package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"archcore-cli/internal/advisory"
	"archcore-cli/internal/config"
	"archcore-cli/internal/docs"
	"archcore-cli/internal/sync"
	"archcore-cli/templates"

	"github.com/mark3labs/mcp-go/mcp"
)

// Ordered type priority for relevance sort (lower rank = higher priority).
// Anything not listed falls back to typePriorityDefault.
const typePriorityDefault = 100

var typePriority = map[templates.DocumentType]int{
	"rule":      1,
	"adr":       2,
	"rfc":       3,
	"spec":      4,
	"cpat":      5,
	"guide":     6,
	"plan":      7,
	"idea":      8,
	"rnd":       9,
	"prd":       10,
	"brs":       11,
	"syrs":      12,
	"srs":       13,
	"strs":      14,
	"mrd":       15,
	"brd":       16,
	"urd":       17,
	"doc":       18,
	"task-type": 19,
}

const (
	searchDefaultLimit = 50
	searchMaxLimit     = 200
	// In full mode each result carries the document body, so the default and
	// max result counts are smaller to keep a single response token-bounded.
	searchFullDefaultLimit = 3
	searchFullMaxLimit     = 20
	excerptWindow          = 120
	// searchMatchCap bounds the evidence one row carries per filter. A document
	// that cited one path 39 times made evidence 60-70% of an overflowed
	// response (read-tool-responses-survive-host-truncation.adr).
	searchMatchCap = 5
	// searchRelationCap bounds each relation array of a row, which a hub
	// document otherwise grows with its degree. get_document returns the full
	// graph of one document.
	searchRelationCap = 5
	// searchNearMissCap bounds the near misses of an empty all-words response:
	// enough to name the closest documents without turning an empty answer into
	// a result page (search-documents.spec §13.4).
	searchNearMissCap = 3
	// searchCandidateCap bounds the ranked rows full mode names after its page
	// (full-mode-names-the-next-ranked-rows.adr, search-documents.spec §14.1).
	searchCandidateCap = 20
)

// searchMode is the output-detail vocabulary of the mode parameter (§G typed
// enum; the wire values are unchanged).
type searchMode string

const (
	searchModeSnippets searchMode = "snippets" // excerpt windows only (default)
	searchModeFull     searchMode = "full"     // also include each matched doc's body inline
)

// contentMatchMode is how content tokens must match against a document
// (global-recall-guarantees.rfc).
type contentMatchMode string

const (
	matchModeExact contentMatchMode = "exact" // the whole query as one substring (pre-tokenization behavior)
	matchModeAll   contentMatchMode = "all"   // every whitespace token must occur (default)
	matchModeAny   contentMatchMode = "any"   // at least one token must occur
)

// contentFreqCap bounds the occurrence-count contribution to the ranking score,
// so one term-stuffed document cannot outrank every structural (title/heading)
// hit (bounded-and-deterministic-output.rule).
const contentFreqCap = 20

const searchDocumentsDescriptionTemplate = `Search .archcore/ documents of the local project and every mounted global source. Prefer it to list_documents + get_document.

Before you change, test, or explain a file, call it with for_path set to that file: it returns the documents naming the file or its directories, then accepted rules naming no path. for_path combines with types, status, and source only.

Otherwise give at least one filter (path_ref, content, types, status), combined as AND. content matches every word by default, in any order; match="exact" takes one literal substring, match="any" at least one word.

Returns JSON, summary first:
- coverage: documents scanned per source. Empty results under match="all" mean no admitted document holds every word; near_misses then lists up to 3 holding at least half, and missing names the words each lacks. Open those documents before you broaden the words or conclude absence.
- hits: matches per source before the cut; truncated: true when the byte budget cut rows.
- index: path, title, source_id of every admitted row; under mode="full", candidates names the next %d, candidates_more the rest. Open one with get_document, not a new search.
- results: at most 5 matches and 5 relations per direction per row; matches_total and the relation totals count the rest. Under for_path a row's reason says why it applies to the file, size is its body bytes, outline its H2 headings for get_document sections; omitted counts matched and general rows the caps cut; more_matched and more_general name the calls returning them.
Read source_kind and source_root per row; top-level source is the call's project. A global row is part of the answer; on a conflict the local one is authoritative.

mode="full" adds each body inline, default limit 3; a long body arrives cut, with body_truncated: true and body_bytes. Call get_document for the rest and before update_document; never write back a shortened body.

If the host shows only part of this result, hits and index at its start still name every matching source; read those before you answer.`

var searchDocumentsDescription = fmt.Sprintf(searchDocumentsDescriptionTemplate, searchCandidateCap)

// fullModeCandidates returns up to searchCandidateCap ranked rows that are not on
// the page, in rank order, and how many ranked rows remain after them.
func fullModeCandidates(ranked, page []searchResult) ([]searchIndexEntry, int) {
	onPage := make(map[string]bool, len(page))
	for _, r := range page {
		onPage[r.SourceID+"\x00"+r.Path] = true
	}
	var out []searchIndexEntry
	more := 0
	for _, r := range ranked {
		switch {
		case onPage[r.SourceID+"\x00"+r.Path]:
		case len(out) == searchCandidateCap:
			more++
		default:
			out = append(out, searchIndexEntry{Path: r.Path, Title: r.Title, SourceID: r.SourceID})
		}
	}
	return out, more
}

// matchKind is the match-evidence vocabulary carried on the wire in
// searchMatch.Kind (§G typed enum; a typed string alias marshals identically,
// so the wire bytes are unchanged). The path_ref kinds derive from the
// candidate kinds of docs.PathRef.
type matchKind string

const (
	matchKindExplicit matchKind = "path_ref_explicit"
	matchKindMention  matchKind = "path_ref_mention"
	matchKindContent  matchKind = "content"
)

// explicitRefKind exists because the search handler's corpus variable is named
// docs and shadows the package where the kind is declared.
const explicitRefKind = docs.RefKindExplicit

// searchMatch is one piece of evidence tying a document to the query.
type searchMatch struct {
	Kind        matchKind `json:"kind"`
	Ref         string    `json:"ref"`
	Specificity int       `json:"specificity"`
	Excerpt     string    `json:"excerpt"`
}

// searchDocumentsResult is the response envelope. Coverage maps each searched
// source id to its scanned document count, so an empty result set is a verified
// absence rather than an unfalsifiable blank (global-recall-guarantees.rfc).
//
// The field order is the wire order: a host that stores an oversized result
// shows the agent only its first bytes, so what each source held comes before
// the rows (read-tool-responses-survive-host-truncation.adr).
type searchDocumentsResult struct {
	Coverage map[string]int `json:"coverage"`
	Hits     map[string]int `json:"hits"`
	// Truncated reports that the byte budget kept fewer rows in Results, fewer
	// entries in Index than the limit admitted, or fewer near misses than the cap kept.
	Truncated bool               `json:"truncated"`
	Index     []searchIndexEntry `json:"index"`
	// Candidates is the §7 ranking continued past a full-mode page (search-documents.spec §14).
	Candidates []searchIndexEntry `json:"candidates,omitempty"`
	// CandidatesMore counts the ranked rows past Candidates (caps-decompose-over-truncate.rule, clause 6).
	CandidatesMore int `json:"candidates_more,omitempty"`
	// NearMisses is present only while search-documents.spec §13.1 holds, and []
	// there when nothing qualifies, so its absence identifies an older CLI.
	NearMisses []searchNearMiss `json:"near_misses,omitzero"`
	// Omitted is present only under for_path, when a row cap cut rows.
	Omitted *fileContextOmission `json:"omitted,omitempty"`
	Results []searchResult       `json:"results"`
}

// fileContextOmission counts the for_path rows the caps cut and names the
// calls that return them (file-context-resolution.spec behavior 10).
type fileContextOmission struct {
	Matched     int    `json:"matched,omitempty"`
	MoreMatched string `json:"more_matched,omitempty"`
	General     int    `json:"general,omitempty"`
	MoreGeneral string `json:"more_general,omitempty"`
}

// searchNearMiss is a document that holds at least half, but not all, of the
// distinct words of an empty all-words query (search-documents.spec §13).
type searchNearMiss struct {
	Path     string   `json:"path"`
	Title    string   `json:"title"`
	SourceID string   `json:"source_id"`
	Missing  []string `json:"missing"`
}

// nearMissCandidate carries the ranking keys of a document that failed an
// all-words query beside the distinct query words it lacks.
type nearMissCandidate struct {
	row     searchResult
	missing []string
}

// searchIndexEntry is the identity of one page row.
type searchIndexEntry struct {
	Path     string `json:"path"`
	Title    string `json:"title"`
	SourceID string `json:"source_id"`
}

// searchResult is the per-document row returned by search_documents.
type searchResult struct {
	Path    string                 `json:"path"`
	Title   string                 `json:"title"`
	Type    templates.DocumentType `json:"type"`
	Status  templates.DocStatus    `json:"status,omitempty"`
	ModTime time.Time              `json:"mtime"`
	Tags    []string               `json:"tags,omitempty"`
	// Source annotation, mirroring LocalDocument so all three read tools
	// (list_documents, get_document, search_documents) carry the same machine-
	// checkable local/source distinction. local-overrides-source.rule requires
	// agents to read these rather than guess authority from the path.
	SourceID   string          `json:"source_id"`
	SourceKind docs.SourceKind `json:"source_kind"`
	SourceRoot string          `json:"source_root,omitempty"`
	Matches    []searchMatch   `json:"matches"`
	// Reason says why the row applies to the for_path file; empty outside that mode.
	Reason advisory.ContextReason `json:"reason,omitempty"`
	// The three totals appear only on a row the caps below cut.
	MatchesTotal int `json:"matches_total,omitempty"`
	// Size, Outline, and OutlineMore appear only under for_path, so an agent can
	// ask get_document for the sections it needs (file-context-resolution.spec).
	Size        int      `json:"size,omitempty"`
	Outline     []string `json:"outline,omitempty"`
	OutlineMore int      `json:"outline_more,omitempty"`
	// Body is the full document body (frontmatter stripped), populated only in
	// mode=full so callers can read the matched doc without a get_document call.
	Body string `json:"body,omitempty"`
	// BodyTruncated and BodyBytes mark a body the byte budget shortened;
	// BodyBytes is the length of the whole body.
	BodyTruncated          bool               `json:"body_truncated,omitempty"`
	BodyBytes              int                `json:"body_bytes,omitempty"`
	IncomingRelations      []DocumentRelation `json:"incoming_relations"`
	IncomingRelationsTotal int                `json:"incoming_relations_total,omitempty"`
	OutgoingRelations      []DocumentRelation `json:"outgoing_relations"`
	OutgoingRelationsTotal int                `json:"outgoing_relations_total,omitempty"`

	// Private ranking keys, not serialized. score folds the match specificity
	// (path_ref contributes its maximum, content the per-token sum) and the
	// capped occurrence count; effectiveMtime is the mtime
	// for a local document and the zero time for a global one — a vendored
	// global's mtime is its clone date, not a relevance signal, and on a full
	// tie a local document ranks first (search-documents.spec).
	score          int
	typeRank       int
	effectiveMtime time.Time
}

// NewSearchDocumentsTool returns the tool definition for search_documents.
func NewSearchDocumentsTool() mcp.Tool {
	return mcp.NewTool("search_documents",
		mcp.WithDescription(searchDocumentsDescription),
		mcp.WithString("for_path",
			mcp.Description("One repository file, relative to the project or absolute. Returns the documents that constrain an edit to it, ranked, then the accepted rules that name no path. An absolute path in another project searches that project. Cannot be combined with path_ref or content."),
		),
		mcp.WithString("path_ref",
			mcp.Description("Match documents that reference this path (either @-notation or qualified bare paths) in their body."),
		),
		mcp.WithString("content",
			mcp.Description("Case-insensitive word search against title + body. Default: every whitespace-separated word must occur somewhere in the document, in any order (match=\"all\"). No stemming — singular/plural forms do not match."),
		),
		mcp.WithString("match",
			mcp.Description("How content words must match. \"all\" (default): every word occurs somewhere in the document. \"any\": at least one word occurs. \"exact\": the whole content string as one literal substring."),
			mcp.Enum(string(matchModeAll), string(matchModeAny), string(matchModeExact)),
		),
		mcp.WithString("source",
			mcp.Description("Scope the search to one source: \"local\" (the project's own documents), \"global\" (every mounted global source), or a declared global source id."),
		),
		mcp.WithArray("types",
			mcp.Description("Filter by one or more document types (e.g. [\"adr\", \"rule\"])."),
			mcp.WithStringItems(),
		),
		mcp.WithString("status",
			mcp.Description("Filter by frontmatter status."),
			mcp.Enum(templates.ValidStatusStrings()...),
		),
		mcp.WithString("mtime_after",
			mcp.Description("Only include documents modified after this time. Accepts RFC3339 (ISO-8601) or a relative value like \"24h\", \"30d\", \"90d\"."),
		),
		mcp.WithString("sort",
			mcp.Description("Result ordering. \"relevance\" (default) = match score DESC (summed match specificity plus a capped content occurrence count) → type priority → mtime DESC (a global's mtime ranks as zero) → path. \"mtime\" = pure mtime DESC."),
			mcp.Enum("relevance", "mtime"),
		),
		mcp.WithString("mode",
			mcp.Description("Output detail. \"snippets\" (default) returns only excerpt windows around matches. \"full\" additionally returns each matched document's body inline (frontmatter stripped); a long body arrives shortened with body_truncated: true. Full mode defaults to limit=3 (max 20)."),
			mcp.Enum(string(searchModeSnippets), string(searchModeFull)),
		),
		mcp.WithNumber("limit",
			mcp.Description("Maximum number of results to return. Defaults and caps are mode-dependent: snippets=50 default/200 max, full=3 default/20 max. Values above the cap are clamped; 0 or omitted maps to the mode default. The response byte budget can return fewer rows than the limit; truncated then reads true. Ignored under for_path, which has its own caps."),
		),
		mcp.WithTitleAnnotation("Search Documents"),
		mcp.WithReadOnlyHintAnnotation(true),
		alwaysLoad(),
	)
}

// HandleSearchDocuments handles the search_documents tool call.
func HandleSearchDocuments(root RootProvider) func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		pathRefFilter := strings.TrimSpace(request.GetString("path_ref", ""))
		contentFilter := request.GetString("content", "")
		types, typesErr := parseTypes(request)
		if typesErr != nil {
			return typesErr, nil
		}
		status := templates.DocStatus(request.GetString("status", ""))
		// The server does not validate arguments against the schema enum, so an
		// unchecked typo would return an empty page that reads as a verified absence.
		if status != "" && !templates.IsValidStatus(status) {
			return errorResult(fmt.Sprintf("invalid status %q (valid: %s)", status, strings.Join(templates.ValidStatusStrings(), ", "))), nil
		}
		mtimeAfterRaw := strings.TrimSpace(request.GetString("mtime_after", ""))
		sortMode := request.GetString("sort", "relevance")
		mode := searchMode(request.GetString("mode", string(searchModeSnippets)))
		matchMode := contentMatchMode(request.GetString("match", string(matchModeAll)))
		if matchMode != matchModeExact && matchMode != matchModeAny {
			matchMode = matchModeAll
		}
		sourceFilter := strings.TrimSpace(request.GetString("source", ""))
		baseDir := root.Root(ctx)

		// Validate the scope before scanning ("validate then act"): a typo'd
		// source must fail loudly, not return an empty page that an agent could
		// read as a verified absence.
		if !validSourceScope(baseDir, sourceFilter) {
			return errorResult(fmt.Sprintf("invalid source %q (valid: \"local\", \"global\", or a declared global source id)", sourceFilter)), nil
		}
		// 0 / omitted => mode-dependent default (full mode is smaller because each
		// result carries a body).
		limitFloat := request.GetFloat("limit", 0)

		forPath := strings.TrimSpace(request.GetString("for_path", ""))
		if forPath == "" && pathRefFilter == "" && contentFilter == "" && len(types) == 0 && status == "" {
			return errorResult("specify at least one filter (path_ref, content, types, status, or for_path)"), nil
		}
		// Validated before the for_path branch: its caps replace limit, but a negative limit stays an error (search-documents.spec §1.2).
		if limitFloat < 0 {
			return errorResult("limit must be non-negative"), nil
		}
		if forPath != "" {
			if pathRefFilter != "" || contentFilter != "" {
				return errorResult("for_path cannot be combined with path_ref or content"), nil
			}
			return searchFileContext(ctx, baseDir, forPath, sourceFilter, types, status)
		}

		limit := searchLimit(limitFloat, mode)

		mtimeAfter, err := parseMtimeAfter(mtimeAfterRaw)
		if err != nil {
			return errorResult("invalid mtime_after: " + err.Error()), nil
		}

		// The content query as match tokens. exact keeps the whole string as one
		// token — including a whitespace-only one, the pre-tokenization substring
		// behavior; all/any split on whitespace and reject a wordless query, which
		// could otherwise only ever produce an empty result
		// (global-recall-guarantees.rfc).
		var tokens []string
		if contentFilter != "" {
			if matchMode == matchModeExact {
				tokens = []string{strings.ToLower(contentFilter)}
			} else {
				for word := range strings.FieldsSeq(strings.ToLower(contentFilter)) {
					if folded := strings.TrimSpace(foldSeparators(word)); folded != "" {
						tokens = append(tokens, folded)
					}
				}
				if len(tokens) == 0 {
					return errorResult("content must contain at least one word"), nil
				}
			}
		}
		distinctTokens := dedupeWords(tokens)
		nearMissesPossible := matchMode == matchModeAll && len(distinctTokens) >= 2
		var nearMissCandidates []nearMissCandidate

		// Only load bodies when we actually need them. Pure metadata queries
		// (types / status / mtime_after) never inspect body content, so we
		// avoid holding up to N×body_size on the heap for the request.
		needsBody := pathRefFilter != "" || contentFilter != "" || mode == searchModeFull
		var docs []LocalDocument
		if needsBody {
			docs, err = scanDocumentsFull(baseDir)
		} else {
			docs, err = scanDocuments(baseDir)
		}
		if err != nil {
			return errorResult(sanitizeError("scanning documents", err)), nil
		}

		// Load manifest for relations. A present-but-invalid manifest is a tool
		// error, consistent with get_document and list_relations — a silently
		// empty relation set is exactly the incomplete-context failure the
		// globals work eliminated (missing file = empty manifest, not an error).
		manifest, mErr := sharedManifestStore.load(baseDir)
		if mErr != nil {
			return errorResult(sanitizeError("loading manifest", mErr)), nil
		}
		// One relation index per call: RelationsFor is a linear scan of ALL
		// relations, and calling it per matched document made enrichment
		// O(matched docs × relations).
		outgoingIdx, incomingIdx := buildRelationIndex(manifest.Relations)

		// Coverage counts every scanned document per source, after the source
		// scope and before the query filters: it answers "what did this call
		// search", not "what matched".
		coverage := make(map[string]int)
		// Hits counts matches per source before the page cut: what a source held,
		// where the index and the rows say what the page kept.
		hits := make(map[string]int)

		results := make([]searchResult, 0, len(docs))
		for _, doc := range docs {
			if !sourceAdmits(sourceFilter, doc.SourceID, doc.SourceKind) {
				continue
			}
			coverage[doc.SourceID]++

			// Metadata filters (AND).
			if len(types) > 0 && !slices.Contains(types, doc.Type) {
				continue
			}
			if status != "" && doc.Status != status {
				continue
			}
			if !mtimeAfter.IsZero() && !doc.ModTime.After(mtimeAfter) {
				continue
			}

			// Match evidence accumulators. specSum and freq feed the internal
			// ranking score; the matches slice is the wire evidence.
			matches := make([]searchMatch, 0)
			matchesTotal := 0
			specSum := 0
			freq := 0

			// path_ref filter. Only the MAXIMUM specificity feeds the score:
			// repeating a path is citation, not extra relevance. Content is the
			// deliberate asymmetry — its per-token evidence sums, and stuffing is
			// bounded by contentFreqCap instead.
			if pathRefFilter != "" {
				refHits := rankPathRefs(doc.Content, pathRefFilter)
				if len(refHits) == 0 {
					continue
				}
				specSum += refHits[0].specificity
				matchesTotal += len(refHits)
				for _, h := range refHits[:min(len(refHits), searchMatchCap)] {
					kind := matchKindMention
					if h.Kind == explicitRefKind {
						kind = matchKindExplicit
					}
					matches = append(matches, searchMatch{
						Kind:        kind,
						Ref:         h.Raw,
						Specificity: h.specificity,
						Excerpt:     buildExcerpt(doc.Content, h.Start, len(h.Raw)),
					})
				}
			}

			// content filter.
			if contentFilter != "" {
				// After the first match no near miss can be emitted, so the
				// remaining misses stop scanning at their first absent word.
				countMissing := nearMissesPossible && len(results) == 0
				contentMatches, contentSpecSum, contentFreq, found, missing := scoreContent(doc.Title, doc.Slug, doc.Content, tokens, matchMode, countMissing)
				if !found {
					// No content hit means we drop the doc. If path_ref is also
					// active, AND semantics say content must also match.
					if countMissing {
						if len(distinctTokens) < len(tokens) {
							missing = dedupeWords(missing)
						}
						if len(missing) <= len(distinctTokens)/2 {
							typeRank, effectiveMtime := computeRelevanceKeys(doc)
							nearMissCandidates = append(nearMissCandidates, nearMissCandidate{
								row: searchResult{
									Path: doc.Path, Title: doc.Title, SourceID: doc.SourceID,
									score: 100*(specSum+contentSpecSum) + contentFreq, typeRank: typeRank, effectiveMtime: effectiveMtime,
								},
								missing: missing,
							})
						}
					}
					continue
				}
				matchesTotal += len(contentMatches)
				matches = append(matches, capContentMatches(contentMatches)...)
				specSum += contentSpecSum
				freq = contentFreq
			}

			// When no content/path_ref filter was provided, matches stays empty
			// — that's the pure-metadata case: we still return the doc.

			rank, effectiveMtime := computeRelevanceKeys(doc)

			result := searchResult{
				Path:           doc.Path,
				Title:          doc.Title,
				Type:           doc.Type,
				Status:         doc.Status,
				ModTime:        doc.ModTime,
				Tags:           doc.Tags,
				SourceID:       doc.SourceID,
				SourceKind:     doc.SourceKind,
				SourceRoot:     doc.SourceRoot,
				Matches:        matches,
				score:          100*specSum + freq,
				typeRank:       rank,
				effectiveMtime: effectiveMtime,
			}

			// In full mode, attach the body so the caller can read the doc
			// without a separate get_document round-trip. Content is present
			// because needsBody forced scanDocumentsFull above.
			if mode == searchModeFull {
				result.Body = stripFrontmatter(doc.Content)
			}

			if matchesTotal > len(matches) {
				result.MatchesTotal = matchesTotal
			}

			relPath := normalizeRelPath(doc.Path)
			outgoing := make([]DocumentRelation, 0, len(outgoingIdx[relPath]))
			for _, r := range outgoingIdx[relPath] {
				outgoing = append(outgoing, DocumentRelation{Path: ".archcore/" + r.Target, Type: string(r.Type)})
			}
			incoming := make([]DocumentRelation, 0, len(incomingIdx[relPath]))
			for _, r := range incomingIdx[relPath] {
				incoming = append(incoming, DocumentRelation{Path: ".archcore/" + r.Source, Type: string(r.Type)})
			}
			result.OutgoingRelations, result.OutgoingRelationsTotal = capRelations(outgoing)
			result.IncomingRelations, result.IncomingRelationsTotal = capRelations(incoming)

			results = append(results, result)
			hits[doc.SourceID]++
		}
		for sourceID := range coverage {
			if _, matched := hits[sourceID]; !matched {
				hits[sourceID] = 0
			}
		}

		sortResults(results, sortMode)

		ranked := results
		if limit > 0 && len(results) > limit {
			results = ensureSourceRepresentation(results, limit, sortMode)
		}

		index := make([]searchIndexEntry, len(results))
		for i, r := range results {
			index[i] = searchIndexEntry{Path: r.Path, Title: r.Title, SourceID: r.SourceID}
		}

		index, indexCut, err := capIndex(index)
		if err != nil {
			return nil, err
		}
		response := searchDocumentsResult{Coverage: coverage, Hits: hits, Index: index, Results: []searchResult{}}
		if mode == searchModeFull && len(results) > 0 {
			var candidatesCut int
			response.Candidates, response.CandidatesMore = fullModeCandidates(ranked, results)
			if response.Candidates, candidatesCut, err = capCandidates(response.Candidates); err != nil {
				return nil, err
			}
			response.CandidatesMore += candidatesCut
		}
		if nearMissesPossible && len(results) == 0 {
			response.NearMisses = rankNearMisses(nearMissCandidates)
		}
		head, err := json.Marshal(response)
		if err != nil {
			return nil, fmt.Errorf("marshaling result head: %w", err)
		}
		// Each missing list grows with the query, so near misses leave from the
		// tail until the head fits the byte budget (search-documents.spec §13.7).
		nearMissCut := false
		for len(head)+projectFieldBytes(ctx, baseDir) > searchResponseByteBudget && len(response.NearMisses) > 0 {
			response.NearMisses = response.NearMisses[:len(response.NearMisses)-1]
			nearMissCut = true
			if head, err = json.Marshal(response); err != nil {
				return nil, fmt.Errorf("marshaling result head: %w", err)
			}
		}
		// Candidates leave before any row does (search-documents.spec §14.4).
		if len(response.Candidates) > 0 {
			if head, err = fitCandidates(&response, ranked, len(results), projectFieldBytes(ctx, baseDir), sortMode); err != nil {
				return nil, err
			}
		}
		response.Results, response.Truncated, err = fitSearchPage(ranked, len(results), len(head)+projectFieldBytes(ctx, baseDir), sortMode)
		if err != nil {
			return nil, err
		}
		response.Truncated = response.Truncated || indexCut || nearMissCut

		data, err := json.Marshal(response)
		if err != nil {
			return nil, fmt.Errorf("marshaling result: %w", err)
		}

		return mcp.NewToolResultText(string(data)), nil
	}
}

// validSourceScope reports whether scope names a queryable source: empty (no
// scope), one of the two kinds, or a declared source id. The ReadGlobals call is an advisory read, fail-open by design: on
// an unreadable settings.json the declared-id set degrades to empty and only
// the id form is rejected — the read tools stay available, while `archcore
// mcp` startup separately fails closed on invalid settings (checkGlobals).
func validSourceScope(baseDir, scope string) bool {
	switch scope {
	case "", string(docs.SourceKindLocal), string(docs.SourceKindGlobal):
		return true
	}
	for _, gs := range config.ReadGlobals(baseDir) {
		if gs.ID == scope {
			return true
		}
	}
	return false
}

// sourceAdmits reports whether the source scope admits a document. An empty
// scope admits everything; "local" and "global" match the kind; anything else
// matches a declared source id exactly.
func sourceAdmits(scope, sourceID string, kind docs.SourceKind) bool {
	switch scope {
	case "":
		return true
	case string(docs.SourceKindLocal):
		return kind == docs.SourceKindLocal
	case string(docs.SourceKindGlobal):
		return kind == docs.SourceKindGlobal
	default:
		return sourceID == scope
	}
}

// scoreContent matches the content tokens against one document and returns the
// wire evidence, the specificity sum, and the capped occurrence count.
//
// Per-token specificity: 3 in the title, 2 in a markdown heading, 1 in the
// body. matchModeAll requires every token; matchModeAny at least one;
// matchModeExact arrives here as a single whole-query token
// (global-recall-guarantees.rfc).
//
// With countMissing, an all-mode miss does not end the scan: the present tokens
// still score, so a near miss gets its rank and its missing tokens
// (search-documents.spec §13).
func scoreContent(title, slug, body string, tokens []string, matchMode contentMatchMode, countMissing bool) (matches []searchMatch, specSum, freq int, found bool, missing []string) {
	if len(tokens) == 0 {
		return nil, 0, 0, false, nil
	}
	lowerTitle := strings.ToLower(title)
	lowerSlug := strings.ToLower(slug)
	lowerBody := strings.ToLower(body)
	// exact stays a literal substring search; all and any compare folded text
	// against the folded query words (search-matches-the-slug-and-folds-separators.adr).
	// A word that folded to no space matches the same bytes in either text, so
	// only a compound word pays for the folded copy of the body.
	if matchMode != matchModeExact && slices.ContainsFunc(tokens, isCompoundWord) {
		lowerTitle, lowerSlug, lowerBody = foldSeparators(lowerTitle), foldSeparators(lowerSlug), foldSeparators(lowerBody)
	}
	// Heading lines, extracted lazily on the first body-tier token: a title hit
	// never pays the line scan, and the extraction runs at most once per doc.
	lowerHeadings := ""
	headingsBuilt := false

	for _, token := range tokens {
		spec := 0
		var excerpt string
		switch {
		case strings.Contains(lowerTitle, token):
			spec = 3
			excerpt = buildExcerpt(title, strings.Index(lowerTitle, token), len(token))
		case strings.Contains(lowerSlug, token):
			spec = 3
			excerpt = slug
		case strings.Contains(lowerBody, token):
			if !headingsBuilt {
				lowerHeadings = headingLines(lowerBody)
				headingsBuilt = true
			}
			spec = 1
			if strings.Contains(lowerHeadings, token) {
				spec = 2
			}
			excerpt = buildExcerpt(body, strings.Index(lowerBody, token), len(token))
		default:
			if matchMode == matchModeAny {
				continue
			}
			if !countMissing {
				return nil, 0, 0, false, nil // all/exact: one absent token drops the doc
			}
			missing = append(missing, token)
			continue
		}
		matches = append(matches, searchMatch{
			Kind:        matchKindContent,
			Ref:         token,
			Specificity: spec,
			Excerpt:     excerpt,
		})
		specSum += spec
		freq += strings.Count(lowerBody, token) + strings.Count(lowerTitle, token)
	}
	freq = min(freq, contentFreqCap)
	if len(missing) > 0 {
		return nil, specSum, freq, false, missing
	}
	if len(matches) == 0 {
		return nil, 0, 0, false, nil
	}
	return matches, specSum, freq, true, nil
}

func isCompoundWord(token string) bool {
	return strings.Contains(token, " ")
}

// foldSeparators replaces the characters that join a compound name with a
// space, one byte for one byte, so that an offset into the folded text is an
// offset into the source and "acme-id-sdk" meets "@acme-id/sdk".
func foldSeparators(s string) string {
	if !strings.ContainsAny(s, "-_/.@:") {
		return s
	}
	folded := []byte(s)
	for i, b := range folded {
		switch b {
		case '-', '_', '/', '.', '@', ':':
			folded[i] = ' '
		}
	}
	return string(folded)
}

// headingLines returns the markdown heading lines of body joined by newlines.
func headingLines(body string) string {
	var b strings.Builder
	for line := range strings.Lines(body) {
		if strings.HasPrefix(line, "#") {
			b.WriteString(line)
		}
	}
	return b.String()
}

// pathRefHit is one path reference that shares at least one segment with the
// filter.
type pathRefHit struct {
	docs.PathRef
	specificity int
}

// rankPathRefs returns the references in body that match filter, best first:
// specificity, then an explicit @-reference before a bare mention, then body
// order. The order exists so that searchMatchCap cuts the weakest evidence.
func rankPathRefs(body, filter string) []pathRefHit {
	target := strings.TrimPrefix(filter, "@")
	var hits []pathRefHit
	for _, r := range docs.FilterBareMentions(docs.ExtractPathRefs(body)) {
		spec := computeSpecificity(strings.TrimPrefix(r.Raw, "@"), target)
		if spec > 0 {
			hits = append(hits, pathRefHit{PathRef: r, specificity: spec})
		}
	}
	slices.SortStableFunc(hits, func(a, b pathRefHit) int {
		if c := cmp.Compare(b.specificity, a.specificity); c != 0 {
			return c
		}
		if a.Kind != b.Kind {
			if a.Kind == docs.RefKindExplicit {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Start, b.Start)
	})
	return hits
}

// capContentMatches keeps query-word order for a row under the cap, and the
// most specific words for a row over it.
func capContentMatches(matches []searchMatch) []searchMatch {
	if len(matches) <= searchMatchCap {
		return matches
	}
	slices.SortStableFunc(matches, func(a, b searchMatch) int {
		return cmp.Compare(b.Specificity, a.Specificity)
	})
	return matches[:searchMatchCap]
}

// capRelations orders relations by path, then type, and keeps
// searchRelationCap of them. The total is zero when nothing was cut.
func capRelations(relations []DocumentRelation) (kept []DocumentRelation, total int) {
	slices.SortFunc(relations, func(a, b DocumentRelation) int {
		if c := cmp.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return cmp.Compare(a.Type, b.Type)
	})
	if len(relations) <= searchRelationCap {
		return relations, 0
	}
	return relations[:searchRelationCap], len(relations)
}

// ensureSourceRepresentation cuts results to limit while keeping every matching
// source represented: a source whose rows the cut would remove entirely gets its
// top row swapped in over the lowest-ranked row of an over-represented source
// (global-recall-guarantees.rfc). Sources claim their slot in rank order of
// their own top row, so when there are more sources than slots the best-ranked
// ones win deterministically. The page is re-sorted before returning.
func ensureSourceRepresentation(results []searchResult, limit int, sortMode string) []searchResult {
	page := representSources(results, limit, func(r searchResult) string { return r.SourceID })
	sortResults(page, sortMode)
	return page
}

// representSources is the swap of search-documents.spec §8.2–§8.3 over ranked
// rows of any kind; the caller re-sorts the page it returns.
func representSources[T any](ranked []T, limit int, sourceOf func(T) string) []T {
	if len(ranked) <= limit {
		return slices.Clone(ranked)
	}
	page := slices.Clone(ranked[:limit])

	onPage := make(map[string]int, 4) // source id -> rows on the page
	for _, r := range page {
		onPage[sourceOf(r)]++
	}

	// Missing sources, in rank order of their top row past the cut.
	for _, r := range ranked[limit:] {
		if _, present := onPage[sourceOf(r)]; present {
			continue
		}
		// Evict from the end: the lowest-ranked row whose source keeps
		// another row, so one guarantee never breaks an earlier one.
		evicted := false
		for i := len(page) - 1; i >= 0; i-- {
			if onPage[sourceOf(page[i])] > 1 {
				onPage[sourceOf(page[i])]--
				page[i] = r
				onPage[sourceOf(r)] = 1
				evicted = true
				break
			}
		}
		if !evicted {
			break // every page row is its source's last — no slot left
		}
	}
	return page
}

// rankNearMisses orders the candidates by the query words they hold, then by
// the relevance keys, and keeps searchNearMissCap of them with every source
// that has one represented (search-documents.spec §13.3–§13.5). The result is
// never nil, because search-documents.spec §13.5 serializes an empty set as [].
func rankNearMisses(candidates []nearMissCandidate) []searchNearMiss {
	// Every document of the corpus can be a candidate, so the sort moves
	// pointers rather than whole rows.
	ranked := make([]*nearMissCandidate, len(candidates))
	for i := range candidates {
		ranked[i] = &candidates[i]
	}
	byWordsHeld := func(a, b *nearMissCandidate) int {
		if c := cmp.Compare(len(a.missing), len(b.missing)); c != 0 {
			return c
		}
		return compareRelevance(&a.row, &b.row)
	}
	slices.SortStableFunc(ranked, byWordsHeld)
	page := representSources(ranked, searchNearMissCap, func(c *nearMissCandidate) string { return c.row.SourceID })
	slices.SortStableFunc(page, byWordsHeld)

	rows := make([]searchNearMiss, len(page))
	for i, c := range page {
		rows[i] = searchNearMiss{Path: c.row.Path, Title: c.row.Title, SourceID: c.row.SourceID, Missing: c.missing}
	}
	return rows
}

// A map rather than slices.Sort and slices.Compact: missing keeps query order
// (search-documents.spec §13).
func dedupeWords(words []string) []string {
	seen := make(map[string]bool, len(words))
	unique := make([]string, 0, len(words))
	for _, w := range words {
		if !seen[w] {
			seen[w] = true
			unique = append(unique, w)
		}
	}
	return unique
}

// computeRelevanceKeys returns the type rank and the effective mtime of doc. A global
// document's mtime is its clone date, not a relevance signal; the zero time
// also makes a fully tied local document rank first (local-overrides-source.rule).
func computeRelevanceKeys(doc LocalDocument) (typeRank int, effectiveMtime time.Time) {
	rank, ok := typePriority[doc.Type]
	if !ok {
		rank = typePriorityDefault
	}
	if doc.SourceKind == docs.SourceKindGlobal {
		return rank, time.Time{}
	}
	return rank, doc.ModTime
}

// parseMtimeAfter accepts an empty string, an RFC3339 timestamp, or a relative
// value like "30d", "24h", "90d". Returns the zero time for an empty input.
func parseMtimeAfter(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	// Relative form: <number><unit> where unit is 'd' (days) or 'h' (hours).
	if len(s) < 2 {
		return time.Time{}, fmt.Errorf("expected RFC3339 timestamp or relative duration like \"30d\" or \"24h\", got %q", s)
	}
	unit := s[len(s)-1]
	n, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || n < 0 {
		return time.Time{}, fmt.Errorf("expected RFC3339 timestamp or relative duration like \"30d\" or \"24h\", got %q", s)
	}
	// Guard against values that would overflow time.Duration
	// (Duration is int64 nanoseconds → about 290 years total).
	const maxRelativeDays = 36500
	switch unit {
	case 'd':
		if n > maxRelativeDays {
			return time.Time{}, fmt.Errorf("day count too large: %d (max %d)", n, maxRelativeDays)
		}
		return time.Now().Add(-time.Duration(n) * 24 * time.Hour), nil
	case 'h':
		if n > maxRelativeDays*24 {
			return time.Time{}, fmt.Errorf("hour count too large: %d (max %d)", n, maxRelativeDays*24)
		}
		return time.Now().Add(-time.Duration(n) * time.Hour), nil
	default:
		return time.Time{}, fmt.Errorf("unknown duration unit %q (expected 'd' or 'h')", string(unit))
	}
}

// computeSpecificity returns the number of '/'-separated segments shared as a
// left-prefix between ref and target. Both are compared after trimming a
// leading '@' from either side.
//
// Examples:
//
//	ref="src/payments/stripe.ts" target="src/payments/"  → 2
//	ref="src/payments/"          target="src/payments/"  → 2
//	ref="src/auth/"              target="src/payments/"  → 1
//	ref="docs/guide.md"          target="src/payments/"  → 0
func computeSpecificity(ref, target string) int {
	ref = strings.TrimPrefix(ref, "@")
	target = strings.TrimPrefix(target, "@")
	ref = strings.TrimSuffix(ref, "/")
	target = strings.TrimSuffix(target, "/")
	if ref == "" || target == "" {
		return 0
	}
	refSegs := strings.Split(ref, "/")
	targetSegs := strings.Split(target, "/")
	n := min(len(refSegs), len(targetSegs))
	shared := 0
	for i := range n {
		if refSegs[i] != targetSegs[i] {
			break
		}
		shared++
	}
	return shared
}

// buildExcerpt returns up to excerptWindow characters of source centered on
// pos, with leading/trailing "..." added when the excerpt is truncated on
// either side. refLen bounds the minimum portion kept intact.
func buildExcerpt(source string, pos int, refLen int) string {
	if pos < 0 {
		pos = 0
	}
	if refLen < 0 {
		refLen = 0
	}
	// Keep the match and some context around it.
	half := max((excerptWindow-refLen)/2, 0)
	start := pos - half
	end := pos + refLen + half
	if start < 0 {
		start = 0
	}
	if end > len(source) {
		end = len(source)
	}
	if start > len(source) {
		start = len(source)
	}
	// Snap byte offsets to rune boundaries so we never slice a multibyte
	// UTF-8 rune in half. Move start backward into the rune it belongs to,
	// move end forward past the rune it belongs to.
	for start > 0 && !utf8.RuneStart(source[start]) {
		start--
	}
	for end < len(source) && !utf8.RuneStart(source[end]) {
		end++
	}
	excerpt := source[start:end]
	// Collapse whitespace runs to a single space for readability.
	excerpt = collapseWhitespace(excerpt)
	prefix := ""
	suffix := ""
	if start > 0 {
		prefix = "..."
	}
	if end < len(source) {
		suffix = "..."
	}
	return prefix + excerpt + suffix
}

// collapseWhitespace replaces runs of whitespace (spaces, tabs, newlines)
// with a single space, so excerpts stay on one line.
func collapseWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inSpace := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
			continue
		}
		inSpace = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

// searchLimit maps a non-negative limit argument to the page size: 0 picks the
// mode default, values above the mode cap clamp to it. The clamp runs on the
// float because int() of a value beyond the int range is implementation-defined
// and yields a negative limit on amd64.
func searchLimit(limitFloat float64, mode searchMode) int {
	defaultLimit, maxLimit := searchDefaultLimit, searchMaxLimit
	if mode == searchModeFull {
		defaultLimit, maxLimit = searchFullDefaultLimit, searchFullMaxLimit
	}
	limit := int(min(limitFloat, float64(maxLimit)))
	if limit == 0 {
		return defaultLimit
	}
	return limit
}

// sortResults orders results per the mode. Stable so equal keys preserve input
// order for deterministic output. Relevance keys: score, then type priority,
// then effective mtime (the zero time for a global — its mtime is a clone-date
// artifact), then path for a total deterministic order.
func sortResults(results []searchResult, mode string) {
	slices.SortStableFunc(results, func(a, b searchResult) int {
		if mode == "mtime" {
			return b.ModTime.Compare(a.ModTime)
		}
		return compareRelevance(&a, &b)
	})
}

func compareRelevance(a, b *searchResult) int {
	if c := cmp.Compare(b.score, a.score); c != 0 {
		return c
	}
	if c := cmp.Compare(a.typeRank, b.typeRank); c != 0 {
		return c
	}
	if c := b.effectiveMtime.Compare(a.effectiveMtime); c != 0 {
		return c
	}
	return strings.Compare(a.Path, b.Path)
}

// buildRelationIndex builds per-path relation lookups once per call. Keys are
// manifest-relative paths (no ".archcore/" prefix), matching RelationsFor.
func buildRelationIndex(rels []sync.Relation) (outgoing, incoming map[string][]sync.Relation) {
	outgoing = make(map[string][]sync.Relation, len(rels))
	incoming = make(map[string][]sync.Relation, len(rels))
	for _, r := range rels {
		outgoing[r.Source] = append(outgoing[r.Source], r)
		incoming[r.Target] = append(incoming[r.Target], r)
	}
	return outgoing, incoming
}
