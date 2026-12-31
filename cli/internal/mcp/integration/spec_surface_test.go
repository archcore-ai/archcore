// Spec surface properties pinned through the MCP protocol:
// 1. A spec created with surface carries the key and, without content, its profile.
// 2. A spec created without surface gets the v0.15.13 template and a missing_surface warning.
// 3. update_document sets surface in place and keeps every other key in order.
// 4. An unknown value is ignored with a warning; a value on another type is ignored with a warning.
// See spec-surface-and-legacy-types.spec.
package integration

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"archcore-cli/templates"
)

// specTemplateV01513 is the sha256 of the spec template v0.15.13 writes; a spec
// without surface must keep receiving these exact bytes.
const specTemplateV01513 = "d52f0cebf37061a9d27b41fd1c2f27be4f914e90073f4461fea0ffe7427215ea"

type writeResponse struct {
	Path     string `json:"path"`
	Surface  string `json:"surface"`
	Warnings []struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"warnings"`
}

func readDoc(t *testing.T, base, rel string) (templates.Frontmatter, string, string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(base, rel))
	if err != nil {
		t.Fatal(err)
	}
	fm, body, err := templates.SplitDocument(data)
	if err != nil {
		t.Fatal(err)
	}
	return fm, body, string(data)
}

func warningCodes(r writeResponse) []string {
	codes := make([]string, len(r.Warnings))
	for i, w := range r.Warnings {
		codes[i] = w.Code
	}
	return codes
}

func TestCreateDocument_SurfaceProfiles(t *testing.T) {
	t.Parallel()
	for _, surface := range templates.SpecSurfaces() {
		t.Run(surface, func(t *testing.T) {
			t.Parallel()
			base := initArchcore(t)
			c := newTestClient(t, base)
			got := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{
				"type": "spec", "filename": "contract", "surface": surface,
			}))
			if got.Surface != surface || len(got.Warnings) != 0 {
				t.Fatalf("response = %+v, want surface %q and no warnings", got, surface)
			}
			fm, body, _ := readDoc(t, base, got.Path)
			if fm.Surface() != surface {
				t.Errorf("frontmatter surface = %q, want %q", fm.Surface(), surface)
			}
			if body != templates.GenerateSpecTemplate(surface) {
				t.Errorf("body is not the %s profile:\n%s", surface, body)
			}
			for _, name := range templates.SurfaceSubsections[surface] {
				if !strings.Contains(body, "\n### "+name+"\n") {
					t.Errorf("profile %s lacks ### %s", surface, name)
				}
			}
		})
	}
}

func TestCreateDocument_SurfaceWithContent(t *testing.T) {
	t.Parallel()
	base := initArchcore(t)
	c := newTestClient(t, base)
	const content = "## Purpose & Scope\n\nOwn body.\n"
	got := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{
		"type": "spec", "filename": "contract", "surface": "schema", "content": content,
	}))
	fm, body, _ := readDoc(t, base, got.Path)
	if fm.Surface() != "schema" || body != content {
		t.Errorf("surface = %q, body = %q; want schema and the given content", fm.Surface(), body)
	}
}

func TestCreateDocument_SurfaceMissing(t *testing.T) {
	t.Parallel()
	base := initArchcore(t)
	c := newTestClient(t, base)
	got := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{
		"type": "spec", "filename": "contract",
	}))
	if codes := warningCodes(got); len(codes) != 1 || codes[0] != "missing_surface" {
		t.Errorf("warnings = %v, want [missing_surface]", codes)
	}
	fm, body, raw := readDoc(t, base, got.Path)
	if fm.Surface() != "" || strings.Contains(raw, "surface:") {
		t.Errorf("a spec created without surface carries the key:\n%s", raw)
	}
	sum := sha256.Sum256([]byte(body))
	if hex.EncodeToString(sum[:]) != specTemplateV01513 {
		t.Errorf("the spec template without surface differs from v0.15.13:\n%s", body)
	}
}

func TestCreateDocument_SurfaceNoWarningsKey(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, initArchcore(t))
	text := firstText(mustCallTool(t, c, "create_document", map[string]any{"type": "adr", "filename": "choice"}))
	if strings.Contains(text, "warnings") || strings.Contains(text, "surface") {
		t.Errorf("an adr create without surface returns warnings or surface: %s", text)
	}
}

func TestUpdateDocument_Surface(t *testing.T) {
	t.Parallel()
	base := initArchcore(t)
	c := newTestClient(t, base)
	rel := ".archcore/contract.spec.md"
	const original = "---\ntitle: \"Contract\"\nstatus: draft\ntags:\n  - \"api\"\nowner: platform\nreviewed: 2026-01-02\n---\n\n## Purpose & Scope\n\nBody stays.\n"
	if err := os.WriteFile(filepath.Join(base, rel), []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}

	got := decodeJSON[writeResponse](t, mustCallTool(t, c, "update_document", map[string]any{"path": rel, "surface": "schema"}))
	if got.Surface != "schema" || len(got.Warnings) != 0 {
		t.Fatalf("response = %+v, want surface schema and no warnings", got)
	}
	_, _, raw := readDoc(t, base, rel)
	want := strings.Replace(original, "reviewed: 2026-01-02\n", "reviewed: 2026-01-02\nsurface: schema\n", 1)
	if raw != want {
		t.Errorf("first update:\n%s\nwant:\n%s", raw, want)
	}

	if err := os.WriteFile(filepath.Join(base, rel), []byte(strings.Replace(want, "surface: schema\n", "surface: schema\nlast: x\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	mustCallTool(t, c, "update_document", map[string]any{"path": rel, "surface": "protocol"})
	_, _, raw = readDoc(t, base, rel)
	if !strings.Contains(raw, "reviewed: 2026-01-02\nsurface: protocol\nlast: x\n---") || strings.Count(raw, "surface:") != 1 {
		t.Errorf("second update did not replace surface in place:\n%s", raw)
	}

	mustCallTool(t, c, "update_document", map[string]any{"path": rel, "title": "Renamed"})
	if fm, _, _ := readDoc(t, base, rel); fm.Surface() != "protocol" {
		t.Errorf("an update without surface dropped the key: %q", fm.Surface())
	}
}

func TestUpdateDocument_SurfaceWithoutKeyNoWarning(t *testing.T) {
	t.Parallel()
	base := initArchcore(t)
	c := newTestClient(t, base)
	created := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{"type": "spec", "filename": "old"}))
	text := firstText(mustCallTool(t, c, "update_document", map[string]any{"path": created.Path, "title": "Old"}))
	if strings.Contains(text, "warnings") {
		t.Errorf("an update of a spec without surface warns: %s", text)
	}
}

// TestCreateDocument_SurfaceInvalidWarns pins the owner decision on F1: a value
// outside the five is not refused. The write proceeds as if surface were
// absent, and the response carries invalid_surface naming the five values.
func TestCreateDocument_SurfaceInvalidWarns(t *testing.T) {
	t.Parallel()
	base := initArchcore(t)
	c := newTestClient(t, base)
	invalid := func(tool string, got writeResponse) {
		t.Helper()
		if codes := warningCodes(got); len(codes) != 1 || codes[0] != "invalid_surface" {
			t.Errorf("%s warnings = %v, want [invalid_surface]", tool, codes)
		}
		for _, value := range templates.SpecSurfaces() {
			if len(got.Warnings) == 0 || !strings.Contains(got.Warnings[0].Message, value) {
				t.Errorf("%s warning %v does not list %s", tool, got.Warnings, value)
			}
		}
	}

	created := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{"type": "spec", "filename": "contract", "surface": "api"}))
	invalid("create_document", created)
	fm, body, file := readDoc(t, base, created.Path)
	if fm.Surface() != "" || body != templates.GenerateTemplate(templates.TypeSpec) {
		t.Errorf("an invalid surface changed the created spec:\n%s", file)
	}

	updated := decodeJSON[writeResponse](t, mustCallTool(t, c, "update_document", map[string]any{"path": created.Path, "surface": "api"}))
	invalid("update_document", updated)
	if _, _, after := readDoc(t, base, created.Path); after != file {
		t.Errorf("an invalid surface alone changed the file:\n%s", after)
	}

	onlyInvalid := decodeJSON[writeResponse](t, mustCallTool(t, c, "update_document", map[string]any{"path": created.Path, "surface": "cli"}))
	if len(onlyInvalid.Warnings) != 1 || strings.Contains(onlyInvalid.Warnings[0].Message, "written") {
		t.Errorf("an update with only an invalid surface says it wrote: %+v", onlyInvalid.Warnings)
	}
	retitled := decodeJSON[writeResponse](t, mustCallTool(t, c, "update_document", map[string]any{"path": created.Path, "title": "New", "surface": "cli"}))
	invalid("update_document", retitled)
	if fm, _, after := readDoc(t, base, created.Path); fm.Title != "New" || fm.Surface() != "" {
		t.Errorf("an update with an invalid surface lost its other fields or wrote the value:\n%s", after)
	}
}

// TestUpdateDocument_StoredInvalidSurfaceNotEchoed pins that a stored surface
// outside the five is neither echoed nor rewritten by an unrelated update.
func TestUpdateDocument_StoredInvalidSurfaceNotEchoed(t *testing.T) {
	t.Parallel()
	base := initArchcore(t)
	c := newTestClient(t, base)
	rel := ".archcore/stored.spec.md"
	for _, value := range []string{"cli", strings.Repeat("x", 10_000)} {
		original := "---\ntitle: \"Stored\"\nstatus: draft\nsurface: " + value + "\n---\n\n## Purpose & Scope\n\nBody.\n"
		if err := os.WriteFile(filepath.Join(base, rel), []byte(original), 0o644); err != nil {
			t.Fatal(err)
		}
		text := firstText(mustCallTool(t, c, "update_document", map[string]any{"path": rel, "title": "Renamed"}))
		if strings.Contains(text, `"surface"`) {
			t.Errorf("response echoes a stored invalid surface (%d bytes): %.200s", len(value), text)
		}
		if _, _, raw := readDoc(t, base, rel); !strings.Contains(raw, "surface: "+value+"\n") {
			t.Errorf("an update rewrote the stored surface:\n%.200s", raw)
		}
	}
}

func TestCreateDocument_SurfaceIgnored(t *testing.T) {
	t.Parallel()
	base := initArchcore(t)
	c := newTestClient(t, base)
	got := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{
		"type": "adr", "filename": "choice", "surface": "runtime",
	}))
	if codes := warningCodes(got); len(codes) != 1 || codes[0] != "surface_ignored" {
		t.Errorf("create warnings = %v, want [surface_ignored]", codes)
	}
	_, body, before := readDoc(t, base, got.Path)
	if strings.Contains(before, "surface") || body != templates.GenerateTemplate(templates.TypeADR) {
		t.Errorf("an adr created with surface carries it or a spec profile:\n%s", before)
	}

	// An unquoted title is not what the serializer writes, so a rewrite shows.
	noncanonical := strings.Replace(before, `title: "`+"Choice"+`"`, "title: Choice", 1)
	if noncanonical == before {
		t.Fatalf("fixture title is not quoted:\n%s", before)
	}
	if err := os.WriteFile(filepath.Join(base, got.Path), []byte(noncanonical), 0o644); err != nil {
		t.Fatal(err)
	}
	before = noncanonical

	updated := decodeJSON[writeResponse](t, mustCallTool(t, c, "update_document", map[string]any{"path": got.Path, "surface": "runtime"}))
	if codes := warningCodes(updated); len(codes) != 1 || codes[0] != "surface_ignored" {
		t.Errorf("update warnings = %v, want [surface_ignored]", codes)
	}
	if _, _, after := readDoc(t, base, got.Path); after != before {
		t.Errorf("an ignored surface changed the file:\n%s", after)
	}
}

func TestCreateDocument_LegacyTypeWarns(t *testing.T) {
	t.Parallel()
	successor := map[string]string{"mrd": "prd", "brd": "prd", "urd": "prd", "brs": "prd", "strs": "prd", "syrs": "spec", "srs": "spec"}
	base := initArchcore(t)
	c := newTestClient(t, base)
	for _, typ := range templates.ValidTypes() {
		got := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{"type": typ, "filename": "legacy-" + typ}))
		want, legacy := successor[typ]
		var legacyWarnings []string
		for _, w := range got.Warnings {
			if w.Code == "legacy_type" {
				legacyWarnings = append(legacyWarnings, w.Message)
			}
		}
		if !legacy {
			if len(legacyWarnings) > 0 {
				t.Errorf("%s: unexpected legacy_type warning %v", typ, legacyWarnings)
			}
			continue
		}
		if len(legacyWarnings) != 1 || !strings.Contains(legacyWarnings[0], "belongs in a "+want) {
			t.Errorf("%s: legacy_type warnings = %v, want one naming %s", typ, legacyWarnings, want)
		}
		if got.Path != ".archcore/legacy-"+typ+"."+typ+".md" {
			t.Errorf("%s: path = %q", typ, got.Path)
		}
		// The fixture body is what the v0.15.13 binary wrote; the generator of
		// this build must not be the only witness of its own template.
		_, want015, _ := readDoc(t, legacyCorpusDir, "acme-"+typ+"."+typ+".md")
		if _, body, _ := readDoc(t, base, got.Path); body != want015 {
			t.Errorf("%s: body is not the v0.15.13 template", typ)
		}
	}
}

func TestWriteWarnings_SizeCap(t *testing.T) {
	t.Parallel()
	base := initArchcore(t)
	c := newTestClient(t, base)
	long := func(n int) string { return strings.Repeat("Line.\n", n) }
	sizeCap := func(r writeResponse) []string {
		var msgs []string
		for _, w := range r.Warnings {
			if w.Code == "size_cap" {
				msgs = append(msgs, w.Message)
			}
		}
		return msgs
	}

	created := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{
		"type": "spec", "filename": "big", "surface": "schema", "content": long(130),
	}))
	if got := sizeCap(created); len(got) != 1 || !strings.Contains(got[0], "130 lines (cap 120)") {
		t.Errorf("create over the cap: size_cap = %v", got)
	}

	updated := decodeJSON[writeResponse](t, mustCallTool(t, c, "update_document", map[string]any{"path": created.Path, "content": long(121)}))
	if got := sizeCap(updated); len(got) != 1 || !strings.Contains(got[0], "121 lines (cap 120)") {
		t.Errorf("update over the cap: size_cap = %v", got)
	}

	fits := firstText(mustCallTool(t, c, "update_document", map[string]any{"path": created.Path, "content": long(120)}))
	if strings.Contains(fits, "size_cap") {
		t.Errorf("a body at the cap warns: %s", fits)
	}

	uncapped := firstText(mustCallTool(t, c, "create_document", map[string]any{"type": "adr", "filename": "long", "content": long(400)}))
	if strings.Contains(uncapped, "warnings") {
		t.Errorf("a type without a cap warns: %s", uncapped)
	}
}

// TestUpdateDocument_FinishedPlanWarns pins spec-surface-and-legacy-types.spec#8a-8b:
// the update that proves the last task tells the agent to close the plan, and an
// open Waiting on item turns that into a question.
func TestUpdateDocument_FinishedPlanWarns(t *testing.T) {
	t.Parallel()
	c := newTestClient(t, initArchcore(t))
	const open = "## Tasks\n\n1. [x] T1 Do it\n   - proof: go test @ 0123abc\n2. [ ] T2 Do more\n   - proof: —\n"
	done := strings.Replace(open, "2. [ ] T2 Do more\n   - proof: —", "2. [x] T2 Do more\n   - proof: go test @ 0123abc", 1)
	created := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{"type": "plan", "filename": "work", "content": open}))
	finished := func(args map[string]any) string {
		args["path"] = created.Path
		for _, w := range decodeJSON[writeResponse](t, mustCallTool(t, c, "update_document", args)).Warnings {
			if w.Code == "finished_plan" {
				return w.Message
			}
		}
		return ""
	}

	if got := finished(map[string]any{"title": "Work"}); got != "" {
		t.Errorf("a plan with an open task warns: %q", got)
	}
	if got := finished(map[string]any{"content": done}); !strings.Contains(got, "remove_document without asking") {
		t.Errorf("a finished plan: warning = %q", got)
	}
	if got := finished(map[string]any{"content": done + "\n## Waiting on\n\n- Release (owner: ops)\n"}); !strings.Contains(got, "1 Waiting on item(s) are open; ask the user") || strings.Contains(got, "without asking") {
		t.Errorf("a finished plan with an open item: warning = %q", got)
	}
	if got := finished(map[string]any{"status": "rejected"}); got != "" {
		t.Errorf("a rejected plan warns: %q", got)
	}
}

// TestSurfaceArgument_SuppliedNonMembersAreInvalid pins that an empty, padded or
// long surface is a supplied non-member: the write proceeds without the key,
// only invalid_surface returns, and the message does not echo the input.
func TestSurfaceArgument_SuppliedNonMembersAreInvalid(t *testing.T) {
	t.Parallel()
	base := initArchcore(t)
	c := newTestClient(t, base)
	long := strings.Repeat("x", 5000)
	for i, value := range []any{"", " runtime ", long, nil} {
		check := func(tool string, got writeResponse) {
			t.Helper()
			if codes := warningCodes(got); len(codes) != 1 || codes[0] != "invalid_surface" {
				t.Errorf("%s(%.12v) warnings = %v, want [invalid_surface]", tool, value, codes)
				return
			}
			if msg := got.Warnings[0].Message; len(msg) > 300 || (value == long && strings.Contains(msg, long)) {
				t.Errorf("%s warning echoes or is unbounded (%d bytes)", tool, len(msg))
			}
		}
		created := decodeJSON[writeResponse](t, mustCallTool(t, c, "create_document", map[string]any{"type": "spec", "filename": "s" + strconv.Itoa(i), "surface": value}))
		check("create_document", created)
		if fm, _, file := readDoc(t, base, created.Path); fm.Surface() != "" {
			t.Errorf("surface %.12v was written:\n%.200s", value, file)
		}
		check("update_document", decodeJSON[writeResponse](t, mustCallTool(t, c, "update_document", map[string]any{"path": created.Path, "surface": value})))
	}
}
