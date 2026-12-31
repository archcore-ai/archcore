// Normative properties pinned here — tool-descriptions-fit-the-host-cap.adr:
//
//  1. A tool description holds at most hostDescriptionCap UTF-16 units, unless
//     overCapTools lists the tool with the reason.
//  2. A tool listed in overCapTools still exceeds the cap and is still registered.
//  3. The part of the add_relation description that the host passes on carries
//     the relation policy.
//  4. The part of the search_documents description that the host passes on
//     carries the empty-result, truncation, write-safety, and precedence rules.
//  5. The part of the create_document description that the host passes on
//     separates a rule from an adr, names the plan task form, and marks the
//     types an agent must not pick on its own.
//  6. The update_document description and the server instructions tell an agent
//     to correct a document the user's change made wrong without asking —
//     requested-change-approves-its-corrections.adr.
package mcp

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// hostDescriptionCap is how many UTF-16 units of a tool description Claude Code
// passes to the model. The rest never reaches it, so a rule placed past the cap
// does not exist for that host — tool-descriptions-fit-the-host-cap.adr.
const hostDescriptionCap = 2048

var overCapTools = map[string]string{
	"create_document": "the document-type catalog fills the cap, and the Returns paragraph sits past it",
}

func registeredTools(t *testing.T) map[string]string {
	t.Helper()
	srv := NewServer(t.TempDir(), "test",
		WithHostWiring(func(string, string, bool) ([]byte, error) { return nil, nil }))
	descriptions := make(map[string]string)
	for name, tool := range srv.ListTools() {
		descriptions[name] = tool.Tool.Description
	}
	if len(descriptions) == 0 {
		t.Fatal("the server registered no tools, so this test proves nothing")
	}
	return descriptions
}

func hostVisible(description string) string {
	units := utf16.Encode([]rune(description))
	if len(units) > hostDescriptionCap {
		units = units[:hostDescriptionCap]
	}
	return string(utf16.Decode(units))
}

func TestToolDescriptions_FitTheHostCap(t *testing.T) {
	t.Parallel()
	descriptions := registeredTools(t)
	for name, description := range descriptions {
		units := len(utf16.Encode([]rune(description)))
		reason, exempt := overCapTools[name]
		switch {
		case units > hostDescriptionCap && !exempt:
			t.Errorf("%s: the description holds %d UTF-16 units and the host passes on %d, so its tail never reaches the model",
				name, units, hostDescriptionCap)
		case units <= hostDescriptionCap && exempt:
			t.Errorf("%s: the description now fits the cap at %d units, so remove it from overCapTools (%s)",
				name, units, reason)
		}
	}
	for name := range overCapTools {
		if _, ok := descriptions[name]; !ok {
			t.Errorf("overCapTools lists %q and the server does not register it", name)
		}
	}
}

func TestAddRelationDescription_CarriesTheRelationPolicy(t *testing.T) {
	t.Parallel()
	visible := hostVisible(registeredTools(t)["add_relation"])
	for _, phrase := range []string{
		"list_relations",
		"joint reading task",
		"do not use related as a fallback",
		"reverse related",
		"leave the pair unlinked",
		"warnings",
	} {
		if !strings.Contains(visible, phrase) {
			t.Errorf("the host-visible add_relation description lacks %q: the relation policy has no other surface that reaches the model whole", phrase)
		}
	}
}

func TestSearchDocumentsDescription_CarriesTheReadingRules(t *testing.T) {
	t.Parallel()
	visible := hostVisible(registeredTools(t)["search_documents"])
	for _, phrase := range []string{
		"near_misses",
		"missing",
		"Open those documents",
		"never write back a shortened body",
		"the local one is authoritative",
		"hits and index at its start",
		"candidates",
	} {
		if !strings.Contains(visible, phrase) {
			t.Errorf("the host-visible search_documents description lacks %q: a rule past the cap never reaches the model", phrase)
		}
	}
}

func TestCreateDocumentDescription_CarriesTheTypeChoice(t *testing.T) {
	t.Parallel()
	visible := hostVisible(registeredTools(t)["create_document"])
	last := -1
	for _, phrase := range []string{
		"rule — Settled constraint or choice, its reason inside, no adr beside it",
		"adr — Settled choice over a named rejected alternative; none named: write a rule, unless told \"adr\"",
		"rfc — Open choice: the options stand and the owner has not chosen; never a draft adr",
		"rnd — A choice waits for a fact that no source holds yet",
		"evidence — One external material a claim rests on, when the claim falls if the material is wrong",
		"journey — A user path no spec covers yet, wanted or agreed; needs no prd",
		"scenario — Flows and examples of one linked spec, when a user sees the behavior; the spec itself holds no examples",
		"prd — Product outcome wider than one spec",
		"plan — Two or more dependent tasks",
		`"1. [ ] T1 <action>"`,
		`"- proof: <check> @ <commit sha>"`,
		"Types to create only when the user or a skill asks:",
		"idea —",
		"research —",
		"task-type —",
		"cpat —",
	} {
		at := strings.Index(visible, phrase)
		if at <= last {
			t.Errorf("%q is missing from the host-visible create_document description or out of order", phrase)
		}
		last = at
	}
}

func TestUpdateDocumentDescription_CorrectsWithoutAsking(t *testing.T) {
	t.Parallel()
	description := registeredTools(t)["update_document"]
	for _, want := range []string{
		"When the user's change makes a local document wrong, accepted or not, correct that part without asking and keep the status.",
		"A reversed decision gets a new adr that supersedes the old one, whose status stays.",
		"Ask before breaking an accepted rule or decision the user did not address.",
		"If the user did not order the new behavior, fix the code, not the document.",
	} {
		if !strings.Contains(description, want) {
			t.Errorf("update_document description lacks %q", want)
		}
	}
	if strings.Contains(description, "Confirm the intended changes") {
		t.Error("update_document asks for a confirmation the user's order already gives")
	}
	if instructions := buildInstructions("", nil, nil); !strings.Contains(instructions, "If the user's change makes a local document wrong, accepted or not, correct it without asking.") {
		t.Error("the server instructions do not carry the correction rule")
	}
}
