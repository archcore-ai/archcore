package advisory

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"archcore-cli/templates"
)

func TestPrecisionFindings(t *testing.T) {
	t.Parallel()
	longBody := strings.Repeat("This body is long enough to clear the placeholder floor. ", 6)

	tests := []struct {
		name    string
		docType templates.DocumentType
		fm      templates.Frontmatter
		body    string
		wantHit string
		// wantNoHit names a finding this case exists to prove absent. Without
		// it a case can only assert that the whole document is clean, which
		// says nothing about the one check being exercised.
		wantNoHit string
	}{
		{
			name: "clean ADR produces no findings", docType: templates.TypeADR,
			fm:   templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Context\n" + longBody + "\n## Decision\nd\n## Alternatives Considered\na\n## Consequences\nc\n",
		},
		{
			name: "forbidden lexicon hit", docType: templates.TypeADR,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Context\nWe picked a robust and scalable approach. " + longBody + "\n## Decision\nd\n## Alternatives Considered\na\n## Consequences\nc\n",
			wantHit: "vague wording",
		},
		{
			name: "russian lexicon hit", docType: templates.TypeADR,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Context\nВыбран оптимальный вариант. " + longBody + "\n## Decision\nd\n## Alternatives Considered\na\n## Consequences\nc\n",
			wantHit: "vague wording",
		},
		{
			name: "ADR missing a mandatory section", docType: templates.TypeADR,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Context\n" + longBody + "\n## Decision\nd\n## Consequences\nc\n",
			wantHit: "missing section: ## Alternatives Considered",
		},
		{
			name: "spec legacy Contract Surface heading is accepted", docType: templates.TypeSpec,
			fm:   templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Purpose\n" + longBody + "\n## Contract Surface\ns\n## Normative Behavior\n1. The server MUST answer.\n## Conformance\nc\n",
		},
		{
			name: "spec containing SHALL", docType: templates.TypeSpec,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Purpose\n" + longBody + "\n## Surface\ns\n## Normative Behavior\n1. The server SHALL answer.\n## Conformance\nc\n",
			wantHit: "SHALL found",
		},
		{
			name: "lowercase shall does not trigger", docType: templates.TypeSpec,
			fm:   templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Purpose\nWe shall see. " + longBody + "\n## Surface\ns\n## Normative Behavior\n1. The server MUST answer.\n## Conformance\nc\n",
		},
		{
			name: "spec compound requirement", docType: templates.TypeSpec,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Purpose\n" + longBody + "\n## Surface\ns\n## Normative Behavior\n1. The server MUST answer and MUST log it.\n## Conformance\nc\n",
			wantHit: "compound requirement",
		},
		{
			name: "single MUST NOT clause is not compound", docType: templates.TypeSpec,
			fm:   templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Purpose\n" + longBody + "\n## Surface\ns\n## Normative Behavior\n1. The server MUST NOT answer twice.\n## Conformance\nc\n",
		},
		{
			name: "spec subjectless passive in English", docType: templates.TypeSpec,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Purpose\n" + longBody + "\n## Surface\ns\n## Normative Behavior\n1. Credentials MUST be rotated monthly.\n## Conformance\nc\n",
			wantHit: "subjectless passive",
		},
		{
			name: "active voice does not trigger the passive finding", docType: templates.TypeSpec,
			fm:   templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Purpose\n" + longBody + "\n## Surface\ns\n## Normative Behavior\n1. The scheduler MUST rotate credentials monthly.\n## Conformance\nc\n",
		},
		{
			name: "frontmatter missing title", docType: templates.TypeADR,
			fm:      templates.Frontmatter{Status: templates.StatusDraft},
			body:    "## Context\n" + longBody + "\n## Decision\nd\n## Alternatives Considered\na\n## Consequences\nc\n",
			wantHit: "missing or empty title",
		},
		{
			name: "body under the placeholder floor", docType: templates.TypePlan,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "Too short.",
			wantHit: "likely a placeholder",
		},
		{
			name: "cross-document body link", docType: templates.TypePlan,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "See .archcore/knowledge/other.adr.md for details. " + longBody,
			wantHit: "only justified semantic links",
		},
		{
			name: "cross-document body link keeps the unjustified references", docType: templates.TypePlan,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "See .archcore/knowledge/other.adr.md for details. " + longBody,
			wantHit: "leave the rest as plain references",
		},
		{
			name: "long code block in an ADR", docType: templates.TypeADR,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Context\n" + longBody + "\n```go\na\nb\nc\nd\ne\n```\n## Decision\nd\n## Alternatives Considered\na\n## Consequences\nc\n",
			wantHit: "prefer an @path/to/file reference",
		},
		{
			name: "clean PRD produces no findings", docType: templates.TypePRD,
			fm:   templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export and keeps working.\n## Falsification\nThreshold: more than 5 support reports a month\nSegment: operations staff\nBehavior: reopen the page to wait for the file\nTimeframe: 8 weeks after release\n",
		},
		{
			name: "PRD without a Falsification section", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n",
			wantHit: "missing section: ## Falsification",
		},
		{
			name: "Falsification missing a label", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n## Falsification\nThreshold: 5 reports\nBehavior: waits\nTimeframe: 8 weeks\n",
			wantHit: "missing: Segment",
		},
		{
			name: "Falsification with an empty value", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n## Falsification\nThreshold: 5 reports\nSegment: staff\nBehavior:\nTimeframe: 8 weeks\n",
			wantHit: "empty: Behavior",
		},
		{
			name: "Falsification Timeframe without a number", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n## Falsification\nThreshold: 5 reports\nSegment: staff\nBehavior: waits\nTimeframe: soon\n",
			wantHit: "no number: Timeframe",
		},
		{
			name: "Falsification Threshold without a number", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n## Falsification\nThreshold: many reports\nSegment: staff\nBehavior: waits\nTimeframe: 8 weeks\n",
			wantHit: "no number: Threshold",
		},
		{
			name: "Falsification takes the first occurrence of a repeated label", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n## Falsification\nThreshold:\nSegment: staff\nBehavior: waits\nTimeframe: 8 weeks\nThreshold: 5 reports\n",
			wantHit: "empty: Threshold",
		},
		{
			name: "Falsification with a REQUIRED placeholder", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n## Falsification\nThreshold: [METRIC REQUIRED]\nSegment: staff\nBehavior: waits\nTimeframe: 8 weeks\n",
			wantHit: "placeholder: Threshold",
		},
		{
			name: "Falsification with bold labels and list markers", docType: templates.TypePRD,
			fm:        templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:      "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n## Falsification\n- **Threshold:** 5 reports\n- **Segment:** staff\n* Behavior: waits\n* **Timeframe**: 8 weeks\n",
			wantNoHit: "Falsification incomplete",
		},
		{
			name: "Falsification labels inside a code fence do not count", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n## Falsification\n```\nThreshold: 5 reports\nSegment: staff\nBehavior: waits\nTimeframe: 8 weeks\n```\n",
			wantHit: "missing: Threshold, Segment, Behavior, Timeframe",
		},
		{
			name: "idea without a Falsification section", docType: templates.TypeIdea,
			fm:        templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:      "## Idea\n" + longBody + "\n",
			wantNoHit: "Falsification",
		},
		{
			name: "idea with an incomplete Falsification section", docType: templates.TypeIdea,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Idea\n" + longBody + "\n## Falsification\nThreshold: 5 reports\n",
			wantHit: "Falsification incomplete",
		},
		{
			name: "rfc with an incomplete Falsification section is not checked", docType: templates.TypeRFC,
			fm:        templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:      "## Summary\n" + longBody + "\n## Falsification\nThreshold: 5 reports\n",
			wantNoHit: "Falsification incomplete",
		},
		{
			name: "BCP 14 modal in a PRD", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The service MUST return a job ID within 200 ms.\n",
			wantHit: "in a numbered prd clause",
		},
		{
			name: "EARS clause in a PRD requirement", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. WHEN the user requests an export, the job starts.\n",
			wantHit: "EARS clause in a prd requirement",
		},
		{
			name: "PRD carrying a section a plan owns", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\nr\n## Timeline\nPhase 1\n",
			wantHit: "section ## Timeline in a prd",
		},
		{
			name: "PRD carrying a section a spec owns", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\nr\n## Normative Behavior\n1. x\n",
			wantHit: "section ## Normative Behavior in a prd",
		},
		{
			name: "a spec keeps its own notation", docType: templates.TypeSpec,
			fm:   templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Purpose & Scope\n" + longBody + "\n## Surface\ns\n## Normative Behavior\n1. WHEN the user acts, the service MUST respond.\n## Conformance\nc\n",
		},
		{
			name: "long code block in a rule does not trigger", docType: templates.TypeRule,
			fm:   templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n" + longBody + "\n```go\na\nb\nc\nd\ne\n```\n## Rationale\nr\n## Enforcement\n`manual review`\n",
		},
		{
			name: "short code block in an ADR does not trigger", docType: templates.TypeADR,
			fm:   templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Context\n" + longBody + "\n```go\na\nb\nc\nd\n```\n## Decision\nd\n## Alternatives Considered\na\n## Consequences\nc\n",
		},
		{
			name: "requirement past the word cap", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST keep every exported function in `internal/api` documented with a sentence that names its caller, its failure mode, its retry policy and its budget.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantHit: "requirement over 25 words",
		},
		{
			name: "requirement inside the word cap does not trigger", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST document every exported function in `internal/api` with a sentence naming its caller and its failure mode.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
		},
		{
			name: "step past the word cap", docType: templates.TypeGuide,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Prerequisites\np\n## Steps\n1. Run the command and then wait for the server to report a healthy status before you continue with the next migration.\n\n" +
				longBody + "\n## Verification\nv\n",
			wantHit: "step over 20 words",
		},
		{
			name: "proof-tracked task of 17 words after its ID stays under the step limit", docType: templates.TypePlan,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Goal\n" + longBody + "\n## Tasks\n### Phase 1: Cache\n" +
				"1. [ ] T12 Add the cache that moves staged entries into the entries directory and drops each duplicate entry today\n\n" +
				"   - files: @src/cache.js @test/cache.test.js\n   - done when: `npx mocha test/cache.test.js` passes \"drops a duplicate entry\"\n   - proof: —\n" +
				"\n## Acceptance Criteria\n- [ ] c\n",
		},
		{
			name: "compound requirement in a rule", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST log the error in `cmd/` and MUST NOT retry the request.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantHit: "compound requirement",
		},
		{
			name: "condition stated after the obligation", docType: templates.TypeSpec,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Purpose & Scope\n" + longBody +
				"\n## Surface\ns\n## Normative Behavior\n1. The resolver MUST return the cleaned path when the input is absolute.\n## Conformance\nc\n",
			wantHit: "condition after the obligation",
		},
		{
			name: "clause opening with an EARS trigger keeps its later condition", docType: templates.TypeSpec,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Purpose & Scope\n" + longBody +
				"\n## Surface\ns\n## Normative Behavior\n1. WHEN the input is absolute, the resolver MUST return the cleaned path if the cache is warm.\n## Conformance\nc\n",
		},
		{
			name: "open-ended list in a requirement", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST validate every input in `cmd/`, etc.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantHit: "open-ended list",
		},
		{
			name: "ambiguous alternative in a requirement", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST log and/or retry the failed request in `cmd/`.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantHit: "ambiguous alternative",
		},
		{
			name: "modal in a procedure step", docType: templates.TypeGuide,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Prerequisites\np\n## Steps\n1. The operator MUST restart the daemon.\n\n" +
				longBody + "\n## Verification\nv\n",
			wantHit: "BCP 14 modal in a step",
		},
		{
			name: "modal in an idea clause", docType: templates.TypeIdea,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Idea\n" + longBody +
				"\n## Value\nv\n## Risks and Constraints\n1. The importer MUST reject a malformed archive.\n",
			wantHit: "in a numbered idea clause",
		},
		{
			name: "bullets in an ADR context", docType: templates.TypeADR,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Context\n" + longBody + "\n\n- the current situation\n\n## Decision\nd\n" +
				"## Alternatives Considered\n1. Redis — rejected because the round trip costs 18ms.\n2. Memcached — ruled out because eviction drops sessions.\n## Consequences\nc\n",
			wantHit: "bullets in Context",
		},
		{
			name: "alternative dropped without a reason", docType: templates.TypeADR,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Context\n" + longBody + "\n## Decision\nd\n" +
				"## Alternatives Considered\n1. Redis was also considered.\n2. Memcached — ruled out because eviction drops sessions.\n## Consequences\nc\n",
			wantHit: "alternative with no stated reason",
		},
		{
			name: "single alternative recorded", docType: templates.TypeADR,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Context\n" + longBody + "\n## Decision\nd\n" +
				"## Alternatives Considered\n1. Redis — rejected because the round trip costs 18ms.\n## Consequences\nc\n",
			wantHit: "one alternative recorded",
		},
		{
			name: "cpat describing the old form instead of showing it", docType: templates.TypeCPAT,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Why\n" + longBody + "\n## Before\nWe used a loop.\n## After\n```go\nx\n```\n## Scope\n`internal/**`\n",
			wantHit: "## Before holds no code block",
		},
		{
			name: "rule enforcement naming no verifier", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST validate every input in `cmd/`.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\nBe careful.\n",
			wantHit: "Enforcement names no verifier",
		},
		{
			name: "rule naming no file target", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The author MUST state the reason for the change.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`manual review`\n",
			wantHit: "no path or glob in the Rule section",
		},
		{
			// The Good and Bad blocks a rule owes its reader are examples, not
			// that rule's own requirements: measuring them reported every
			// well-written rule as a violation of itself.
			name: "clauses inside a fenced example are not measured", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST validate every input in `cmd/`.\n\n```markdown\n1. The developer MUST do one thing and MUST NOT do the other thing named here in this example clause that runs past every cap\n```\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
		},
		{
			name: "russian rule produces no findings", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. Разработчик MUST проверять ввод в `cmd/`.\n\n" +
				strings.Repeat("Это тело документа достаточно длинное, чтобы пройти порог заглушки. ", 4) +
				"\n## Rationale\nr\n## Enforcement\n`ci`\n",
		},
		{
			// The corpus writes "1. **WHEN** ...". Read as a plain clause, the
			// opener went unrecognized and the trigger it states up front was
			// reported as a trigger stated late.
			name: "bold EARS opener is still an opener", docType: templates.TypeSpec,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Purpose & Scope\n" + longBody +
				"\n## Surface\ns\n## Normative Behavior\n1. **WHEN** the input is absolute, the resolver MUST return the cleaned path if the cache is warm.\n## Conformance\nc\n",
			wantNoHit: "condition after the obligation",
		},
		{
			name: "bold EARS opener in a PRD is still reported", docType: templates.TypePRD,
			fm:      templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:    "## Vision\n" + longBody + "\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. **WHEN** the user requests an export, the job starts.\n",
			wantHit: "EARS clause in a prd requirement",
		},
		{
			// "MUST set the `when` field" names a thing; it states no trigger.
			name: "condition word inside an identifier is not a condition", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST set the `when` field in `cmd/`.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantNoHit: "condition after the obligation",
		},
		{
			name: "adverbial once is not a condition", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST run the migration once in `cmd/`.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantNoHit: "condition after the obligation",
		},
		{
			// "the br-and so on-call" carries the marker as a substring only.
			name: "open-list marker inside a word does not count", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The operator MUST relabel the brand so on-call staff find it in `cmd/`.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantNoHit: "open-ended list",
		},
		{
			name: "a version at the start of a line is not a numbered clause", docType: templates.TypeADR,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Context\n" + longBody + "\n1.25 or newer MUST be installed.\n" +
				"## Decision\nd\n## Alternatives Considered\na\n## Consequences\nc\n",
			wantNoHit: "in a numbered adr clause",
		},
		{
			// A stray fence used to hide every item after it. The check is
			// advisory and over-eager by design, so unpaired fences are ignored
			// rather than allowed to silence the rest of the document.
			name: "an unclosed fence does not silence the items after it", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST validate input in `cmd/`.\n\n```go\nexample\n\n" +
				"2. The developer MUST keep every exported function in `internal/api` documented with a sentence that names its caller, its failure mode, its retry policy and its budget.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantHit: "requirement over 25 words",
		},
		{
			name: "a subsection heading is not folded into the clause above it", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The developer MUST validate input in `cmd/`.\n### Notes\n" +
				"This note runs long enough that folding it into the clause above would carry that clause well past the word cap.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantNoHit: "requirement over 25 words",
		},
		{
			name: "an identifier in backticks is not a file target", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The author MUST write `TODO` in the summary.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantHit: "no path or glob in the Rule section",
		},
		{
			// A plan records claims and still holds a task list. The task is
			// graded as a step, which is the advice its author can act on.
			name: "modal in a plan task reports the step message", docType: templates.TypePlan,
			fm:        templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body:      "## Goal\n" + longBody + "\n## Tasks\n1. The developer MUST migrate the schema.\n## Acceptance Criteria\na\n",
			wantHit:   "BCP 14 modal in a step",
			wantNoHit: "records a claim",
		},
		{
			name: "a fenced sample in Context is not a bullet list", docType: templates.TypeADR,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Context\n" + longBody + "\n\n```yaml\nlist:\n  - a\n```\n\n" +
				"## Decision\nd\n## Alternatives Considered\na\n## Consequences\nc\n",
			wantNoHit: "bullets in Context",
		},
		{
			// The clause that forbids "such as `etc.`" names the marker; it does
			// not use one. Matching it reported the prohibition as the defect.
			name: "a backticked marker is named, not used", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. The author MUST NOT use a marker such as `etc.` in `cmd/`.\n\n" +
				longBody + "\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantNoHit: "open-ended list",
		},
		{
			name: "russian rejection reason is a stated reason", docType: templates.TypeADR,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Context\n" + longBody + "\n## Decision\nd\n" +
				"## Alternatives Considered\n1. Redis — отклонён: круговой путь стоит 18 мс.\n2. Memcached — исключён, вытеснение сбрасывает сессии.\n## Consequences\nc\n",
			wantNoHit: "alternative with no stated reason",
		},
		{
			name: "russian scope phrase is a scope", docType: templates.TypeRule,
			fm: templates.Frontmatter{Title: "T", Status: templates.StatusDraft},
			body: "## Rule\n1. Разработчик MUST проверять ввод. Применяется к командам инициализации.\n\n" +
				strings.Repeat("Это тело документа достаточно длинное, чтобы пройти порог заглушки. ", 4) +
				"\n## Rationale\nr\n## Enforcement\n`ci`\n",
			wantNoHit: "no path or glob in the Rule section",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := PrecisionFindings(tt.docType, tt.fm, tt.body)
			joined := strings.Join(got, " | ")
			if tt.wantNoHit != "" && strings.Contains(joined, tt.wantNoHit) {
				t.Errorf("findings carry %q, which this case exists to rule out: %s", tt.wantNoHit, joined)
			}
			if tt.wantHit == "" && tt.wantNoHit == "" {
				if len(got) > 0 {
					t.Errorf("expected no findings, got: %s", joined)
				}
				return
			}
			if tt.wantHit != "" && !strings.Contains(joined, tt.wantHit) {
				t.Errorf("findings missing %q, got: %s", tt.wantHit, joined)
			}
		})
	}
}

// TestPrecisionFindings_GeneratedTemplatesAreClean pins the invariant the prd
// template broke: the skeleton create_document hands an author must not come
// back from the post-write hook with findings against its own text.
//
// The prd template lists "MUST / SHOULD / MAY" in the prose that tells the
// author to keep those modals in a linked spec, and the modal check read the
// whole body — so every freshly created prd was reported for the instruction it
// had just been given. The check now reads numbered clauses only, and this test
// fails if any template drifts back across its own rule.
func TestPrecisionFindings_GeneratedTemplatesAreClean(t *testing.T) {
	t.Parallel()
	fm := templates.Frontmatter{Title: "T", Status: templates.StatusDraft}

	for _, typ := range templates.ValidTypes() {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			docType := templates.DocumentType(typ)

			var findings []string
			for _, f := range PrecisionFindings(docType, fm, templates.GenerateTemplate(docType)) {
				// A skeleton is a placeholder by definition, so the body-length
				// floor is the one finding a template may trip.
				if strings.Contains(f, "likely a placeholder") {
					continue
				}
				// The prd skeleton holds [… REQUIRED] Falsification values on
				// purpose (prd-falsification-section.adr), so the author is told
				// to fill them.
				if docType == templates.TypePRD && strings.HasPrefix(f, "Falsification incomplete") {
					continue
				}
				findings = append(findings, f)
			}
			if len(findings) > 0 {
				t.Errorf("generated %s template produces findings:\n  %s", typ, strings.Join(findings, "\n  "))
			}
		})
	}
}

// TestPrecisionFindings_GeneratedSurfaceTemplatesAreClean extends the invariant
// above to every spec surface profile, read with its surface key set so the
// profile checks run.
func TestPrecisionFindings_GeneratedSurfaceTemplatesAreClean(t *testing.T) {
	t.Parallel()
	for _, surface := range templates.SpecSurfaces() {
		t.Run(surface, func(t *testing.T) {
			t.Parallel()
			var findings []string
			for _, f := range PrecisionFindings(templates.TypeSpec, surfaceFrontmatter(t, surface), templates.GenerateSpecTemplate(surface)) {
				if !strings.Contains(f, "likely a placeholder") {
					findings = append(findings, f)
				}
			}
			if len(findings) > 0 {
				t.Errorf("generated spec %s profile produces findings:\n  %s", surface, strings.Join(findings, "\n  "))
			}
		})
	}
}

func surfaceFrontmatter(t *testing.T, surface string) templates.Frontmatter {
	t.Helper()
	fm, _, err := templates.SplitDocument([]byte("---\ntitle: T\nstatus: draft\nsurface: " + surface + "\n---\n"))
	if err != nil {
		t.Fatal(err)
	}
	return fm
}

func surfaceSpecBody(surfaceSection, constraints, conformance string) string {
	return "## Purpose & Scope\n\n" + strings.Repeat("The subject is the export queue of the reporting service. ", 4) +
		"\n\n## Surface\n\n" + surfaceSection +
		"\n## Normative Behavior\n\n1. The queue MUST accept a job.\n2. WHEN a job fails, the queue MUST retry it.\n" +
		"\n## Constraints & Invariants\n\n" + constraints +
		"\n## Failure Behavior\n\n1. IF the store is down, THEN the queue MUST reject the job.\n" +
		"\n## Conformance\n\n" + conformance
}

const fullCheckMap = "Check map:\n\n- 1–2: TestQueue\n- F1: TestQueueStoreDown\n"

func TestPrecisionFindings_SpecSurfaceModesAndStates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, surface, section, constraints string
		wantHit                             bool
	}{
		{name: "runtime without the heading", surface: "runtime", section: "### Configuration\n\n- k: v\n", wantHit: true},
		{name: "protocol without the heading", surface: "protocol", section: "### Parties\n\n- a\n", wantHit: true},
		{name: "runtime with the heading", surface: "runtime", section: "### Modes and States\n\n- idle → busy\n"},
		{name: "look-alike in prose is not a heading", surface: "runtime", section: "Modes and States are listed elsewhere.\n", wantHit: true},
		{name: "schema needs no modes", surface: "schema", section: "### Entities and Fields\n\n- job\n"},
		{name: "fenced example is not a heading", surface: "runtime", section: "```\n### Modes and States\n```\n", wantHit: true},
		{name: "tilde-fenced example is not a heading", surface: "runtime", section: "~~~\n### Modes and States\n~~~\n", wantHit: true},
		{name: "a backtick line inside a tilde fence does not close it", surface: "runtime", section: "~~~\n```\n### Modes and States\n~~~\n", wantHit: true},
		{name: "a shorter tilde run does not close a longer fence", surface: "runtime", section: "~~~~\n~~~\n### Modes and States\n~~~~\n", wantHit: true},
		{name: "an unclosed fence runs to the end", surface: "runtime", section: "~~~\n### Modes and States\n", wantHit: true},
		{name: "a tilde block with a level-2 heading does not end Surface", surface: "runtime", section: "~~~\n## Example\n~~~\n\n### Modes and States\n\n- idle\n"},
		{name: "heading outside Surface", surface: "runtime", section: "### Configuration\n\n- k: v\n", constraints: "### Modes and States\n\n- idle\n", wantHit: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			joined := strings.Join(PrecisionFindings(templates.TypeSpec, surfaceFrontmatter(t, tt.surface),
				surfaceSpecBody(tt.section, tt.constraints+"- Constraint: 10 jobs\n", fullCheckMap)), "\n")
			if got := strings.Contains(joined, "without a Modes and States heading"); got != tt.wantHit {
				t.Errorf("finding = %v, want %v:\n%s", got, tt.wantHit, joined)
			}
		})
	}
}

func TestPrecisionFindings_SpecSurfaceCheckMap(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, conformance, want string
	}{
		{name: "every clause mapped", conformance: fullCheckMap},
		{name: "a normative clause left out", conformance: "Check map:\n\n- 1: TestQueue\n- F1: TestStore\n", want: "omits clause(s) 2 "},
		{name: "a failure clause left out", conformance: "Check map:\n\n- 1-2: TestQueue\n", want: "omits clause(s) F1 "},
		{name: "F1 does not cover clause 1", conformance: "Check map:\n\n- F1, 2: TestQueue\n", want: "omits clause(s) 1 "},
		{name: "no check map is not a finding", conformance: "An implementation conforms when it passes TestQueue.\n"},
		{name: "fenced entries map nothing", conformance: "Check map:\n\n```\n- 1-2: TestQueue\n- F1: TestStore\n```\n", want: "omits clause(s) 1, 2, F1 "},
		{name: "tilde-fenced entries map nothing", conformance: "Check map:\n\n~~~\n- 1-2: TestQueue\n- F1: TestStore\n~~~\n", want: "omits clause(s) 1, 2, F1 "},
		{name: "a backtick line inside a tilde fence maps nothing", conformance: "Check map:\n\n~~~\n```\n- 1-2: TestQueue\n- F1: TestStore\n~~~\n", want: "omits clause(s) 1, 2, F1 "},
		{name: "an empty mapping names no check", conformance: "Check map:\n\n- 1-2: TestQueue\n- F1:\n", want: "omits clause(s) F1 "},
		{name: "a bullet without a colon maps nothing", conformance: "Check map:\n\n- 1: TestQueue\n- TestV2\n- F1: TestStore\n", want: "omits clause(s) 2 "},
		{name: "a test name is not a clause list", conformance: "Check map:\n\n- 1: TestQueue\n- TestV2: proves it\n- F1: TestStore\n", want: "omits clause(s) 2 "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			joined := strings.Join(PrecisionFindings(templates.TypeSpec, surfaceFrontmatter(t, "schema"),
				surfaceSpecBody("### Entities and Fields\n\n- job\n", "- Constraint: 10 jobs\n", tt.conformance)), "\n")
			hit := strings.Contains(joined, "check map omits")
			if tt.want == "" && hit || tt.want != "" && !strings.Contains(joined, tt.want) {
				t.Errorf("want %q, got:\n%s", tt.want, joined)
			}
		})
	}
}

func TestCheckMapOmissions_WideRange(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("## Normative Behavior\n\n")
	for i := 1; i <= 101; i++ {
		fmt.Fprintf(&b, "%d. The queue MUST accept job %d.\n", i, i)
	}
	b.WriteString("\n## Conformance\n\nCheck map:\n\n- 1–101: TestQueue\n")
	if got := checkMapOmissions(strings.Split(b.String(), "\n")); len(got) != 0 {
		t.Errorf("a range over 101 clauses omits %v", got)
	}
}

func TestPrecisionFindings_SpecSurfaceQualityWords(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, constraints string
		wantHit           bool
	}{
		{name: "latency without a number", constraints: "- Constraint: latency stays low\n", wantHit: true},
		{name: "case-insensitive CPU", constraints: "- Constraint: cpu use stays bounded\n", wantHit: true},
		{name: "latency with a number", constraints: "- Constraint: p99 latency under 200 ms\n"},
		{name: "fenced quality line is an example", constraints: "~~~\n- Constraint: latency stays low\n~~~\n"},
		{name: "look-alike word is not a quality", constraints: "- Constraint: memorynotes are kept\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			joined := strings.Join(PrecisionFindings(templates.TypeSpec, surfaceFrontmatter(t, "schema"),
				surfaceSpecBody("### Entities and Fields\n\n- job\n", tt.constraints, fullCheckMap)), "\n")
			if got := strings.Contains(joined, "quality without a number"); got != tt.wantHit {
				t.Errorf("finding = %v, want %v:\n%s", got, tt.wantHit, joined)
			}
		})
	}
}

// TestPrecisionFindings_SpecSurfaceAbsentKeepsFindings pins that a spec without
// surface gets none of the profile findings, whatever its body holds.
func TestPrecisionFindings_SpecSurfaceAbsentKeepsFindings(t *testing.T) {
	t.Parallel()
	fm := templates.Frontmatter{Title: "T", Status: templates.StatusDraft}
	body := surfaceSpecBody("- k\n", "- Constraint: latency stays low\n", "Check map:\n\n- 1: TestQueue\n")
	for _, f := range PrecisionFindings(templates.TypeSpec, fm, body) {
		for _, profile := range []string{"Modes and States", "check map omits", "quality without a number"} {
			if strings.Contains(f, profile) {
				t.Errorf("a spec without surface reports a profile finding: %s", f)
			}
		}
	}
}

// TestPrecisionFindings_PRDTemplateNeedsFalsification guards the other side of
// the exemption above: an unfilled prd skeleton must report its Falsification
// placeholders.
func TestPrecisionFindings_PRDTemplateNeedsFalsification(t *testing.T) {
	t.Parallel()
	fm := templates.Frontmatter{Title: "T", Status: templates.StatusDraft}
	for _, f := range PrecisionFindings(templates.TypePRD, fm, templates.GenerateTemplate(templates.TypePRD)) {
		if strings.HasPrefix(f, "Falsification incomplete (placeholder: Threshold, Segment, Behavior, Timeframe)") {
			return
		}
	}
	t.Error("the empty prd template produces no Falsification placeholder finding")
}

// TestPrecisionFindings_OneFalsificationFinding pins that every Falsification
// problem in one document is folded into a single finding.
func TestPrecisionFindings_OneFalsificationFinding(t *testing.T) {
	t.Parallel()
	fm := templates.Frontmatter{Title: "T", Status: templates.StatusDraft}
	body := "## Vision\n" + strings.Repeat("This body is long enough to clear the placeholder floor. ", 6) +
		"\n## Problem Statement\np\n## Goals and Success Metrics\ng\n## Requirements\n1. The user starts an export.\n" +
		"## Falsification\nThreshold: many reports\nBehavior:\nTimeframe: [PERIOD REQUIRED]\n"
	var got []string
	for _, f := range PrecisionFindings(templates.TypePRD, fm, body) {
		if strings.Contains(f, "Falsification") {
			got = append(got, f)
		}
	}
	if len(got) != 1 {
		t.Fatalf("want exactly one Falsification finding, got %d: %q", len(got), got)
	}
	for _, part := range []string{"missing: Segment", "empty: Behavior", "placeholder: Timeframe", "no number: Threshold"} {
		if !strings.Contains(got[0], part) {
			t.Errorf("finding %q lacks %q", got[0], part)
		}
	}
}

// TestSectionTables_MatchTemplates is the regression lock for the largest
// silent failure this engine can have: a section rule that names a real heading
// whose body holds no numbered item. Nothing fails when that happens — the check
// simply measures an empty list and reports nothing, so the table claims a
// coverage the engine does not have.
//
// It cost two of the three StepSections entries: the guide template wrote its
// steps as "### Step 1:" subsections and the plan template as "- [ ]"
// checkboxes, so the word cap and the modal check were unreachable for both.
func TestSectionTables_MatchTemplates(t *testing.T) {
	t.Parallel()

	tables := map[string]map[templates.DocumentType][]templates.SectionRule{
		"ClauseSections": templates.ClauseSections,
		"StepSections":   templates.StepSections,
	}
	for label, table := range tables {
		for docType, rules := range table {
			t.Run(label+"/"+string(docType), func(t *testing.T) {
				t.Parallel()
				lines := strings.Split(templates.GenerateTemplate(docType), "\n")
				if items := sectionItems(lines, rules); len(items) == 0 {
					t.Errorf("%s[%q] yields no item from the %s template — the table names a form the template does not emit",
						label, docType, docType)
				}
				if docType != templates.TypeSpec {
					return
				}
				for _, surface := range templates.SpecSurfaces() {
					profile := strings.Split(templates.GenerateSpecTemplate(surface), "\n")
					if items := sectionItems(profile, rules); len(items) == 0 {
						t.Errorf("%s[spec] yields no item from the %s profile", label, surface)
					}
				}
			})
		}
	}
}

// TestPrecisionFindings_BodyLengthCountsCharacters: the placeholder check
// measured len(body), which is bytes.
//
// Every non-ASCII character costs two or more of them, so a 120-character
// Russian document read as 240+ and skipped the check entirely — under-firing by
// roughly half for exactly the documents the Russian half of the vagueness
// lexicon exists to serve. The number printed alongside claimed to be characters
// either way.
func TestPrecisionFindings_BodyLengthCountsCharacters(t *testing.T) {
	t.Parallel()
	const under = "короткая заготовка. " // 20 runes, 37 bytes

	tests := []struct {
		name    string
		body    string
		wantHit bool
	}{
		// 120 runes / 222 bytes: under the 200-character floor, over it in bytes.
		{name: "a short Cyrillic body is flagged", body: strings.Repeat(under, 6), wantHit: true},
		// 240 runes: over the floor by either measure.
		{name: "a long Cyrillic body is not flagged", body: strings.Repeat(under, 12)},
		{name: "a short ASCII body is flagged", body: strings.Repeat("filler word ", 6), wantHit: true},
		{name: "a long ASCII body is not flagged", body: strings.Repeat("filler word ", 30)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			fm := templates.Frontmatter{Title: "T", Status: templates.StatusDraft}
			joined := strings.Join(PrecisionFindings(templates.TypeDoc, fm, tt.body), " | ")

			if got := strings.Contains(joined, "likely a placeholder"); got != tt.wantHit {
				t.Errorf("placeholder finding = %v, want %v (%d runes, %d bytes):\n%s",
					got, tt.wantHit, utf8.RuneCountInString(tt.body), len(tt.body), joined)
			}
		})
	}
}

func TestPrecision_ResearchSections(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		typ      templates.DocumentType
		sections []string
	}{
		{name: "research", typ: templates.TypeResearch, sections: []string{"Goal", "Scope", "Coverage", "Sources", "Findings", "Synthesis", "Open Gaps"}},
		{name: "evidence", typ: templates.TypeEvidence, sections: []string{"Locator", "Extract", "Notes"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			for _, section := range tt.sections {
				t.Run(section, func(t *testing.T) {
					body := strings.Replace(templates.GenerateTemplate(tt.typ), "## "+section+"\n", "## Removed\n", 1)
					findings := PrecisionFindings(tt.typ, templates.Frontmatter{Title: "T", Status: templates.StatusDraft}, body)
					if !strings.Contains(strings.Join(findings, "\n"), "missing section: ## "+section) {
						t.Errorf("missing %s not reported: %v", section, findings)
					}
				})
			}
		})
	}
}

// A heading inside a pasted fenced sample is the sample's, not the document's:
// it neither counts as a section nor closes the section it sits in.
func TestSectionHelpers_IgnoreFencedHeadings(t *testing.T) {
	t.Parallel()
	lines := strings.Split("## Enforcement\n\n```md\n## Examples\n```\n\nCI runs `go test ./...`.\n", "\n")

	if hasSection(lines, templates.SectionRule{Name: "Examples"}) {
		t.Error("a fenced heading counted as a section")
	}
	if body := sectionBody(lines, templates.SectionEnforcement); !strings.Contains(body, "CI runs") {
		t.Errorf("a fenced heading closed the section early: %q", body)
	}
}

func journalFindings(t *testing.T, docType templates.DocumentType, body string) string {
	t.Helper()
	fm := templates.Frontmatter{Title: "T", Status: templates.StatusDraft}
	for _, f := range PrecisionFindings(docType, fm, body) {
		if strings.HasPrefix(f, "journal (") {
			return f
		}
	}
	return ""
}

func TestPrecisionFindings_JournalPatterns(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, body, want string
	}{
		{name: "revision heading", body: "## Revision 3\n\nText.\n", want: "line 1: revision or dated decision"},
		{name: "Russian revision paragraph", body: "Intro.\n\nРедакция 2: поле добавлено.\n", want: "line 3: revision or dated decision"},
		{name: "dated decision", body: "## Context\n\n**Decision of 2026-11-02:** the cache moved.\n", want: "line 3: revision or dated decision"},
		{name: "Russian dated decision", body: "Решение от 02.11.2026: кэш перенесён.\n", want: "line 1: revision or dated decision"},
		{name: "bare date heading", body: "## 2026-12-09\n\nShipped.\n", want: "line 1: heading is a bare date"},
		{name: "struck-through item", body: "- ~~use Redis~~ use the file cache\n", want: "line 1: struck-through item"},
		{name: "seven struck items cap with a count", body: strings.Repeat("- ~~a~~ b\n", 7), want: "+2 more"},
		{name: "repeated number after a nested fence", body: "1. First.\n\n   ```\n   code\n   ```\n2. Second.\n2. Second again.\n", want: "number 2 repeated in one list"},
		{name: "repeated number in one list", body: "1. First.\n2. Second.\n2. Second again.\n", want: "line 3: number 2 repeated in one list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := journalFindings(t, templates.TypeDoc, tt.body); !strings.Contains(got, tt.want) {
				t.Errorf("want %q, got %q", tt.want, got)
			}
		})
	}
}

func TestPrecisionFindings_JournalLookAlikes(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, body string }{
		{name: "Revisions as a plural word", body: "Revisions are stored by git.\n"},
		{name: "revision inside a sentence", body: "Each revision is a commit.\n"},
		{name: "revision in a wrapped paragraph line", body: "The tool keeps one row per\nRevision of the schema.\n"},
		{name: "decision of without a date", body: "Decision of the board is pending.\n"},
		{name: "dated heading with words", body: "## 2026-12-09 release notes\n\nText.\n"},
		{name: "strike-through in prose", body: "The old name ~~foo~~ is gone.\n"},
		{name: "two lists separated by a paragraph", body: "1. One.\n2. Two.\n\nThen:\n\n1. One again.\n"},
		{name: "two lists under two headings", body: "## A\n\n1. One.\n\n## B\n\n1. One.\n"},
		{name: "lazy numbering of one number", body: "1. a\n1. b\n1. c\n"},
		{name: "nested list numbers", body: "1. One.\n   1. Sub.\n   2. Sub.\n2. Two.\n"},
		{name: "repeated number inside a fence", body: "```\n1. a\n1. b\n```\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := journalFindings(t, templates.TypeDoc, tt.body); got != "" {
				t.Errorf("look-alike reported: %s", got)
			}
		})
	}
}

func TestPrecisionFindings_JournalSkipsSpecWithoutSurface(t *testing.T) {
	t.Parallel()
	body := "## Revision 3\n\nText.\n"
	if got := journalFindings(t, templates.TypeSpec, body); got != "" {
		t.Errorf("a spec without surface reports a journal finding: %s", got)
	}
	fm := surfaceFrontmatter(t, "schema")
	joined := strings.Join(PrecisionFindings(templates.TypeSpec, fm, body), "\n")
	if !strings.Contains(joined, "journal (line 1") {
		t.Errorf("a spec with surface lacks the journal finding:\n%s", joined)
	}
}

// TestPrecisionFindings_SpecSurfaceFindingsAreBounded pins that a long spec
// cannot grow one finding without bound: clause lists and constraint lines are
// capped, each line is clipped, and the rest is counted.
func TestPrecisionFindings_SpecSurfaceFindingsAreBounded(t *testing.T) {
	t.Parallel()
	var normative, constraints strings.Builder
	for n := 1; n <= 30; n++ {
		fmt.Fprintf(&normative, "%d. The queue MUST accept job %d.\n", n, n)
		constraints.WriteString("- Constraint: latency stays low " + strings.Repeat("and steady ", 40) + "\n")
	}
	body := strings.Replace(surfaceSpecBody("### Entities and Fields\n\n- job\n", constraints.String(), "Check map:\n\n- F1: TestStore\n"),
		"1. The queue MUST accept a job.\n2. WHEN a job fails, the queue MUST retry it.\n", normative.String(), 1)
	for _, f := range PrecisionFindings(templates.TypeSpec, surfaceFrontmatter(t, "schema"), body) {
		if !strings.Contains(f, "check map omits") && !strings.Contains(f, "quality without a number") {
			continue
		}
		if !strings.Contains(f, "+25 more") || utf8.RuneCountInString(f) > 1200 {
			t.Errorf("unbounded finding (%d runes): %s", utf8.RuneCountInString(f), f)
		}
	}
}

// TestPrecisionFindings_LongClauseNumberIsBounded pins bounded-and-deterministic-output
// rule 1 for a clause identifier and a repeated journal number.
func TestPrecisionFindings_LongClauseNumberIsBounded(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("7", 5000)
	body := strings.Replace(surfaceSpecBody("### Entities and Fields\n\n- job\n", "- Constraint: 10 jobs\n", "Check map:\n\n- F1: TestStore\n"),
		"1. The queue MUST accept a job.\n", long+". The queue MUST accept a job.\n", 1)
	joined := strings.Join(PrecisionFindings(templates.TypeSpec, surfaceFrontmatter(t, "schema"), body), "\n")
	if !strings.Contains(joined, "check map omits") || strings.Contains(joined, long[:50]) {
		t.Errorf("long clause number unbounded or missing:\n%.300s", joined)
	}
	hits := strings.Join(journalHits([]string{long + ". a", long + ". b", "1. c"}), "\n")
	if !strings.Contains(hits, "repeated") || strings.Contains(hits, long[:50]) {
		t.Errorf("long repeated number unbounded or missing: %.300s", hits)
	}
}

// TestPrecisionFindings_NoSurfaceKeepsLegacyFences pins the release baseline: a
// spec without surface reads a tilde-fenced "## Surface" sample as v0.15.13 did,
// where only backtick fences hide a heading, so no new missing-section finding
// appears for the same bytes.
func TestPrecisionFindings_NoSurfaceKeepsLegacyFences(t *testing.T) {
	t.Parallel()
	body := strings.Replace(surfaceSpecBody("", "- Constraint: 10 jobs\n", fullCheckMap), "## Surface\n\n", "~~~\n## Surface\n~~~\n\n", 1)
	fm := templates.Frontmatter{Title: "T", Status: templates.StatusDraft}
	for _, f := range PrecisionFindings(templates.TypeSpec, fm, body) {
		if strings.Contains(f, "missing section: ## Surface") {
			t.Errorf("a legacy spec gained a finding: %s", f)
		}
	}
}
