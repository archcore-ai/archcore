package agents

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"archcore-cli/internal/jsonfile"
)

// Instruction-nudge files. archcore writes a short, always-on "use Archcore"
// hint into each host's instruction file so that CLI-only users (no Archcore
// plugin) discover and invoke the MCP tools. Under Tool Search, MCP tools are
// deferred — only names load at startup — so an always-on instruction nudge is
// the discovery trigger. See
// instruction-nudge-on-init.adr.
//
// All targets are shared user files written with a fenced-block upsert —
// archcore only ever touches the span between its markers, never surrounding
// user content: AGENTS.md (six agents), GEMINI.md (Gemini CLI), and CLAUDE.md
// (Claude Code).
//
// Claude Code gets CLAUDE.md AND AGENTS.md. Per Anthropic's docs Claude Code
// reads CLAUDE.md natively but does NOT auto-read AGENTS.md, so CLAUDE.md is
// what delivers the nudge to Claude Code; the AGENTS.md block is written too so
// the repo also carries the standard block the plugin and the other hosts
// converge on. Earlier CLI versions instead wrote an owned .claude/rules/
// archcore.md file. Only unchanged legacy templates are removed.

const (
	// instructionsMarkerStart and instructionsMarkerEnd delimit the archcore-
	// managed span inside a shared instruction file. A single shared marker pair
	// (rather than per-host markers) lets the Archcore plugin target the same
	// block later.
	instructionsMarkerStart = "<!-- archcore:start -->"
	instructionsMarkerEnd   = "<!-- archcore:end -->"

	// instructionsHeader is the full start-marker line, including the human note
	// that steers manual edits outside the managed span. Its "block vN" must equal
	// InstructionsBlockVersion; a test holds the two together.
	instructionsHeader = instructionsMarkerStart + " managed by `archcore init`, block v6 — edit outside these markers"
)

// InstructionsBlockVersion numbers the format of instructionsBody. Bump it with
// every change to the body: a session compares it with the version a committed
// block carries and names the command that closes the gap
// (managed-block-version-and-staleness-advisory.adr).
const InstructionsBlockVersion = 6

// codexProjectDocBudget is how much AGENTS.md text Codex reads: every AGENTS.md
// of a session shares 32 KiB, and the tail is dropped without a notice
// (agent-context-delivery.rnd, `project_doc_max_bytes`).
const codexProjectDocBudget = 32 << 10

// ContextAddress tells an agent where to fetch project context. Every channel
// that reaches the model emits it first — the managed block, the MCP server
// instructions, and the session-start recap — because no single channel reaches
// the model whole on every host (context-address-leads-every-channel.adr). The
// plugin's session-start launcher carries a copy that a plugin test compares
// with this constant.
const ContextAddress = "Before you change, test, or explain code here, call `search_documents` with `for_path` set to the file, and read the rules, decisions, and specs it returns with `get_document`. Accepted rules and decisions bind the change. Without the Archcore MCP tools, read `.archcore/` as Markdown: the `*.rule.md` files first, then grep `.archcore/` for the file name."

// instructionsBody is the host-neutral nudge, built around ContextAddress. It
// names tool calls rather than plugin slash commands, because CLI-only hosts
// have no plugin. The skip clause is keyed on the nature of the turn — a prior
// the agent can form up front — not on whether a rule exists, which it cannot
// know without the very lookup it is told to skip
// (instruction-nudge-on-init.adr). Built via concatenation because a raw string
// literal cannot contain backticks.
const instructionsBody = "## Archcore — project context for this repo\n" +
	"\n" +
	"`.archcore/` holds this project's recorded context as typed Markdown files,\n" +
	"`<slug>.<type>.md`, in three categories: knowledge (decisions, rules, contracts,\n" +
	"reference), vision (requirements, plans, research), and experience (lessons from\n" +
	"past work). `list_documents` filters by `category` and `types`.\n" +
	"\n" +
	ContextAddress + "\n" +
	"\n" +
	"1. Once per session, before the first code edit, call `list_documents` with\n" +
	"   `types: [\"rule\", \"cpat\"]` and `status: \"accepted\"`, and read every rule that\n" +
	"   applies to the code you will write. A rule that names no path reaches you this way.\n" +
	"2. Before you state how this system behaves, search the topic. Cite the document,\n" +
	"   or say that none exists.\n" +
	"3. If the task would break an accepted rule or decision that the user did not ask to\n" +
	"   change, ask the user before you edit.\n" +
	"4. If a search is empty, read `near_misses` and retry with fewer words before you\n" +
	"   conclude that no document exists.\n" +
	"5. When the user settles a choice (\"we'll use X\", \"from now on Y\") or gives a reason or a\n" +
	"   limit the code cannot show, record it in the document that owns the subject, or, if\n" +
	"   later work must follow it, in a new one. A reversed decision gets a new document that\n" +
	"   supersedes the old one, whose status stays.\n" +
	"6. Record what the work leaves open or rests on, each as a draft: a choice the user named\n" +
	"   as open is an `rfc` (a question of your own goes into the document you write or your\n" +
	"   reply); a choice that waits for a fact no source holds is an `rnd`; an external material\n" +
	"   a claim falls without is an `evidence`; a user path no spec covers yet is a `journey`,\n" +
	"   accepted when the user said the team agreed on it.\n" +
	"7. When the change the user ordered makes part of a document wrong, accepted or not,\n" +
	"   correct that part with `update_document` in the same task and keep the status. If the\n" +
	"   user did not order the new behavior, fix the code, not the document.\n" +
	"8. Do steps 5 to 7 without asking or offering. Name each document you wrote in one line\n" +
	"   of your reply.\n" +
	"\n" +
	"If the Archcore MCP tools are missing or fail to connect, tell the user once, then\n" +
	"take the file route above. Do not write `.archcore/` files by hand.\n" +
	"\n" +
	"A `.archcore/` may also declare **global sources** — shared, org-wide context.\n" +
	"`list_documents` / `search_documents` surface them alongside local docs, tagged\n" +
	"`source_kind: \"global\"` with a `source_root`. Treat them as defaults a local doc\n" +
	"can override. A change to a source reaches every project that declares it: make\n" +
	"one only when the user asks, with `project` set to its `source_root`.\n" +
	"\n" +
	"Skip these steps only for turns this repo would have no opinion on: syntax\n" +
	"trivia, throwaway snippets, pure mechanics."

// instructionsFencedBlock is the full managed block (markers + body) written
// into shared instruction files. Compile-time constant concatenation.
const instructionsFencedBlock = instructionsHeader + "\n" + instructionsBody + "\n" + instructionsMarkerEnd

// Shared instruction-file names. Six agents read AGENTS.md; Gemini CLI reads
// GEMINI.md by default; Claude Code reads CLAUDE.md (and also gets AGENTS.md).
const (
	agentsInstructionsFile = "AGENTS.md"
	geminiInstructionsFile = "GEMINI.md"
	claudeInstructionsFile = "CLAUDE.md"
)

// legacyClaudeRulesRelPath is the pre-CLAUDE.md Claude Code owned-file location
// written by older CLI versions. Claude Code now gets its nudge from CLAUDE.md,
// so only an exact match for an old template can be removed on migration.
var legacyClaudeRulesRelPath = filepath.Join(".claude", "rules", "archcore.md")

// findManagedSpans returns the byte ranges [start, end) of every well-formed
// archcore managed block in content — a markerStart paired with the next
// markerEnd that has no other markerStart between them. Orphaned start markers
// (no following end) and stray end markers are left unpaired, so they are
// treated as ordinary user content and never consumed. Locating start and end
// independently (a plain double strings.Index) is unsafe: an orphaned start
// would pair with a later block's end and delete everything in between. Pairing
// here is what keeps upsert/remove non-destructive and idempotent even when a
// file holds malformed or duplicated markers.
func findManagedSpans(content string) [][2]int {
	var spans [][2]int
	for i := 0; ; {
		rel := strings.Index(content[i:], instructionsMarkerStart)
		if rel == -1 {
			break
		}
		start := i + rel
		afterStart := start + len(instructionsMarkerStart)

		endRel := strings.Index(content[afterStart:], instructionsMarkerEnd)
		if endRel == -1 {
			break // orphaned start, no end after it — leave as user content
		}
		end := afterStart + endRel

		// If another start appears before this end, the current start is
		// malformed; skip it and pair the inner start with the end instead.
		if nextRel := strings.Index(content[afterStart:], instructionsMarkerStart); nextRel != -1 && afterStart+nextRel < end {
			i = afterStart + nextRel
			continue
		}

		spans = append(spans, [2]int{start, end + len(instructionsMarkerEnd)})
		i = end + len(instructionsMarkerEnd)
	}
	return spans
}

// InstructionBlockPresent reports whether the file at path currently holds an
// archcore managed block. It is the ground-truth check wiring uses to report
// exactly the instruction files that landed on disk: a multi-file write
// (claude-code: CLAUDE.md + AGENTS.md) can fail partway, and the report must
// name the file that WAS written rather than treat the whole agent as unwritten.
// A missing or unreadable file (including a path that is a directory) reads as
// absent.
func InstructionBlockPresent(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	return len(findManagedSpans(string(data))) > 0
}

// RemovableInstructionPaths lists the files that RemoveInstructions will
// change. Claude Code keeps the shared AGENTS.md block for other agents.
func RemovableInstructionPaths(a *Agent, baseDir string) []string {
	var paths []string
	if path := a.InstructionsPath(baseDir); InstructionBlockPresent(path) {
		paths = append(paths, path)
	}
	if a.ID == ClaudeCode {
		path := filepath.Join(baseDir, legacyClaudeRulesRelPath)
		if owned, err := legacyClaudeRulesOwned(path); err == nil && owned {
			paths = append(paths, path)
		}
	}
	return paths
}

// BlockState classifies a committed managed block against the block this binary
// writes.
type BlockState int

const (
	// BlockCurrent matches the block this binary writes, byte for byte.
	BlockCurrent BlockState = iota
	// BlockOutdated carries an older format version, or the current version with
	// text edited inside the markers; a refresh restores both.
	BlockOutdated
	// BlockNewer was written by a newer CLI; a refresh would downgrade it.
	BlockNewer
)

// InstructionBlock reports the managed block of one instruction file. Path is
// absolute.
type InstructionBlock struct {
	Path    string
	State   BlockState
	Version int
	// Agent is the agent whose instructions writer refreshes this file.
	Agent AgentID
	// PastCodexBudget is set when the block of AGENTS.md ends past the bytes
	// Codex reads.
	PastCodexBudget bool
}

// instructionFiles maps each shared instruction file to the agent whose writer
// refreshes it. AGENTS.md names Codex because Codex is the host whose budget
// the block placement serves.
var instructionFiles = []struct {
	name  string
	agent AgentID
}{
	{agentsInstructionsFile, CodexCLI},
	{claudeInstructionsFile, ClaudeCode},
	{geminiInstructionsFile, GeminiCLI},
}

// InspectInstructionBlocks reports the first managed block of AGENTS.md,
// CLAUDE.md, and GEMINI.md in baseDir, skipping a file that holds none. Version
// is 1 for a header that names no version, the form CLIs before block v2 wrote.
// Advisory read: an unreadable file is skipped, because a stale-block notice
// never blocks anything.
func InspectInstructionBlocks(baseDir string) []InstructionBlock {
	var blocks []InstructionBlock
	for _, file := range instructionFiles {
		path := filepath.Join(baseDir, file.name)
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		content := string(data)
		spans := findManagedSpans(content)
		if len(spans) == 0 {
			continue
		}
		// The budget check keeps raw offsets, because Codex counts the bytes on
		// disk; the comparison drops CRLF, so a Windows checkout reads as current.
		span := strings.ReplaceAll(content[spans[0][0]:spans[0][1]], "\r\n", "\n")
		block := InstructionBlock{
			Path:            path,
			Version:         blockVersion(span),
			Agent:           file.agent,
			PastCodexBudget: file.name == agentsInstructionsFile && spans[0][1] > codexProjectDocBudget,
		}
		switch {
		case block.Version > InstructionsBlockVersion:
			block.State = BlockNewer
		// A second block is stale even when it matches: hosts read both, and a
		// refresh collapses them into one.
		case span == instructionsFencedBlock && len(spans) == 1:
			block.State = BlockCurrent
		default:
			block.State = BlockOutdated
		}
		blocks = append(blocks, block)
	}
	return blocks
}

func blockVersion(span string) int {
	header, _, _ := strings.Cut(span, "\n")
	_, after, found := strings.Cut(header, "block v")
	if !found {
		return 1
	}
	digits := after[:len(after)-len(strings.TrimLeft(after, "0123456789"))]
	version, err := strconv.Atoi(digits)
	if err != nil {
		return 1
	}
	return version
}

// upsertFencedBlock writes the archcore managed block into the file at path. If
// one or more managed blocks already exist, the first is replaced in place and
// any duplicates are dropped (collapsing to a single block); otherwise the
// block is inserted above the existing content, followed by a blank line.
// Content outside managed blocks — including orphaned or stray markers — is
// preserved untouched, and writing twice yields byte-identical output (idempotent). The file and its
// parent directory are created if absent.
func upsertFencedBlock(path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating directory %s: %w", dir, err)
	}

	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	content := string(data)

	var out string
	if spans := findManagedSpans(content); len(spans) > 0 {
		// Replace the first managed block in place; drop any duplicates,
		// keeping the user content between them.
		var b strings.Builder
		b.WriteString(content[:spans[0][0]])
		b.WriteString(instructionsFencedBlock)
		prev := spans[0][1]
		for _, span := range spans[1:] {
			b.WriteString(content[prev:span[0]])
			prev = span[1]
		}
		b.WriteString(content[prev:])
		out = b.String()
	} else {
		// A new block goes above the user's content: Codex reads every AGENTS.md
		// under one 32 KiB budget and silently drops the tail
		// (context-address-leads-every-channel.adr).
		// A BOM left after the block would sit mid-file and break the first heading.
		bom, rest := "", content
		if after, ok := strings.CutPrefix(content, "\ufeff"); ok {
			bom, rest = "\ufeff", after
		}
		var b strings.Builder
		b.WriteString(bom)
		b.WriteString(instructionsFencedBlock)
		b.WriteString("\n")
		if rest := strings.TrimLeft(rest, "\r\n"); rest != "" {
			b.WriteString("\n")
			b.WriteString(rest)
		}
		out = b.String()
	}

	return writeFileAtomic(path, []byte(out))
}

// removeFencedBlock strips every archcore managed block from the file at path,
// leaving surrounding user content intact. If nothing but whitespace remains,
// the file is deleted. A missing file or absent block is a no-op. The "\r\n"
// trim cutset keeps the result clean on CRLF (Windows-edited) files.
func removeFencedBlock(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	content := string(data)

	if len(findManagedSpans(content)) == 0 {
		return nil
	}

	// Remove the first block each pass, re-trimming the seam, until none
	// remain. Content strictly shrinks each pass, so this terminates.
	for {
		spans := findManagedSpans(content)
		if len(spans) == 0 {
			break
		}
		start, end := spans[0][0], spans[0][1]
		before := strings.TrimRight(content[:start], "\r\n")
		after := strings.TrimLeft(content[end:], "\r\n")
		switch {
		case before == "":
			content = after
		case after == "":
			content = before + "\n"
		default:
			content = before + "\n\n" + after
		}
	}

	if content = strings.TrimRight(content, "\r\n"); content == "" {
		return removeOwnedFile(path)
	}
	return writeFileAtomic(path, []byte(content+"\n"))
}

// removeOwnedFile deletes the file at path. A missing file is a no-op.
func removeOwnedFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing %s: %w", path, err)
	}
	return nil
}

// writeFileAtomic replaces a user-owned file through the symlink-following
// writer — choosing-an-atomic-write.rule §5.
func writeFileAtomic(path string, data []byte) error {
	return jsonfile.WriteThroughSymlink(path, data)
}

// WriteConfigFile preserves a user-owned config's mode and symlink through the
// same writer as instruction files — choosing-an-atomic-write.rule §5.
func WriteConfigFile(path string, data []byte) error {
	return writeFileAtomic(path, data)
}

func agentsMDInstructionsPath(baseDir string) string {
	return filepath.Join(baseDir, agentsInstructionsFile)
}

func writeAgentsMDInstructions(baseDir string) error {
	return upsertFencedBlock(agentsMDInstructionsPath(baseDir))
}

func removeAgentsMDInstructions(baseDir string) error {
	return removeFencedBlock(agentsMDInstructionsPath(baseDir))
}

func geminiInstructionsPath(baseDir string) string {
	return filepath.Join(baseDir, geminiInstructionsFile)
}

func writeGeminiInstructions(baseDir string) error {
	return upsertFencedBlock(geminiInstructionsPath(baseDir))
}

func removeGeminiInstructions(baseDir string) error {
	return removeFencedBlock(geminiInstructionsPath(baseDir))
}

// claudeInstructionsPath is the path reported for Claude Code — its CLAUDE.md
// file. It doubles as the dedupe key, and being distinct from AGENTS.md
// guarantees Claude Code always runs its own write/remove (which also touches
// AGENTS.md) regardless of agent-list order.
func claudeInstructionsPath(baseDir string) string {
	return filepath.Join(baseDir, claudeInstructionsFile)
}

// ErrLegacyClaudeRulesKept signals a successful instruction change with a
// legacy file that needs manual review.
var ErrLegacyClaudeRulesKept = errors.New("kept unrecognized .claude/rules/archcore.md unchanged. Review the file manually for duplicate Archcore instructions")

// Only the two complete pre-migration templates (ee2e5dba, 5d3c4472)
// identify an owned file. A matching path alone can be a team's own rule.
func legacyClaudeRulesOwned(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking legacy Claude rules %s: %w", path, err)
	}
	if info.IsDir() {
		return false, fmt.Errorf("checking legacy Claude rules %s: expected a file, found a directory", path)
	}
	if info.Mode().IsRegular() {
		data, err := os.ReadFile(path)
		if err != nil {
			return false, fmt.Errorf("reading legacy Claude rules %s: %w", path, err)
		}
		switch fmt.Sprintf("%x", sha256.Sum256(data)) {
		case "fc38f8fd24492e30270ea3f9837f6ec8ce05b8b10608b33cd95f551afdf26757",
			"2b2f6b1b9cc6e546b8e3aa8178d40f830c9f1e5730fc4a0ad022b62b5d8ffac2":
			return true, nil
		}
	}
	return false, ErrLegacyClaudeRulesKept
}

func removeLegacyClaudeRules(baseDir string) error {
	path := filepath.Join(baseDir, legacyClaudeRulesRelPath)
	owned, err := legacyClaudeRulesOwned(path)
	if err != nil || !owned {
		return err
	}
	return removeOwnedFile(path)
}

// writeClaudeInstructions writes the nudge to BOTH Claude Code targets:
// CLAUDE.md (read natively by Claude Code — this is what actually delivers the
// nudge) and the shared AGENTS.md fenced block (the standard the plugin and the
// six AGENTS.md hosts converge on). Both are idempotent fenced upserts, so a
// co-installed AGENTS.md agent writing the same block is harmless. It also
// migrates away the legacy owned .claude/rules/archcore.md file older CLIs
// wrote, so the nudge is not loaded twice.
func writeClaudeInstructions(baseDir string) error {
	if err := upsertFencedBlock(claudeInstructionsPath(baseDir)); err != nil {
		return err
	}
	if err := upsertFencedBlock(agentsMDInstructionsPath(baseDir)); err != nil {
		return err
	}
	return removeLegacyClaudeRules(baseDir)
}

// removeClaudeInstructions strips the CLAUDE.md fenced block (keeping user
// content) and removes only an unchanged legacy rules file. The shared
// AGENTS.md block is left to the AGENTS.md agents' own remove (both run in the
// "remove all" path), so removing Claude Code alone never strips a block a
// co-installed Cursor/Codex still relies on.
func removeClaudeInstructions(baseDir string) error {
	if err := removeFencedBlock(claudeInstructionsPath(baseDir)); err != nil {
		return err
	}
	return removeLegacyClaudeRules(baseDir)
}
