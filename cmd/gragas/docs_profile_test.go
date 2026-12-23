package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// loadArgs keeps the tables and views a rulebook is loaded with.
type loadArgs struct {
	port.Store
	tables      *[]contract.Table
	definitions *[]port.Definition
}

func (s loadArgs) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	*s.tables, *s.definitions = tables, definitions
	return s.Store.Load(ctx, tables, checks, definitions, files)
}

// docsStore is ports over the real store and assets, and an open empty store.
func docsStore(t *testing.T) (port.Ports, port.Rulebook) {
	t.Helper()
	p := world(t, nil, config.Config{})
	t.Cleanup(func() {
		if c, ok := p.Store.(io.Closer); ok {
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	var tables []contract.Table
	var views []port.Definition
	if err := coreapi.ValidateRulebook(t.Context(), loadArgs{p.Store, &tables, &views}, nil); err != nil {
		t.Fatal(err)
	}
	rb, err := p.Store.Load(t.Context(), tables, nil, views, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	return p, rb
}

// docsRoot is a root whose profiles folder holds files.
func docsRoot(t *testing.T, p port.Ports, files map[string]string) model.Root {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "profiles"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		filestest.WriteFile(t, filepath.Join(dir, "profiles", name), []byte(content))
	}
	return opened(t, p, dir)
}

func shippedProfile(t *testing.T, p port.Ports, name string) string {
	t.Helper()
	b, err := p.Assets.Read("profiles/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// The shipped docusaurus profile places each field where the table of
// docs/spec.md, domain 6, does.
func TestTheDocusaurusProfileIsTheSpecsPlacement(t *testing.T) {
	t.Parallel()
	p, rb := docsStore(t)
	got, bad, err := coreapi.LoadDocsProfile(t.Context(), p, rb, "docusaurus", "", "")
	if err != nil || len(bad) > 0 {
		t.Fatalf("%v %+v", err, bad)
	}
	spec, err := os.ReadFile("../../docs/spec.md")
	if err != nil {
		t.Fatal(err)
	}
	_, table, found := strings.Cut(string(spec), "**Placements in the profile for a Markdown docs platform")
	if !found {
		t.Fatal("docs/spec.md has lost the placements table")
	}
	want := map[string]model.DocsPlace{}
	for _, place := range []model.DocsPlace{model.DocsFrontMatter, model.DocsBody, model.DocsOmitted} {
		for line := range strings.Lines(table) {
			cells := strings.Split(line, "|")
			if len(cells) < 3 || !strings.EqualFold(strings.TrimSpace(cells[1]), string(place)) {
				continue
			}
			for f := range strings.SplitSeq(strings.TrimSpace(cells[2]), ", ") {
				if f != "none" {
					want[strings.TrimSuffix(f, " (always standard)")] = place
				}
			}
			break
		}
	}
	if len(want) != len(got.Fields) {
		t.Errorf("the spec places %d fields, the profile %d", len(want), len(got.Fields))
	}
	for _, f := range got.Fields {
		if f.Place != want[f.Name] {
			t.Errorf("%s is in %q, the spec says %q", f.Name, f.Place, want[f.Name])
		}
	}
}

func TestAProjectsProfileBeatsTheRulebooksAndThatTheShippedOne(t *testing.T) {
	t.Parallel()
	p, rb := docsStore(t)
	shipped := shippedProfile(t, p, "docusaurus")
	with := func(word string) model.Root {
		return docsRoot(t, p, map[string]string{"docusaurus.json": strings.Replace(shipped, `"standard"`, `"`+word+`"`, 1)})
	}
	book, project, empty := with("book"), with("project"), docsRoot(t, p, nil)
	for _, c := range []struct {
		project, rulebook model.Root
		want              string
	}{
		{empty, empty, "standard"},
		{empty, book, "book"},
		{project, book, "project"},
	} {
		got, bad, err := coreapi.LoadDocsProfile(t.Context(), p, rb, "docusaurus", c.project, c.rulebook)
		if err != nil || len(bad) > 0 {
			t.Fatalf("%v %+v", err, bad)
		}
		if got.Fields[2].Value != c.want {
			t.Errorf("type = %q, want %q", got.Fields[2].Value, c.want)
		}
	}
	if _, bad, err := coreapi.LoadDocsProfile(t.Context(), p, rb, "markdown", "", ""); err != nil || len(bad) > 0 {
		t.Errorf("markdown: %v %+v", err, bad)
	}
}

func TestADocsProfileIsRefusedNamingTheLine(t *testing.T) {
	t.Parallel()
	p, rb := docsStore(t)
	shipped := shippedProfile(t, p, "docusaurus")
	for _, c := range []struct {
		old, new string
		line     int
		says     string
	}{
		{`"type":`, `type:`, 5, "a profile is JSON"},
		{`"rules.statement"`, `"rules.title"`, 4, "rules.title is no column"},
		{`"rules.statement"`, `"lock_nothing.title"`, 4, "is no column"},
		{`"rules.statement"`, `"upper(rules.statement)"`, 4, "no expression"},
		{`"value": "standard"`, `"value": "${rules.kind}"`, 5, "no expression"},
		{`"value": "standard"`, `"if": "standard"`, 5, `unknown key "if"`},
		{`"value": "standard"`, `"$ref": "other.json"`, 5, `unknown key "$ref"`},
		{`"value": "standard"`, `"value": "standard", "column": "rules.status"`, 5, "one of the two"},
		{`"column": "rules.status"`, `"column": "rules.status", "dimension": "owner"`, 6, "rule_tags.tag_id alone"},
		{`"dimension": "owner"`, `"dimension": {"not": "owner"}`, 7, "no expression"},
		{`"enforced by"`, `"enforcers"`, 8, `"enforcers" is no exported field`},
		{`"rules/{rules.rule_id}"`, `"rules/{rules.slug}"`, 16, "rules.slug is no column"},
		{`"rules/{rules.rule_id}"`, `"rules/{{ rule }}"`, 16, "no expression"},
	} {
		root := docsRoot(t, p, map[string]string{"site.json": strings.Replace(shipped, c.old, c.new, 1)})
		_, bad, err := coreapi.LoadDocsProfile(t.Context(), p, rb, "site", root, "")
		if err != nil {
			t.Fatal(err)
		}
		said := false
		for _, f := range bad {
			said = said || f.Line == c.line && strings.Contains(f.Msg, c.says)
		}
		if !said {
			t.Errorf("%s: want line %d saying %q, got %+v", c.new, c.line, c.says, bad)
		}
	}
	lacking := docsRoot(t, p, map[string]string{"site.json": strings.Replace(shipped,
		`    "type": {"place": "front matter", "value": "standard"},`+"\n", "", 1)})
	_, bad, err := coreapi.LoadDocsProfile(t.Context(), p, rb, "site", lacking, "")
	if err != nil || len(bad) != 1 || !strings.Contains(bad[0].Msg, `"type" is not placed`) {
		t.Errorf("a field left out: %v %+v", err, bad)
	}
}

func TestAnUnknownDocsProfileNamesTheKnownOnes(t *testing.T) {
	t.Parallel()
	p, rb := docsStore(t)
	root := docsRoot(t, p, map[string]string{"site.json": "{}"})
	for _, name := range []string{"nowhere", "../profiles/site"} {
		_, bad, err := coreapi.LoadDocsProfile(t.Context(), p, rb, name, root, "")
		if err != nil || len(bad) != 1 || !strings.HasSuffix(bad[0].Msg, "docusaurus, markdown, site") {
			t.Errorf("%s: %v %+v", name, err, bad)
		}
	}
}
