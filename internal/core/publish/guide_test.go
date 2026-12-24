package publish

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

func TestAGuidePageCarriesTheBlocksOfItsRules(t *testing.T) {
	t.Parallel()
	b := &docsBook{name: "book", language: "en", licence: "CC0-1.0", profile: model.DocsProfile{
		Fields: []model.DocsField{{Name: "title", Place: model.DocsBody}},
	}}
	read := guideBooks{
		cites: map[string][]guideCite{"s": {
			{Rule: "a.1", Location: "Errors"}, {Rule: "a.1", Location: "errors"},
			{Rule: "a.2", Location: "errors"}, {Rule: "a.3", Location: "Errors"},
			{Rule: "a.4", Location: "gone"},
		}},
		rules: map[string]guideRule{
			"a.1": {Rule: "a.1", Statement: "One.", Strength: "MUST", Standing: docsStanding{Word: "enforced"}},
			"a.2": {Rule: "a.2", Statement: "Two.", Standing: docsStanding{Word: "retired"}},
			"a.3": {Rule: "a.3", Statement: "Old.", ReplacedBy: "a.1", Standing: docsStanding{Word: "retired"}},
			"a.4": {Rule: "a.4", Statement: "Four.", Standing: docsStanding{Word: "advisory"}},
		},
		credit: map[string]string{"s": "them"},
	}
	g := guide{ID: "g", Source: "s", Title: "Guide", Sections: []guideSection{{Heading: "Errors", Body: "Prose."}}}
	page, carried, err := b.guidePage(g, read)
	if err != nil {
		t.Fatal(err)
	}
	want := "# Guide\n\n## Errors\n\nProse.\n"
	text := string(page.Data)
	if !strings.HasPrefix(text, want) || page.Path != "guides/g.md" {
		t.Errorf("%s = %q, want it to begin %q", page.Path, text, want)
	}
	if !slices.Equal(carried, []string{"a.1", "a.2", "a.3", "a.4"}) {
		t.Errorf("carried %v", carried)
	}
	after := strings.Index(text, "## "+uncited)
	if after < 0 || strings.Index(text, "a.4") < after || strings.Count(text, "- [a.1](../rules/a.1.md): One.\n") != 1 {
		t.Errorf("the page places its blocks wrongly:\n%s", text)
	}
	for _, id := range carried {
		block, err := ruleBlock(read.rules[id])
		if err != nil || !strings.Contains(text, block) {
			t.Errorf("the page lacks the block of %s, %q: %v", id, block, err)
		}
	}
	if old, _ := ruleBlock(read.rules["a.3"]); strings.Contains(old, "Old.") || !strings.Contains(old, "retired") {
		t.Errorf("a replaced rule's block = %q", old)
	}
}

// answers is a rulebook that answers a query by the first key its text holds.
type answers struct {
	port.Rulebook
	rows map[string]model.StoreRows
}

func (a answers) Select(_ context.Context, query string, _ ...any) (model.StoreRows, error) {
	for key, rows := range a.rows {
		if strings.Contains(query, key) {
			return rows, nil
		}
	}
	return model.StoreRows{}, fmt.Errorf("no answer for %q", query)
}

func table(columns string, rows ...string) model.StoreRows {
	out := model.StoreRows{Columns: strings.Fields(columns)}
	for _, r := range rows {
		cells := []any{}
		for c := range strings.SplitSeq(r, ";") {
			cells = append(cells, c)
		}
		out.Rows = append(out.Rows, cells)
	}
	return out
}

// The list names a part's tag that has no guide, and no other tag without one;
// and each include file is listed for the manifest, the same on a second run.
func TestTheGuideListAndIncludeFiles(t *testing.T) {
	t.Parallel()
	rb := answers{rows: map[string]model.StoreRows{
		"FROM documents d JOIN sources": table("document_id source_id title attribution", "g;s;Guide;"),
		"FROM document_sections":        table("document_id heading body", "g;Errors;Prose."),
		"FROM rule_sources":             table("source_id rule_id location", "s;a.1;errors"),
		"FROM rules r JOIN rule_standing": table("rule_id statement strength replaced_by_rule_id standing is_trial is_blocked is_unproven is_warns",
			"a.1;One.;MUST;;enforced;false;false;false;false"),
		"FROM tags":            table("tag_id dimension_id", "go;"+model.PartDimension, "sql;"+model.PartDimension, "style;topic"),
		"FROM document_tags t": table("tag_id document_id title", "go;g;Guide"),
	}}
	b := &docsBook{name: "book", language: "en", licence: "CC0-1.0"}
	first, err := b.guidePages(t.Context(), rb)
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.guidePages(t.Context(), rb)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Error("a second run gave other pages")
	}
	pages := map[string]string{}
	for _, p := range first {
		pages[p.Path] = string(p.Data)
		if p.Rendering.Path != p.Path {
			t.Errorf("%s is listed as %q", p.Path, p.Rendering.Path)
		}
	}
	if want := "\n- go: [Guide](guides/g.md)\n- sql: not written\n"; pages["guides.md"] != want {
		t.Errorf("guides.md = %q, want %q", pages["guides.md"], want)
	}
	if block := pages["blocks/a.1.md"]; block == "" || !strings.Contains(pages["guides/g.md"], block) {
		t.Errorf("the include file %q is not the page's block:\n%s", block, pages["guides/g.md"])
	}
}
