package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// comparedStores loads the same files into the real store and the stand-in and
// says where a query of the load answers other rows.
type comparedStores struct {
	port.Store
	stand    port.Store
	t        *testing.T
	compared *int
}

func (s comparedStores) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	real, err := s.Store.Load(ctx, tables, checks, definitions, files)
	if err != nil {
		return nil, err
	}
	fake, err := s.stand.Load(ctx, tables, checks, definitions, files)
	if err != nil {
		s.t.Errorf("the stand-in refuses what the store loads: %v", err)
		return real, nil
	}
	for name, query := range coreapi.LoadQueries() {
		want, werr := real.Select(ctx, query)
		got, gerr := fake.Select(ctx, query)
		if werr != nil || gerr != nil {
			s.t.Errorf("%s: the store says %v, the stand-in %v", name, werr, gerr)
			continue
		}
		if w, g := decodedRows(want), decodedRows(got); !reflect.DeepEqual(w, g) {
			s.t.Errorf("%s:\nstore    %v\nstand-in %v", name, w, g)
		}
		if len(want.Rows) > 0 {
			*s.compared++
		}
	}
	return real, nil
}

// decodedRows is rows with each cell that is JSON text read, so two writings of
// one value are one.
func decodedRows(r model.StoreRows) []string {
	out := []string{fmt.Sprint(r.Columns)}
	for _, row := range r.Rows {
		cells := make([]any, len(row))
		for i, c := range row {
			cells[i] = c
			var v any
			// a JSON string keeps its quotes: the load reads the cell as JSON, so
			// one written without them is another value
			if s, ok := c.(string); ok && !strings.HasPrefix(s, `"`) && json.Unmarshal([]byte(s), &v) == nil {
				cells[i] = v
			}
		}
		out = append(out, fmt.Sprintf("%#v", cells))
	}
	return out
}

// The core's tests read a rulebook kept as tables through the stand-in store,
// so it answers the load's queries as the store does.
func TestTheStandInReadsTablesAsTheStoreDoes(t *testing.T) {
	t.Parallel()
	w := testWorld(t, nil, config.Config{})
	stand := porttest.NewWorld(t)
	stand.ReadTables(coreapi.LoadQueries())
	compared := 0
	w.Store = comparedStores{Store: hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...), stand: stand.Ports().Store, t: t, compared: &compared}
	root, err := w.Tree.Open("../../internal/host/assets/fixture/base")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := coreapi.LoadBook(t.Context(), w, root); err != nil {
		t.Fatal(err)
	}
	// The small book must have rows for most queries, or the test says little.
	if compared < 25 {
		t.Errorf("only %d queries answered a row", compared)
	}
}

// Both stores refuse a line that names a member twice.
func TestTheStandInRefusesAMemberNamedTwiceAsTheStoreDoes(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	for name, text := range porttest.BookFiles(model.Book{Identity: model.RulebookIdentity{Name: "twice", Version: "1.0.0", Licences: model.Licences{Rules: "MIT"},
		Owners: []string{"alex"}, Governance: model.Governance{Contribution: model.ContributionOpen, TrialReleases: 2, ReviewDays: 180}}}) {
		writeIn(t, dir, name, strings.Replace(text, `"name":`, `"name":"twice","name":`, 1))
	}
	stand := porttest.NewWorld(t)
	stand.ReadTables(coreapi.LoadQueries())
	for who, store := range map[string]port.Store{
		"the store":    hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...),
		"the stand-in": stand.Ports().Store,
	} {
		w := testWorld(t, nil, config.Config{})
		w.Store = store
		root, err := w.Tree.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := coreapi.LoadBook(t.Context(), w, root)
		if err != nil || !strings.Contains(fmt.Sprint(got.Findings), "a member is named twice") {
			t.Errorf("%s: LoadBook found %+v, %v; want the member named twice", who, got.Findings, err)
		}
	}
}

// A test of the core states its book and porttest.BookFiles writes its tables,
// so the store loads what the helper writes as the book stated.
func TestTheStoreLoadsAStatedBook(t *testing.T) {
	t.Parallel()
	book := model.Book{
		Identity: model.RulebookIdentity{Name: "stated", Version: "1.0.0", Licences: model.Licences{Rules: "MIT"}, Owners: []string{"alex"},
			Governance: model.Governance{Contribution: model.ContributionOpen, TrialReleases: 2, ReviewDays: 180}},
		Structure: model.Structure{Layers: []model.Layer{{Slug: "language", Name: "Language", Parts: []model.Part{{Slug: "go", Name: "Go",
			Concerns: []model.Concern{{Slug: "errors", Name: "Errors"}}}}}}, Kinds: []model.ProgramKind{{Slug: "cli", Name: "CLI"}}},
		Sources: []model.Source{{Slug: "guide", Kind: "guide", Title: "A guide", Locator: "https://example.com/guide"}},
		Rules: []model.Rule{{ID: "go.errors.1", Statement: "Wrap an error.", Strength: model.Must, Status: model.Active, Origin: model.Authored, ReviewBy: "2027-03-01",
			Scope:      &model.RuleScope{Paths: []string{"**/*.go"}},
			Exemptions: []model.Exemption{{Kinds: []string{"cli"}, Reason: "It has one caller."}},
			Sources:    []model.Citation{{Ref: "guide", Backs: model.BacksStatement}},
			Bindings:   []model.Binding{{Tool: "golangci-lint", Target: model.TargetConfig, Key: "wrapcheck", Value: true, Severity: model.SeverityError, Rung: 1, RunPoint: model.RunPush}}}},
	}
	dir := testenv.TempDir(t)
	for name, text := range porttest.BookFiles(book) {
		writeIn(t, dir, name, text)
	}
	w := testWorld(t, nil, config.Config{})
	w.Store = hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	root, err := w.Tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := coreapi.LoadBook(t.Context(), w, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Book.Rules) != 1 {
		t.Fatalf("the rules = %+v, findings %+v", got.Book.Rules, got.Findings)
	}
	r := got.Book.Rules[0]
	if r.Statement != "Wrap an error." || len(r.Bindings) != 1 || r.Bindings[0].Key != "wrapcheck" || r.Scope == nil || len(r.Exemptions) != 1 {
		t.Errorf("the rule = %+v", r)
	}
	if len(got.Findings) != 0 {
		t.Errorf("findings = %+v", got.Findings)
	}
}

// A rulebook of a newer format is not ready before a row is read: the store's
// tables do not describe it.
func TestANewerRulebookKeptAsTablesIsNotReady(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	for name, text := range porttest.BookFiles(model.Book{Identity: model.RulebookIdentity{Name: "newer", Version: "1.0.0"}}) {
		writeIn(t, dir, name, strings.Replace(text, `"contract":3`, `"contract":4`, 1))
	}
	w := testWorld(t, nil, config.Config{})
	w.Store = hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	root, err := w.Tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, err = coreapi.LoadBook(t.Context(), w, root)
	if !errors.Is(err, coreapi.ErrNotReady) {
		t.Fatalf("err = %v; want ErrNotReady", err)
	}
	for _, want := range []string{"rulebook.json", "format 4", "format 3"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not name %q", err, want)
		}
	}
}

// A fault in a table is one finding that names the file and the line. It is the
// store that finds it, so the real one is asked.
func TestLoadBookListsFindingsWithFileAndLine(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	book := model.Book{Identity: model.RulebookIdentity{Name: "faulty", Version: "1.0.0", Licences: model.Licences{Rules: "MIT"}, Owners: []string{"alex"},
		Governance: model.Governance{Contribution: model.ContributionOpen, TrialReleases: 1, ReviewDays: 30}}}
	for name, text := range porttest.BookFiles(book) {
		writeIn(t, dir, name, text)
	}
	writeIn(t, dir, "tags.jsonl", `{"tag_id":"a","dimension_id":"none","description":"a"}`+"\n")
	w := testWorld(t, nil, config.Config{})
	w.Store = hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	root, err := w.Tree.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := coreapi.LoadBook(t.Context(), w, root)
	if err != nil || len(r.Findings) != 1 || r.Findings[0].Entity != "tags.jsonl:1" {
		t.Fatalf("LoadBook = %+v, %v", r.Findings, err)
	}
}
