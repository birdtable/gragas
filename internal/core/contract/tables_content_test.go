package contract

import (
	"slices"
	"strings"
	"testing"
)

// TestRowsOfTheShapeOfTheRulebookLoadIntoTheContentTables: a source of each
// kind, a decision that supersedes another and cites a source, a rule and a
// binding, a retired term, and a guide of two sections load. A kind that is
// none of the seven, a status that is neither active nor retired, a section
// numbered 0 or twice, and a source named twice are refused.
// Risk: a closed set drifts from the model's, or a guide's text is kept in a
// column of documents and not in its sections.
func TestRowsOfTheShapeOfTheRulebookLoadIntoTheContentTables(t *testing.T) {
	t.Parallel()
	cases := []struct {
		table string
		good  []row
		bad   []row
		want  []string
	}{
		{"sources", []row{
			{"source_id": "wcag", "kind": "standard", "title": "WCAG 2.2", "locator": "https://www.w3.org/TR/WCAG22/", "verified": "2026-11-02"},
			{"source_id": "d4", "kind": "own-decision", "title": "Four", "locator": "d4"},
			{"source_id": "rfc9110", "kind": "decision-record", "title": "HTTP", "locator": "RFC 9110", "attribution": "IETF"},
		}, []row{
			{"source_id": "x", "kind": "blog", "title": "t", "locator": "l"},
			{"source_id": "wcag", "kind": "guide", "title": "t", "locator": "l"},
		}, []string{"the CHECK allows", "primary key"}},
		{"decisions", []row{
			{"decision_id": "d1", "title": "One", "text": "Do it.", "rejected": []string{"not it"}, "cited_sources": []string{}, "cited_rules": []string{}, "cited_bindings": []string{}, "who": "sam", "decided_on": "2026-01-02", "superseded_by": "d2"},
			{"decision_id": "d2", "title": "Two", "text": "Do it again.", "rejected": []string{}, "cited_sources": []string{"wcag"}, "cited_rules": []string{"go.style.1"}, "cited_bindings": []string{"go.style.1 lint x"}, "who": "sam", "decided_on": "2026-02-03", "supersedes": "d1"},
		}, []row{
			{"decision_id": "d2", "title": "Again", "text": "t", "rejected": []string{}, "cited_sources": []string{}, "cited_rules": []string{}, "cited_bindings": []string{}, "who": "sam", "decided_on": "2026-03-04"},
			{"title": "No key", "text": "t", "rejected": []string{}, "cited_sources": []string{}, "cited_rules": []string{}, "cited_bindings": []string{}, "who": "sam", "decided_on": "2026-03-04"},
		}, []string{"primary key", "primary key"}},
		{"terms", []row{
			{"term_id": "tool", "definition": "a program", "literal": "go", "status": "active"},
			{"term_id": "old", "definition": "gone", "status": "retired"},
		}, []row{
			{"term_id": "new", "definition": "d", "status": "draft"},
		}, []string{"the CHECK allows"}},
		{"documents", []row{
			{"document_id": "style", "source_id": "d4", "title": "The style guide"},
		}, []row{
			{"document_id": "style", "source_id": "d4", "title": "Again"},
		}, []string{"primary key"}},
		{"document_sections", []row{
			{"document_id": "style", "n": 1, "heading": "Names", "body": "Name things."},
			{"document_id": "style", "n": 2, "heading": "Size", "body": "Keep them small."},
		}, []row{
			{"document_id": "style", "n": 0, "heading": "Zero", "body": "b"},
			{"document_id": "style", "n": 2, "heading": "Twice", "body": "b"},
		}, []string{"at least 1", "primary key"}},
	}
	for _, c := range cases {
		tb := tableNamed(t, c.table)
		if got := loaded(tb, c.good); got != "" {
			t.Fatalf("%s: rows of the shape of the rulebook are refused: %s", c.table, got)
		}
		for i, bad := range c.bad {
			if got := loaded(tb, append(slices.Clone(c.good), bad)); !strings.Contains(got, c.want[i]) {
				t.Errorf("%s: the load answered %q for the bad row %d, want a refusal naming %q", c.table, got, i, c.want[i])
			}
		}
	}
}

// TestADocumentKeepsItsTextInItsSections: documents has no column that holds a
// document's text, so a guide's long text is in document_sections alone.
// Risk: a body column on documents makes a guide a row too large to read in
// part.
func TestADocumentKeepsItsTextInItsSections(t *testing.T) {
	t.Parallel()
	for _, c := range tableNamed(t, "documents").Columns {
		if c.Name == "body" || c.Name == "text" || c.Name == "sections" {
			t.Errorf("documents has the column %s, and a document's text is in document_sections", c.Name)
		}
	}
}

// TestReasoningNeedNotGiveADefinition: a row of rule_reasoning with pros and
// no definition loads, as a rule's reasoning may give either.
// Risk: a rulebook whose reasoning is pros and cons alone cannot be kept as
// tables.
func TestReasoningNeedNotGiveADefinition(t *testing.T) {
	t.Parallel()
	got := loaded(tableNamed(t, "rule_reasoning"), []row{{"rule_id": "go.errors.1", "pros": []string{"p"}, "cons": []string{}}})
	if got != "" {
		t.Errorf("reasoning with no definition was refused: %s", got)
	}
}
