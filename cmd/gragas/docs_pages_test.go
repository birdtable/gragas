package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// fixturePages are the pages of the fixture export under a profile, with rows
// added to its tables.
func fixturePages(t *testing.T, name string, more map[string]string) []model.DocsPage {
	t.Helper()
	var files []model.StoreFile
	for _, table := range []string{"rulebook", "rules", "rule_reasoning", "dimensions", "tags", "rule_tags", "sources", "rule_sources", "documents", "document_sections", "decisions", "terms"} {
		data, err := os.ReadFile(filepath.Join("testdata", "docs-export", table+".jsonl"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
		files = append(files, model.StoreFile{Name: table + ".jsonl", Data: append(data, more[table]...)})
	}
	p := testWorld(t, nil, config.Config{})
	rb, err := p.Store.Load(t.Context(), slices.Concat(contract.Tables(), contract.CopyTables(), contract.StandingTables(), contract.LineTables()), nil, standingViews(t), files)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closing(t, rb))
	profile, bad, err := coreapi.LoadDocsProfile(t.Context(), p, rb, name, "", "")
	if err != nil || len(bad) != 0 {
		t.Fatal(bad, err)
	}
	pages, bad, err := coreapi.DocsPages(t.Context(), rb, profile, nil)
	if err != nil || len(bad) != 0 {
		t.Fatal(bad, err)
	}
	return pages
}

// pageIsGolden holds the page at path to the golden of that name beside the
// fixture.
func pageIsGolden(t *testing.T, pages []model.DocsPage, path, golden string) {
	t.Helper()
	i := slices.IndexFunc(pages, func(p model.DocsPage) bool { return p.Path == path })
	if i < 0 {
		t.Fatalf("no page %s", path)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "docs-export", golden))
	if err != nil {
		t.Error(err)
	}
	if string(pages[i].Data) != string(want) {
		t.Errorf("%s:\n%s<end>\nwant:\n%s<end>", path, pages[i].Data, want)
	}
}

// TestAGuidePageOfASectionWithThreeRules: the fixture export's guide, with two
// more rules cited by its one section, is the golden: the three stand under the
// heading, each with its statement, strength and standing.
// Risk: a guide that shows one rule of its section, or one under another.
func TestAGuidePageOfASectionWithThreeRules(t *testing.T) {
	t.Parallel()
	pages := fixturePages(t, "docusaurus", map[string]string{
		"rules": `{"rule_id":"go.errors.3","statement":"Name what failed.","strength":"should","status":"active","origin":"authored"}` + "\n" +
			`{"rule_id":"go.errors.4","statement":"Log an error once.","strength":"must","status":"active","origin":"authored"}` + "\n",
		"rule_sources": `{"rule_id":"go.errors.3","n":1,"source_id":"wrapping","backs":"statement","location":"wrapping"}` + "\n" +
			`{"rule_id":"go.errors.4","n":1,"source_id":"wrapping","backs":"statement","location":"wrapping"}` + "\n",
	})
	pageIsGolden(t, pages, "guides/errors.md", "guide-three-rules.md.golden")
}

// TestTheDecisionAndTermPagesNameTheirRules: a decision's page lists the rules
// that cite it and a term's page the rules that use it, each held to a golden.
// Risk: either list empties and no committed file shows it.
func TestTheDecisionAndTermPagesNameTheirRules(t *testing.T) {
	t.Parallel()
	pages := fixturePages(t, "docusaurus", map[string]string{
		"decisions":    `{"decision_id":"keep-cause","title":"Keep the cause","text":"An error is wrapped.","rejected":["Log and go on"],"cited_sources":["wrapping"],"cited_rules":[],"cited_bindings":[],"who":"the owners","decided_on":"2026-01-02"}` + "\n",
		"terms":        `{"term_id":"cause","definition":"The error underneath.","status":"active"}` + "\n",
		"sources":      `{"source_id":"kept","kind":"own-decision","title":"Keep the cause","locator":"keep-cause"}` + "\n",
		"rule_sources": `{"rule_id":"go.errors.1","n":2,"source_id":"kept","backs":"statement"}` + "\n",
	})
	pageIsGolden(t, pages, "decisions/keep-cause.md", "decision.md.golden")
	pageIsGolden(t, pages, "terms/cause.md", "term.md.golden")
}

// TestANarrowProfilesPageNamesWhatItLeavesOut: the markdown profile has no
// place for a rule's type; its page is the golden and its rendering, which the
// manifest holds, lists the field.
// Risk: a field left out of a page with nothing that says so.
func TestANarrowProfilesPageNamesWhatItLeavesOut(t *testing.T) {
	t.Parallel()
	pages := fixturePages(t, "markdown", nil)
	pageIsGolden(t, pages, "rules/go.errors.1.md", "rule-narrow.md.golden")
	i := slices.IndexFunc(pages, func(p model.DocsPage) bool { return p.Path == "rules/go.errors.1.md" })
	if got := pages[i].Rendering.Omitted; !slices.Equal(got, []string{"type"}) {
		t.Errorf("omitted: %v", got)
	}
}
