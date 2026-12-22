package main

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The rows of every rule and each profile's navigation fragment, made from the
// rulebook in testdata/docs-export by a real store, are the goldens beside it;
// without the rulebook's addresses the rows hold no link.
func TestTheNavigationAndTheRowsOfTheFixtureExport(t *testing.T) {
	t.Parallel()
	dir := filepath.Join("testdata", "docs-export")
	read := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var files []model.StoreFile
	for _, table := range []string{"rulebook", "rules", "dimensions", "tags", "rule_tags", "sources", "rule_sources", "documents", "document_sections"} {
		files = append(files, model.StoreFile{Name: table + ".jsonl", Data: read(table + ".jsonl")})
	}
	p := shutWorld(t)
	rb, err := p.Store.Load(t.Context(), append(contract.Tables(), contract.CopyTables()...), nil, markedViews(t), files)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closing(t, rb))
	for _, c := range []struct{ profile, nav, rows string }{
		{"markdown", "nav.md", "rows-markdown.json"},
		{"docusaurus", "sidebar.json", "rows.json"},
	} {
		profile, bad, err := coreapi.LoadDocsProfile(t.Context(), world(nil, config.Config{}), rb, c.profile, "", "")
		if err != nil || len(bad) != 0 {
			t.Fatalf("%s: %v %v", c.profile, bad, err)
		}
		pages, bad, err := coreapi.DocsPages(t.Context(), rb, profile)
		if err != nil || len(bad) != 0 {
			t.Fatalf("%s: %v %v", c.profile, bad, err)
		}
		for file, golden := range map[string]string{c.nav: c.nav, "rows.json": c.rows} {
			i := slices.IndexFunc(pages, func(p model.DocsPage) bool { return p.Path == file })
			if i < 0 {
				t.Fatalf("%s writes no %s", c.profile, file)
			}
			if want := string(read(golden + ".golden")); string(pages[i].Data) != want {
				t.Errorf("%s of %s:\n%s\nwant:\n%s", file, c.profile, pages[i].Data, want)
			}
		}
	}
	for i, f := range files {
		if f.Name == "rulebook.jsonl" {
			files[i].Data = regexp.MustCompile(`,"(docs|explorer)_url":"[^"]*"`).ReplaceAll(f.Data, nil)
		}
	}
	rb, err = p.Store.Load(t.Context(), append(contract.Tables(), contract.CopyTables()...), nil, markedViews(t), files)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closing(t, rb))
	profile, bad, err := coreapi.LoadDocsProfile(t.Context(), world(nil, config.Config{}), rb, "docusaurus", "", "")
	if err != nil || len(bad) != 0 {
		t.Fatal(bad, err)
	}
	pages, bad, err := coreapi.DocsPages(t.Context(), rb, profile)
	if err != nil || len(bad) != 0 {
		t.Fatal(bad, err)
	}
	i := slices.IndexFunc(pages, func(p model.DocsPage) bool { return p.Path == "rows.json" })
	if i < 0 || strings.Contains(string(pages[i].Data), "example.") {
		t.Error("with no base address a link is printed, or there are no rows")
	}
}

// closing closes a loaded rulebook, so its folder goes with the test.
func closing(t *testing.T, rb io.Closer) func() {
	t.Helper()
	return func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	}
}

// markedViews are the standing views with rule_standing saying each rule's
// marks, which the pages read and the product's view does not say yet. For
// rules with no binding it answers as the view that does: take it out then.
func markedViews(t *testing.T) []port.Definition {
	t.Helper()
	views := slices.Clone(standingViews(t))
	for i, v := range views {
		if v.Name == "rule_standing" {
			views[i].Query = `SELECT rule_id, status, strength,
CASE WHEN status IN ('proposed', 'retired') THEN status ELSE 'planned' END AS standing,
false AS is_trial, false AS is_blocked, false AS is_unproven FROM rules`
		}
	}
	return views
}
