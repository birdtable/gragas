package format

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// tablesOf is the rows the store would answer for book's rules, one entry per
// query LoadTables asks: what the tables hold of the YAML loader's book, with
// standing and tag rows the test gives, since the YAML has neither.
func tablesOf(book model.Book, standing string, tags map[model.RuleID][]model.RuleTag) map[string]model.StoreRows {
	book.Rules = slices.Clone(book.Rules)
	for i := range book.Rules {
		book.Rules[i].Standing, book.Rules[i].Tags = standing, tags[book.Rules[i].ID]
	}
	rows := porttest.BookRows(LoadQueries(), book)
	maps.Copy(rows, identityRows())
	maps.Copy(rows, entityRows())
	maps.Copy(rows, vocabularyRows())
	return rows
}

// oneTable is one zero table of the type store loads. The tables are the
// contract context's, which format does not name (arch.ports.6), and the fake
// records them without reading them; the caller in the operations hands
// contract.Tables().
func oneTable[T any](_ interface {
	Load(context.Context, []T, []port.TableCheck, []port.Definition, []model.StoreFile) (port.Rulebook, error)
}) []T {
	return make([]T, 1)
}

// loadTables loads files from a fresh world whose store answers rows.
func loadTables(t *testing.T, files map[string]string, rows map[string]model.StoreRows) (model.Book, *porttest.World, error) {
	t.Helper()
	return loadTablesWithin(t, files, nil, rows, roomyTotal)
}

// roomyTotal is a byte cap no test but the cap's own comes near: room for
// many files of MaxTableFile.
const roomyTotal = 64 * MaxTableFile

// loadTablesWithin is loadTables with links among the files, each path to
// its target, and the byte cap the caller passes.
func loadTablesWithin(t *testing.T, files, links map[string]string, rows map[string]model.StoreRows, maxBytes int64) (model.Book, *porttest.World, error) {
	t.Helper()
	got, w, err := loadedTables(t, files, links, rows, maxBytes)
	return got.Book, w, err
}

// loadedTables is loadTablesWithin with all the load answers.
func loadedTables(t *testing.T, files, links map[string]string, rows map[string]model.StoreRows, maxBytes int64) (Loaded, *porttest.World, error) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedStore(porttest.StoreSeed{Selects: rows})
	root := w.Seed("book", files)
	for p, target := range links {
		w.Link(root, p, target)
	}
	w.SeedSchemas(rulemapSchema)
	p := w.Ports()
	load := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return p.Store.Load(ctx, oneTable(p.Store), []port.TableCheck{{Name: "a check", Query: "SELECT 1"}}, nil, files)
	}
	got, err := LoadTables(context.Background(), p.Tree, root, "", TableStore{Load: load, Value: decodeJSON, Schema: p.Schema}, maxBytes)
	return got, w, err
}

// decodeJSON stands for the caller's decoder.
func decodeJSON(text string) (any, error) {
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	var v any
	err := d.Decode(&v)
	return wholeNumbers(v), err
}

func wholeNumbers(v any) any {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n
		}
		f, err := x.Float64()
		if err != nil {
			return x.String()
		}
		return f
	case []any:
		for i := range x {
			x[i] = wholeNumbers(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = wholeNumbers(x[k])
		}
	}
	return v
}

// targetOf is the YAML loader's rule as the target holds it. Each change is
// a difference the target makes, not a loss:
//   - Scope and Exemptions: the target names scopes by id (rule_scopes,
//     exemptions.scope_id), which the link context's views read; no rule holds
//     paths, parts or kinds.
//   - Aliases: in id order.
//   - Owner: the target has no table or column for it.
//   - Relations: kept by kind, each kind in id order, and none when empty.
//   - Tags and Standing: the store's rows; the YAML has neither.
func targetOf(r model.Rule, standing string, tags []model.RuleTag) model.Rule {
	r.Aliases, r.Owner = slices.Sorted(slices.Values(r.Aliases)), ""
	if rel := r.Relations; rel != nil {
		c := model.Relations{Relates: slices.Sorted(slices.Values(rel.Relates)), Conflicts: slices.Sorted(slices.Values(rel.Conflicts)),
			Depends: slices.Sorted(slices.Values(rel.Depends)), Covers: slices.Sorted(slices.Values(rel.Covers))}
		r.Relations = &c
		if len(c.Relates)+len(c.Conflicts)+len(c.Depends)+len(c.Covers) == 0 {
			r.Relations = nil
		}
	}
	r.Tags, r.Standing = tags, standing
	return r
}

// TestLoadTablesReadsTheRowsOfTheOldFixturesRules: the rows the tables hold
// of the rules of fixture/base load to those rules, but for the differences
// targetOf lists. What else the book holds is held by the tests of the
// identity and of the entities. The store's answers are rows tablesOf builds
// from the fixture's book, seeded in the fake Store, so this holds how the
// loader reads the rows, not how a store makes them.
func TestLoadTablesReadsTheRowsOfTheOldFixturesRules(t *testing.T) {
	t.Parallel()
	book := fixtureBooks(t)[0]
	if len(book.Rules) < 10 {
		t.Fatalf("fixture/base has %d rules: the fixture this compares moved", len(book.Rules))
	}
	first := book.Rules[0].ID
	// An exemption by paths, which a tag holds in the tables.
	book.Rules[0].Exemptions = []model.Exemption{{Paths: []string{"gen/**"}, Kinds: []string{}, Reason: "generated"}}
	tags := map[model.RuleID][]model.RuleTag{first: {{Tag: "go", Dimension: "language"}, {Tag: "cli", Dimension: "kind"}}}
	got, _, err := loadTables(t, map[string]string{"places.jsonl": "{}\n"}, tablesOf(book, "in force", tags))
	if err != nil {
		t.Fatal(err)
	}
	want := slices.SortedFunc(slices.Values(book.Rules), func(a, b model.Rule) int { return strings.Compare(string(a.ID), string(b.ID)) })
	for i := range want {
		want[i] = targetOf(want[i], "in force", tags[want[i].ID])
	}
	if len(got.Rules) != len(want) {
		t.Fatalf("%d rules, want %d", len(got.Rules), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(got.Rules[i], want[i]) {
			t.Errorf("rule %d:\n got %#v %#v %#v\nwant %#v %#v %#v", i, got.Rules[i], got.Rules[i].Scope, got.Rules[i].Exemptions, want[i], want[i].Scope, want[i].Exemptions)
		}
	}
	if !reflect.DeepEqual(got, model.Book{Identity: got.Identity, Rules: got.Rules, Terms: got.Terms, Sources: got.Sources, Decisions: got.Decisions, Vocabulary: got.Vocabulary, Structure: got.Structure, ToolParts: got.ToolParts, Signs: got.Signs}) {
		t.Errorf("the book holds more than its identity, rules, terms, sources and decisions: %+v", got)
	}
}

// TestLoadTablesHandsTheTableFilesOnceInNameOrder: each .jsonl file at the
// folder's top is read once and handed to the store in name order, so a file
// no table names reaches the store, which refuses it. The history, the files
// of a folder below and other files are not tables.
// Risk: a rulebook is refused for the files it keeps beside its tables, or a
// misspelt table file is never read.
func TestLoadTablesHandsTheTableFilesOnceInNameOrder(t *testing.T) {
	t.Parallel()
	files := map[string]string{"tags.jsonl": "t\n", "sources.jsonl": "a\n", "history.jsonl": "h\n", "docs/README.md": "r\n", "go/errors.jsonl": "e\n"}
	_, w, err := loadTables(t, files, tablesOf(model.Book{}, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	loads := w.StoreLoaded()
	if len(loads) != 1 {
		t.Fatalf("%d loads, want 1", len(loads))
	}
	var names []string
	for _, f := range loads[0].Files {
		names = append(names, f.Name)
		if string(f.Data) != files[f.Name] {
			t.Errorf("%s was handed as %q, want %q", f.Name, f.Data, files[f.Name])
		}
	}
	if want := []string{"sources.jsonl", "tags.jsonl"}; !slices.Equal(names, want) {
		t.Errorf("files handed %v, want each once in name order %v", names, want)
	}
}

// TestARulesTagsAreTheStoresAndNeverItsId: a rule's tags are its tag rows and
// nothing else. A rule whose id reads like a part and a concern has none when
// the store gives none, no rule holds a scope, and no field of the book or of
// a rule is named for a layer, a part or a concern.
func TestARulesTagsAreTheStoresAndNeverItsId(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Statement: "a"}, {ID: "web.forms.2", Statement: "b"}}}
	tags := map[model.RuleID][]model.RuleTag{"go.errors.1": {{Tag: "cli", Dimension: "kind"}}}
	got, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, tablesOf(book, "draft", tags))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Rules[0].Tags, tags["go.errors.1"]) || got.Rules[1].Tags != nil {
		t.Errorf("tags %v and %v, want only the store's rows %v and none", got.Rules[0].Tags, got.Rules[1].Tags, tags["go.errors.1"])
	}
	for _, r := range got.Rules {
		if r.Scope != nil || r.Exemptions != nil || r.Standing != "draft" {
			t.Errorf("rule %s: scope %v, standing %q; want no scope and the view's standing", r.ID, r.Scope, r.Standing)
		}
	}
	for _, typ := range []reflect.Type{reflect.TypeFor[model.Book](), reflect.TypeFor[model.Rule]()} {
		for f := range typ.Fields() {
			if n := strings.ToLower(f.Name); strings.HasPrefix(n, "layer") || strings.HasPrefix(n, "part") || strings.HasPrefix(n, "concern") {
				t.Errorf("%s has the field %s", typ.Name(), f.Name)
			}
		}
	}
}

// TestLoadTablesReadsARulesOldIDs: a rule read from the tables has each id it
// had before, and a row of rule_aliases for no rule is refused.
// Risk: a release is read without them, and every line that names one is lost.
func TestLoadTablesReadsARulesOldIDs(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "a.b.2", Statement: "b", Aliases: []model.RuleID{"c.d.1", "a.b.1"}}}}
	got, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, tablesOf(book, "in force", nil))
	if err != nil {
		t.Fatal(err)
	}
	if want := []model.RuleID{"a.b.1", "c.d.1"}; len(got.Rules) != 1 || !slices.Equal(got.Rules[0].Aliases, want) {
		t.Fatalf("rules %+v, want a.b.2 with the old ids %v", got.Rules, want)
	}
}

// TestBadTablesAreRefused: an answer that does not make a book is refused,
// naming why, and nothing is loaded.
func TestBadTablesAreRefused(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "a.b.1", Statement: "a"}, {ID: "a.b.2", Statement: "b"}}}
	edit := func(f func(map[string]model.StoreRows)) map[string]model.StoreRows {
		rows := tablesOf(book, "in force", nil)
		f(rows)
		return rows
	}
	push := func(rows map[string]model.StoreRows, q string, cells ...any) {
		r := rows[q]
		r.Rows = append(slices.Clone(r.Rows), cells)
		rows[q] = r
	}
	for _, c := range []struct {
		name string
		rows map[string]model.StoreRows
		says string
	}{
		{"a scope with no tag", edit(func(m map[string]model.StoreRows) { push(m, scopesQuery, "a.b.1", "s", nil, nil, nil) }), `the scope "s" has no tag`},
		{"a scope that excludes a tag", edit(func(m map[string]model.StoreRows) { push(m, scopesQuery, "a.b.1", "s", "cli", "kind", "true") }), `excludes the tag "cli"`},
		{"a scope tag matched by a dependency", edit(func(m map[string]model.StoreRows) {
			push(m, matchersQuery, "web", "path", "web/**")
			push(m, matchersQuery, "web", "dependency", nil)
			push(m, scopesQuery, "a.b.1", "s", "web", "kind", "false")
		}), `the rule "a.b.1": the tag "web" of the scope "s" has a matcher that is no path, beside its paths`},
		{"a rule with two scopes", edit(func(m map[string]model.StoreRows) {
			push(m, scopesQuery, "a.b.1", "s", "cli", "kind", "false")
			push(m, scopesQuery, "a.b.1", "u", "cli", "kind", "false")
		}), `the scopes "s" and "u"`},
		{"an exemption of a part", edit(func(m map[string]model.StoreRows) {
			push(m, exemptionsQuery, "a.b.1", "s", "why", "arch", "part", "false")
		}), `names the part "arch"`},
		{"a tag of a rule the rules table lacks", edit(func(m map[string]model.StoreRows) { push(m, tagsQuery, "x.y.9", "go", "language") }), `rule_tags has a row for the rule "x.y.9"`},
		{"a rule with no standing", edit(func(m map[string]model.StoreRows) { r := m[standingQuery]; r.Rows = r.Rows[:1]; m[standingQuery] = r }), `gives the rule "a.b.2" no standing`},
		{"a rule with two standings", edit(func(m map[string]model.StoreRows) { push(m, standingQuery, "a.b.1", "draft") }), `"a.b.1" a second standing`},
		{"an empty standing", edit(func(m map[string]model.StoreRows) { m[standingQuery].Rows[0][1] = nil }), `"a.b.1" a second standing or none`},
		{"a backs of the old format", edit(func(m map[string]model.StoreRows) { push(m, sourcesQuery, "a.b.1", "house-call", "rule", nil, nil) }), `backing "rule", which is neither [statement check]`},
		{"a backs of no kind", edit(func(m map[string]model.StoreRows) {
			push(m, sourcesQuery, "a.b.1", "house-call", "threshold", nil, nil)
		}), `backing "threshold"`},
		{"a relation of no kind", edit(func(m map[string]model.StoreRows) { push(m, relationsQuery, "a.b.1", "a.b.2", "likes") }), `by "likes"`},
		{"a cell that is not text", edit(func(m map[string]model.StoreRows) { m[rulesQuery].Rows[0][1] = int64(7) }), "has int64 in statement"},
		{"columns in another order", edit(func(m map[string]model.StoreRows) {
			r := m[standingQuery]
			r.Columns = []string{"standing", "rule_id"}
			m[standingQuery] = r
		}), "rule_standing answered the columns"},
		{"a pair number that is no number", edit(func(m map[string]model.StoreRows) { push(m, pairsQuery, "a.b.1", "one", "go") }), `example_pairs has "one" in number`},
		{"a binding of a rule the rules table lacks", edit(func(m map[string]model.StoreRows) {
			push(m, bindingsQuery, porttest.BindingCells("x.y.9", model.Binding{})...)
		}), `bindings has a row for the rule "x.y.9"`},
		{"options that are no mapping", edit(func(m map[string]model.StoreRows) {
			cells := porttest.BindingCells("a.b.1", model.Binding{})
			cells[5] = "[1]"
			push(m, bindingsQuery, cells...)
		}), "options that are no mapping"},
		{"a value that is not JSON", edit(func(m map[string]model.StoreRows) {
			cells := porttest.BindingCells("a.b.1", model.Binding{})
			cells[4] = "{"
			push(m, bindingsQuery, cells...)
		}), "which is not JSON"},
		{"a rule twice", edit(func(m map[string]model.StoreRows) {
			push(m, rulesQuery, "a.b.1", "c", "must", "active", "authored", nil, nil, nil, nil, nil)
		}), `the rule "a.b.1" twice`},
		{"reasoning twice", edit(func(m map[string]model.StoreRows) {
			push(m, reasoningQuery, "a.b.1", nil, nil)
			push(m, reasoningQuery, "a.b.1", nil, nil)
		}), `rule_reasoning holds the rule "a.b.1" twice`},
		{"a pro that is not text", edit(func(m map[string]model.StoreRows) {
			push(m, reasoningQuery, "a.b.1", nil, nil)
			push(m, prosQuery, "a.b.1", int64(1), int64(7))
		}), "pros row 1 is string, int64, int64"},
		{"a con of a rule with no reasoning", edit(func(m map[string]model.StoreRows) { push(m, consQuery, "a.b.2", int64(1), "c") }), `gives the rule "a.b.2" a con but no row`},
	} {
		_, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, c.rows)
		if !errors.Is(err, ErrBadTables) || !strings.Contains(fmt.Sprint(err), c.says) {
			t.Errorf("%s: %v, want ErrBadTables saying %q", c.name, err, c.says)
		}
	}
}

// TestATableFileIsReadAtItsCapAndRefusedOneOver holds the most bytes one file
// of the tables holds.
// boundary: MaxTableFile
// Risk: a file of any size read whole into memory before the store sees it.
func TestATableFileIsReadAtItsCapAndRefusedOneOver(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		size int
		ok   bool
	}{{"at the cap", MaxTableFile, true}, {"one over", MaxTableFile + 1, false}} {
		_, w, err := loadTables(t, map[string]string{"tags.jsonl": strings.Repeat("x", c.size)}, tablesOf(model.Book{}, "", nil))
		if (err == nil) != c.ok || (c.ok && len(w.StoreLoaded()) != 1) || (!c.ok && len(w.StoreLoaded()) != 0) {
			t.Errorf("%s: %v, %d loads; want loaded %v", c.name, err, len(w.StoreLoaded()), c.ok)
		}
	}
}

// TestTheTablesAreListedInAtMostTheirFileCap holds the most files the tables
// are listed in: at the cap every file's lines are handed to the store, and
// one over is refused before a file is read.
// boundary: MaxTableFiles
// Risk: a root of any number of files read into memory before the store sees
// one.
func TestTheTablesAreListedInAtMostTheirFileCap(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		count int
		ok    bool
	}{{"at the cap", MaxTableFiles, true}, {"one over", MaxTableFiles + 1, false}} {
		files := make(map[string]string, c.count)
		for i := range c.count {
			// a line that reads as JSON: the loader reads each for what it replaces
			files[fmt.Sprintf("lang/go/rules/%05d.jsonl", i)] = "0"
		}
		_, w, err := loadTables(t, files, tablesOf(model.Book{}, "", nil))
		loads := w.StoreLoaded()
		switch {
		case c.ok && (err != nil || len(loads) != 1 || len(loads[0].Files) != 1 || len(loads[0].Files[0].Data) != 2*c.count):
			t.Errorf("%s: %v, %d loads; want every one of %d files loaded once", c.name, err, len(loads), c.count)
		case !c.ok && (err == nil || !strings.Contains(err.Error(), fmt.Sprintf("in %d files, over the %d", c.count, MaxTableFiles)) || len(loads) != 0):
			t.Errorf("%s: %v, %d loads; want the count refused and nothing loaded", c.name, err, len(loads))
		}
	}
}

// TestTheTablesHoldAtMostTheByteCapTheyAreGiven holds the bytes the tables'
// files hold together to the cap the caller passes: files that come to it
// are all handed to the store, one byte more in another file is refused as
// over the cap, and so is a cap below zero. A file the Tree will not read,
// below the cap, is refused as a read, never as the cap.
// Risk: many files each under MaxTableFile that together are read into memory
// without end, or a cap the loader takes from anywhere but its caller.
func TestTheTablesHoldAtMostTheByteCapTheyAreGiven(t *testing.T) {
	t.Parallel()
	const most = 10
	atCap := map[string]string{"decisions.jsonl": "xxxx", "dimensions.jsonl": "xxxxxx"}
	over := maps.Clone(atCap)
	over["scopes.jsonl"] = "x"
	for _, c := range []struct {
		name     string
		files    map[string]string
		links    map[string]string
		maxBytes int64
		refusal  string
	}{
		{"at the cap", atCap, nil, most, ""},
		{"one over", over, nil, most, fmt.Sprintf("scopes.jsonl is 1 bytes, over the 0 left of the %d the tables hold in all, and was not read", most)},
		{"a read error below the cap", over, map[string]string{"scopes.jsonl": "decisions.jsonl"}, 100, "reading the rulebook's table file scopes.jsonl: "},
		{"a cap below zero", atCap, nil, -1, "a byte cap of -1, which is below zero"},
	} {
		_, w, err := loadTablesWithin(t, c.files, c.links, tablesOf(model.Book{}, "", nil), c.maxBytes)
		loads := w.StoreLoaded()
		switch {
		case c.refusal == "" && (err != nil || len(loads) != 1 || len(loads[0].Files) != len(c.files)):
			t.Errorf("%s: %v, %d loads; want all %d files loaded once", c.name, err, len(loads), len(c.files))
		case c.refusal != "" && (err == nil || !strings.Contains(err.Error(), c.refusal) || len(loads) != 0):
			t.Errorf("%s: %v, %d loads; want refused saying %q and nothing loaded", c.name, err, len(loads), c.refusal)
		case c.links != nil && strings.Contains(err.Error(), "the tables hold in all"):
			t.Errorf("%s: %v; want a read error, not the byte cap", c.name, err)
		}
	}
}

// shrunk is a Tree whose listing gives one file a size below its real
// length, as a file that grew after it was listed.
type shrunk struct {
	port.Tree
	path string
	size int64
}

func (s shrunk) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	entries, err := s.Tree.List(root, dir, scope)
	for i := range entries {
		if entries[i].Path == s.path {
			entries[i].Size = s.size
		}
	}
	return entries, err
}

// TestAFileThatGrewPastItsListingIsRefusedByTheRead: the byte cap is judged
// first from the listed sizes, but the read itself is bounded by what is left
// of it, so a file longer than its listing says is refused in the Tree's words
// and never held.
// Risk: a file that grew between the listing and the read is read past the
// total the caller passed.
func TestAFileThatGrewPastItsListingIsRefusedByTheRead(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedStore(porttest.StoreSeed{Selects: tablesOf(model.Book{}, "", nil)})
	root := w.Seed("book", map[string]string{"decisions.jsonl": "xxxx", "scopes.jsonl": "xxxxxx"})
	p := w.Ports()
	load := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return p.Store.Load(ctx, oneTable(p.Store), []port.TableCheck{{Name: "a check", Query: "SELECT 1"}}, nil, files)
	}
	_, err := LoadTables(context.Background(), shrunk{Tree: p.Tree, path: "scopes.jsonl", size: 1}, root, "", TableStore{Load: load, Value: decodeJSON}, 8)
	const want = "reading the rulebook's table file scopes.jsonl: read scopes.jsonl: it is over the 4 bytes allowed"
	if err == nil || !strings.Contains(err.Error(), want) || len(w.StoreLoaded()) != 0 {
		t.Errorf("%v, %d loads; want refused saying %q and nothing loaded", err, len(w.StoreLoaded()), want)
	}
}

// identityRows is the rows the identity's tables hold for one rulebook that
// is built on one, which is built on another, and was tested.
func identityRows() map[string]model.StoreRows {
	return map[string]model.StoreRows{
		rulebookQuery: {Columns: slices.Concat(rulebookColumns()), Rows: [][]any{{
			"base", "base", "1.2.0", "de-CH", "0.9.0", "https://docs.example", nil, "house-style", "open", "tested", "CC-BY-4.0", "Apache-2.0", "MIT",
			int64(40), int64(0), int64(2), int64(180), int64(8192), true, false, nil, nil}}},
		ownersQuery:      {Columns: []string{"owner_id", "checker_publishers"}, Rows: [][]any{{"ann", true}, {"bo", false}}},
		baseQuery:        {Columns: []string{"other_rulebook", "version", "source", "fingerprint"}, Rows: [][]any{{"root", "2.0.0", "dir:../root", "sha256:aa"}}},
		publishersQuery:  {Columns: []string{"publisher"}, Rows: [][]any{{"@oak"}}},
		basesQuery:       {Columns: []string{"other_rulebook", "version", "fingerprint"}, Rows: [][]any{{"web", "1.0.0", "sha256:bb"}}},
		baseLocksQuery:   {Columns: []string{"other_rulebook", "entry"}, Rows: [][]any{{"web", "web.a.1"}}},
		baseRequireQuery: {Columns: []string{"other_rulebook", "field"}, Rows: [][]any{{"web", "owner"}}},
		baseRulesQuery:   {Columns: []string{"other_rulebook", "rule_id"}, Rows: [][]any{{"web", "web.a.1"}, {"web", "web.a.2"}}},
		baseAllowsQuery: {Columns: []string{"other_rulebook", "rule_id", "project", "reason", "until_day", "owner", "approved_by", "review_by"},
			Rows: [][]any{{"web", "web.a.1", "billing", "r", "2027-03-01", "o", nil, nil}}},
		testedToolsQuery:    {Columns: []string{"tool_id", "version"}, Rows: [][]any{{"lint", "1.0.0"}}},
		testedPluginsQuery:  {Columns: []string{"name", "version"}, Rows: [][]any{{"go", "0.2.0"}}},
		testedAdaptersQuery: {Columns: []string{"name", "version"}, Rows: [][]any{{"lint-adapter", "2.0.0"}}},
		handPresetToolQuery: {Columns: []string{"tool_id"}, Rows: [][]any{{"style"}}},
		toolPartsQuery:      {Columns: []string{"tool_id", "part"}, Rows: [][]any{{"style", "go"}, {"style", "ts"}}},
		signsQuery:          {Columns: []string{"dimension_id", "tag_id", "pattern", "name"}, Rows: [][]any{{"kind", "kind.cli", "**/main.go", ""}, {"part", "go", "**/go.mod", ""}, {"part", "web", "", "react"}}},
		checkersQuery:       {Columns: []string{"name", "tool", "publisher", "from_rulebook", "licence", "digest"}, Rows: [][]any{{"no-loops", "lint", "@oak", nil, "MIT", nil}, {"short-names", "lint", "elm", "base", "MIT", "sha256:cc"}}},
	}
}

// TestLoadTablesReadsWhoTheRulebookIs: the identity is what its tables hold,
// with no committed list, which no table has.
func TestLoadTablesReadsWhoTheRulebookIs(t *testing.T) {
	t.Parallel()
	got, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, tablesOf(model.Book{}, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	want := model.RulebookIdentity{
		Format: model.FormatVersion, Name: "base", Version: "1.2.0", Kind: "base", Language: "de-CH", DocsURL: "https://docs.example",
		DocsProfile: "house-style",
		Licences:    model.Licences{Rules: "CC-BY-4.0", CheckerCode: "Apache-2.0", Presets: "MIT"},
		Owners:      []string{"ann", "bo"},
		Base:        &model.Base{Name: "root", Version: "2.0.0", Source: "dir:../root", Fingerprint: "sha256:aa", Publishers: []string{"@oak"}},
		Bases: []model.Base{{Name: "web", Version: "1.0.0", Fingerprint: "sha256:bb",
			Lock: []string{"web.a.1"}, Require: []string{"owner"}, RequireRules: []string{"web.a.1", "web.a.2"},
			Allow: []model.Allow{{Rule: "web.a.1", Project: "billing", Reason: "r", Until: "2027-03-01", Owner: "o"}}}},
		Governance: model.Governance{Contribution: "open", CheckerPublishers: []string{"ann"}, CheckerProof: "tested",
			CheckerSecondReviewer: true, TrialReleases: 2, ReviewDays: 180},
		Tested: &model.Tested{MinEngine: "0.9.0", Tools: []model.Version{{Name: "lint", Version: "1.0.0"}},
			Plugins:  []model.Version{{Name: "go", Version: "0.2.0"}},
			Adapters: []model.Version{{Name: "lint-adapter", Version: "2.0.0"}}},
		Budgets:            &model.Budgets{StatementWords: 40},
		Settings:           &model.AuthoredSettings{AgentsMaxFileBytes: 8192},
		HandWrittenPresets: []string{"style"},
	}
	if !reflect.DeepEqual(got.Identity, want) {
		t.Errorf("identity:\n got %+v\nwant %+v", got.Identity, want)
	}
	if parts := map[string][]string{"style": {"go", "ts"}}; !reflect.DeepEqual(got.ToolParts, parts) {
		t.Errorf("the tools' parts are %v, want %v", got.ToolParts, parts)
	}
	signs := []model.Sign{{Dimension: "kind", Tag: "cli", Pattern: "**/main.go"}, {Dimension: "part", Tag: "go", Pattern: "**/go.mod"}, {Dimension: "part", Tag: "web", Dependency: "react"}}
	if !slices.Equal(got.Signs, signs) {
		t.Errorf("the tags' signs are %v, want %v", got.Signs, signs)
	}
}

// TestARulebookTableThatSaysItsPresetsAreNotInTheTreeIsReadSo: a false cell in
// presets_in_tree is read as said. Risk: it is taken for a cell left out, and the
// tree is held to presets the rulebook does not keep.
func TestARulebookTableThatSaysItsPresetsAreNotInTheTreeIsReadSo(t *testing.T) {
	t.Parallel()
	rows := tablesOf(model.Book{}, "", nil)
	rows[rulebookQuery].Rows[0][slices.Index(rows[rulebookQuery].Columns, "presets_in_tree")] = false
	got, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, rows)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Identity.NoGeneratedPresets() {
		t.Error("presets_in_tree false was read as presets in the tree")
	}
}

// TestARulebookTableThatSaysItIsPrivateIsReadSo: the private column is read as
// said, and a cell left out is a public rulebook. Risk: a private rulebook in
// tables is read as public and its texts are built.
func TestARulebookTableThatSaysItIsPrivateIsReadSo(t *testing.T) {
	t.Parallel()
	for cell, want := range map[any]bool{true: true, false: false, nil: false} {
		rows := tablesOf(model.Book{}, "", nil)
		rows[rulebookQuery].Rows[0][slices.Index(rows[rulebookQuery].Columns, "private")] = cell
		got, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, rows)
		if err != nil {
			t.Fatal(err)
		}
		if got.Identity.Private != want {
			t.Errorf("the cell %v was read as private %t", cell, got.Identity.Private)
		}
	}
}

// TestAnAddressWithAPortIsReadFromTheTables: a base whose address has a port,
// after a name or an IPv6 address, is read as it is. Risk: a colon alone is read
// as a login's.
func TestAnAddressWithAPortIsReadFromTheTables(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"https://host.example:443/r", "https://[::1]:8443/r"} {
		rows := tablesOf(model.Book{}, "", nil)
		rows[baseQuery].Rows[0][2] = address
		got, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, rows)
		if err != nil || got.Identity.Base == nil || got.Identity.Base.Source != address {
			t.Errorf("a base at %q is read as %+v, %v, want it as it is", address, got.Identity, err)
		}
	}
}

// TestAnIdentityThatDoesNotReadIsRefused: tables that do not say who the
// rulebook is are refused, naming why.
func TestAnIdentityThatDoesNotReadIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, query string
		edit        func(model.StoreRows) model.StoreRows
		says        string
	}{
		{"no rulebook row", rulebookQuery, func(r model.StoreRows) model.StoreRows { r.Rows = nil; return r }, "rulebook has 0 rows"},
		{"two rulebook rows", rulebookQuery, func(r model.StoreRows) model.StoreRows { r.Rows = append(r.Rows, r.Rows[0]); return r }, "rulebook has 2 rows"},
		{"no name", rulebookQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][1] = nil; return r }, "has <nil> in name"},
		{"no language", rulebookQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][3] = ""; return r }, `language ""`},
		{"a language that is no tag", rulebookQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][3] = "English"; return r }, `language "English"`},
		{"a base's address with a password in it", baseQuery, func(r model.StoreRows) model.StoreRows {
			r.Rows[0][2] = "https://someone:kumquat@host.example/r"
			return r
		}, "rulebook_base row 1: source holds "},
		{"a base's address with a password and a slash in it", baseQuery, func(r model.StoreRows) model.StoreRows {
			r.Rows[0][2] = "https://someone:kumquat/x@host.example/r"
			return r
		}, "rulebook_base row 1: source holds "},
		{"a base named by such an address", baseQuery, func(r model.StoreRows) model.StoreRows {
			r.Rows[0][0] = "https://someone:kumquat@host.example/r"
			return r
		}, "rulebook_base row 1: other_rulebook holds "},
		{"a base named by an address of a login", baseQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = "kumquat@host.example:org/r"; return r }, "rulebook_base row 1: other_rulebook holds "},
		{"a base's address with two slashes first", baseQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][2] = "//someone:kumquat/r"; return r }, "rulebook_base row 1: source holds "},
		{"a base named by an address with two slashes first", baseQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = "//someone:kumquat/r"; return r }, "rulebook_base row 1: other_rulebook holds "},
		{"a base's address with a colon and no port", baseQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][2] = "https://someone:kumquat/r"; return r }, "rulebook_base row 1: source holds "},
		{"a base named by an address with a colon and no port", baseQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = "https://bob:kumquat"; return r }, "rulebook_base row 1: other_rulebook holds "},
		{"a base beneath named by an address with a password in it", basesQuery, func(r model.StoreRows) model.StoreRows {
			r.Rows[0][0] = "https://someone:kumquat@host.example/r"
			return r
		}, "rulebook_bases row 1: other_rulebook holds "},
		{"an owner who is no text", ownersQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = int64(1); return r }, "rulebook_owners row 1"},
	} {
		rows := tablesOf(model.Book{}, "", nil)
		rows[c.query] = c.edit(rows[c.query])
		_, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, rows)
		if !errors.Is(err, ErrBadTables) || !strings.Contains(fmt.Sprint(err), c.says) || strings.Contains(fmt.Sprint(err), "kumquat") {
			t.Errorf("%s: %v, want ErrBadTables saying %q and no address", c.name, err, c.says)
		}
	}
}

// entityRows is the rows the tables hold of one term, one source and two
// decisions, one of them with lists.
func entityRows() map[string]model.StoreRows {
	return map[string]model.StoreRows{
		termsQuery: {Columns: []string{"term_id", "definition", "literal", "status"}, Rows: [][]any{{"port", "a seam", nil, "active"}}},
		citedQuery: {Columns: []string{"source_id", "kind", "title", "locator", "attribution", "verified"}, Rows: [][]any{{"rfc-1", "standard", "RFC 1", "rfc:1", nil, "2026-01-02"}}},
		decisionsQuery: {Columns: []string{"decision_id", "title", "text", "who", "decided_on", "supersedes", "superseded_by"}, Rows: [][]any{
			{"new", "New", "why", "ann", "2026-02-01", "old", nil}, {"old", "Old", "was", "bo", "2026-01-01", nil, "new"}}},
		decisionListsQuery: {Columns: []string{"decision_id", "list", "n", "item"}, Rows: [][]any{
			{"new", "bindings", int64(1), "a.b.1 lint max"}, {"new", "rejected", int64(1), "x"}, {"new", "rejected", int64(2), "y"},
			{"new", "rules", int64(1), "a.b.1"}, {"new", "sources", int64(1), "rfc-1"}}},
	}
}

// TestLoadTablesReadsTheTermsSourcesAndDecisions: each is what its table
// holds, a decision's lists in their order and no cites where it cites nothing.
func TestLoadTablesReadsTheTermsSourcesAndDecisions(t *testing.T) {
	t.Parallel()
	got, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, tablesOf(model.Book{}, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	want := model.Book{
		Terms:   []model.Term{{Slug: "port", Definition: "a seam", Status: "active"}},
		Sources: []model.Source{{Slug: "rfc-1", Kind: "standard", Title: "RFC 1", Locator: "rfc:1", Verified: "2026-01-02"}},
		Decisions: []model.Decision{
			{Slug: "new", Title: "New", Text: "why", Who: "ann", Date: "2026-02-01", Supersedes: "old", Rejected: []string{"x", "y"},
				Cites: &model.Cites{Sources: []string{"rfc-1"}, Rules: []model.RuleID{"a.b.1"}, Bindings: []string{"a.b.1 lint max"}}},
			{Slug: "old", Title: "Old", Text: "was", Who: "bo", Date: "2026-01-01", SupersededBy: "new"},
		},
	}
	if !reflect.DeepEqual(got.Terms, want.Terms) || !reflect.DeepEqual(got.Sources, want.Sources) || !reflect.DeepEqual(got.Decisions, want.Decisions) {
		t.Errorf("got %+v, %+v, %+v\nwant %+v, %+v, %+v", got.Terms, got.Sources, got.Decisions, want.Terms, want.Sources, want.Decisions)
	}
	for _, c := range []struct {
		name string
		cell int
		to   any
	}{{"a list of no decision", 0, "gone"}, {"a list of no name", 1, "else"}, {"an item that is no text", 3, int64(1)}} {
		rows := tablesOf(model.Book{}, "", nil)
		rows[decisionListsQuery].Rows[0][c.cell] = c.to
		if _, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, rows); !errors.Is(err, ErrBadTables) {
			t.Errorf("%s: %v, want ErrBadTables", c.name, err)
		}
	}
}

// vocabularyRows is the rows the tables hold of two dimensions, two tags of
// which one implies the other, and the dimensions of a rule's file.
func vocabularyRows() map[string]model.StoreRows {
	return map[string]model.StoreRows{
		placesQuery:     {Columns: []string{"place_id", "shape", "line", "example", "exempts", "one", "own_groups"}, Rows: [][]any{{"views", "paths", "where the views lie", nil, "true", nil, nil}}},
		dimensionsQuery: {Columns: []string{"dimension_id", "description", "when_missing"}, Rows: [][]any{{"alpha", "a", "refuse"}, {"beta", "b", "nothing"}}},
		valuesQuery:     {Columns: []string{"tag_id", "dimension_id", "description", "name"}, Rows: [][]any{{"one", "alpha", "first", "One"}, {"two", "beta", "second", nil}}},
		impliesQuery:    {Columns: []string{"tag_id", "related_tag_id"}, Rows: [][]any{{"one", "two"}}},
		ruleFileQuery:   {Columns: []string{"n", "dimension_id"}, Rows: [][]any{{int64(1), "beta"}, {int64(2), "alpha"}}},
	}
}

// TestLoadTablesReadsTheVocabulary: the dimensions, the tags with what each
// implies and the dimensions of a rule's file are the tables' rows, whatever
// the dimensions are called.
func TestLoadTablesReadsTheVocabulary(t *testing.T) {
	t.Parallel()
	got, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, tablesOf(model.Book{}, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	want := model.Vocabulary{
		Dimensions: []model.Dimension{{ID: "alpha", Description: "a", WhenMissing: "refuse"}, {ID: "beta", Description: "b", WhenMissing: "nothing"}},
		Tags: []model.VocabularyTag{{ID: "one", Dimension: "alpha", Description: "first", Name: "One", Implies: []string{"two"}},
			{ID: "two", Dimension: "beta", Description: "second"}},
		RuleFileDimensions: []string{"beta", "alpha"},
		Places:             []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Exempts: true}},
	}
	if !reflect.DeepEqual(got.Vocabulary, want) {
		t.Errorf("vocabulary:\n got %+v\nwant %+v", got.Vocabulary, want)
	}
	for _, c := range []struct {
		name, query string
		cell        int
		to          any
	}{{"a tag implying none that is there", impliesQuery, 1, "three"}, {"a file dimension that is no text", ruleFileQuery, 1, int64(1)}} {
		rows := tablesOf(model.Book{}, "", nil)
		rows[c.query].Rows[0][c.cell] = c.to
		if _, _, err := loadTables(t, map[string]string{"tags.jsonl": "{}\n"}, rows); !errors.Is(err, ErrBadTables) {
			t.Errorf("%s: %v, want ErrBadTables", c.name, err)
		}
	}
}

// TestTwoTagsWrittenTheSameAreRefused: a tag of a dimension, bare, and the
// same one behind its dimension's name are one name in a pin. Risk: a project
// declares a tag and the rulebook takes it for either of two.
func TestTwoTagsWrittenTheSameAreRefused(t *testing.T) {
	t.Parallel()
	err := oneNameATag([]model.VocabularyTag{{ID: "go", Dimension: "language"}, {ID: "go", Dimension: "part"}, {ID: "language.go", Dimension: "language"}})
	if !errors.Is(err, ErrBadTables) || !strings.Contains(err.Error(), `"go" and "language.go" are both written language:go`) {
		t.Errorf("oneNameATag = %v, want both tags named", err)
	}
	if err := oneNameATag([]model.VocabularyTag{{ID: "go", Dimension: "language"}, {ID: "go", Dimension: "part"}}); err != nil {
		t.Errorf("one id in two dimensions: %v", err)
	}
}

// TestTheStructureIsTheTagsInTheirOrder: the layers, parts, concerns and kinds
// of a tables book are its tags, in the order the vocabulary lists them, and a
// tag with no place in that shape is left out.
// Risk: a release drops a part's guide, or a command finds no part or kind by
// its name, because the book holds no structure.
func TestTheStructureIsTheTagsInTheirOrder(t *testing.T) {
	t.Parallel()
	tag := func(id, dimension string, implies ...string) model.VocabularyTag {
		return model.VocabularyTag{ID: id, Dimension: dimension, Description: "d " + id, Implies: implies}
	}
	got := structureOfTags(model.Vocabulary{Tags: []model.VocabularyTag{
		tag("web", "part", "code"), tag("go.errors", "concern", "go"), tag("go", "part", "code"), tag("go.api", "concern", "go"),
		tag("code", "layer"), {ID: "kind.cli", Dimension: "kind", Description: "d kind.cli", Name: "Command line"}, tag("lost", "part"), tag("bare", "kind"),
	}})
	want := model.Structure{Format: model.FormatVersion,
		Layers: []model.Layer{{Slug: "code", Name: "d code", Parts: []model.Part{
			{Slug: "web", Name: "d web"},
			{Slug: "go", Name: "d go", Concerns: []model.Concern{{Slug: "errors", Name: "d go.errors"}, {Slug: "api", Name: "d go.api"}}},
		}}},
		Kinds: []model.ProgramKind{{Slug: "cli", Name: "Command line", Description: "d kind.cli"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("structure:\n got %+v\nwant %+v", got, want)
	}
}

// TestLoadTablesReadsTheFolderItIsGiven: the tables of a
// folder under the root are read from it alone and named from the root.
// Risk: a file beside the folder, or in one below it, is read as a table.
func TestLoadTablesReadsTheFolderItIsGiven(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedStore(porttest.StoreSeed{Selects: tablesOf(model.Book{}, "", nil)})
	root := w.Seed("repo", map[string]string{
		"book/places.jsonl": "r\n",
		"book/tags.jsonl":   "t\n", "book/sub/terms.jsonl": "s\n", "rules.jsonl": "stray\n",
	})
	p := w.Ports()
	load := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return p.Store.Load(ctx, oneTable(p.Store), []port.TableCheck{{Name: "a check", Query: "SELECT 1"}}, nil, files)
	}
	got, err := LoadTables(context.Background(), p.Tree, root, "book", TableStore{Load: load, Value: decodeJSON}, roomyTotal)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"book/places.jsonl", "book/tags.jsonl"}; got.Dir != "book" || !slices.Equal(got.Files, want) {
		t.Errorf("folder %q, files %v, want book and %v", got.Dir, got.Files, want)
	}
}

// TestATableRulebookKeepsItsRuleMaps: rulemap/<name>.json is read beside the
// tables, and a row whose left no rule of the book has is a finding.
// Control: a row whose left is a rule of the book is none.
func TestATableRulebookKeepsItsRuleMaps(t *testing.T) {
	t.Parallel()
	rows := tablesOf(model.Book{Rules: []model.Rule{{ID: "base.a.1", Statement: "S.", Strength: model.Must, Status: model.Active}}}, "enforced", nil)
	for _, c := range []struct {
		left     string
		findings int
	}{{"base.a.1", 0}, {"base.a.9", 1}} {
		got, _, err := loadedTables(t, map[string]string{
			"places.jsonl":       "r\n",
			"rulemap/other.json": `{"format": 3, "toward": "other", "rows": [{"left": "` + c.left + `", "mark": "none", "reason": "it has none"}]}`,
		}, nil, rows, roomyTotal)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Book.RuleMaps) != 1 || got.Book.RuleMaps[0].Toward != "other" || len(got.Findings) != c.findings {
			t.Errorf("left %s: maps %v, findings %v, want one map toward other and %d findings", c.left, got.Book.RuleMaps, got.Findings, c.findings)
		}
	}
}

// TestATableRulebookReadsItsOwnersAndItsRuleMaps: one load gives a rule the
// owner its tag names and reads the rule map beside the tables, and the
// findings of both are answered.
// Risk: one of the two overwrites what the other said, and it goes unsaid.
func TestATableRulebookReadsItsOwnersAndItsRuleMaps(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{
		{ID: "base.a.1", Statement: "S.", Strength: model.Must, Status: model.Active},
		{ID: "base.a.2", Statement: "T.", Strength: model.Must, Status: model.Active},
	}}
	tags := map[model.RuleID][]model.RuleTag{
		"base.a.1": {{Tag: "owner.alex", Dimension: "owner"}},
		"base.a.2": {{Tag: "owner.alex", Dimension: "owner"}, {Tag: "owner.kim", Dimension: "owner"}},
	}
	got, _, err := loadedTables(t, map[string]string{
		"places.jsonl":       "r\n",
		"rulemap/other.json": `{"format": 3, "toward": "other", "rows": [{"left": "base.a.9", "mark": "none", "reason": "it has none"}]}`,
	}, nil, tablesOf(book, "enforced", tags), roomyTotal)
	if err != nil {
		t.Fatal(err)
	}
	if got.Book.Rules[0].Owner != "alex" || len(got.Book.RuleMaps) != 1 {
		t.Errorf("owner %q and maps %v, want alex and one map", got.Book.Rules[0].Owner, got.Book.RuleMaps)
	}
	if len(got.Findings) != 2 {
		t.Errorf("findings %v, want one for the two owner tags and one for the map's unknown rule", got.Findings)
	}
}

// findingsBeside is the findings LoadTables makes of a tables rulebook in the
// folder book, with one layer of one part, and files beside its tables.
func findingsBeside(t *testing.T, files ...string) []Finding {
	t.Helper()
	rows := tablesOf(model.Book{}, "", nil)
	rows[valuesQuery] = model.StoreRows{Columns: []string{"tag_id", "dimension_id", "description", "name"}, Rows: [][]any{{"base", "layer", "", nil}, {"arch", "part", "", nil}}}
	rows[impliesQuery] = model.StoreRows{Columns: []string{"tag_id", "related_tag_id"}, Rows: [][]any{{"arch", "base"}}}
	tree := map[string]string{"book/places.jsonl": "r\n"}
	for _, f := range files {
		tree["book/"+f] = "x\n"
	}
	w := porttest.NewWorld(t)
	w.SeedStore(porttest.StoreSeed{Selects: rows})
	root := w.Seed("repo", tree)
	p := w.Ports()
	load := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return p.Store.Load(ctx, oneTable(p.Store), []port.TableCheck{{Name: "a check", Query: "SELECT 1"}}, nil, files)
	}
	got, err := LoadTables(context.Background(), p.Tree, root, "book", TableStore{Load: load, Value: decodeJSON}, roomyTotal)
	if err != nil {
		t.Fatal(err)
	}
	return got.Findings
}

// TestAnOldFormFileBesideTheTablesIsAFinding: each file and folder the YAML
// loader read and the tables replace is named where it is still there.
// Risk: someone edits or keeps a file no gragas reads any more, and the next
// release drops what it holds without a word.
func TestAnOldFormFileBesideTheTablesIsAFinding(t *testing.T) {
	t.Parallel()
	for name, file := range map[string]string{
		"rulebook.yaml": "rulebook.yaml", "structure.yaml": "structure.yaml", "terms.yaml": "terms.yaml",
		"sources.yaml": "sources.yaml", "decisions.yaml": "decisions.yaml", "exclusions.yaml": "exclusions.yaml",
		"proposals": "proposals/one.yaml", "bindings": "bindings/eslint.yaml", "translations": "translations/fr.yaml",
		"base/arch/rules/layers.yaml": "base/arch/rules/layers.yaml",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := findingsBeside(t, file)
			msg := droppedByTheNextRelease
			if name == ExclusionsFile {
				msg = skipNamed
				if len(got) == 0 || !strings.Contains(got[0].Msg, RulebookFile) || strings.Contains(got[0].Msg, IdentityFile) {
					t.Errorf("findings %+v name no file a line of skip stands in", got)
				}
			}
			want := []Finding{{File: "book/" + name, Msg: msg}}
			if !slices.Equal(got, want) {
				t.Errorf("findings %+v, want %+v", got, want)
			}
		})
	}
}

// TestAFileTheTablesDoNotReplaceIsNoFinding: the YAML files a tables rulebook
// keeps.
// Risk: the finding names a file the rulebook has to keep, and it can't be
// released.
func TestAFileTheTablesDoNotReplaceIsNoFinding(t *testing.T) {
	t.Parallel()
	got := findingsBeside(t, "base/arch/tools.yaml", "records/parts.yaml", "records/products.yaml",
		"lang/go/libraries.yaml", "checkers/one/checker.yaml", "pairs/base.arch.1/1/bad.yaml", "base/arch/guide.md", "history.jsonl")
	if len(got) != 0 {
		t.Errorf("findings %+v, want none", got)
	}
}

// TestARulesOwnerIsItsOwnerTag: the tag of dimension owner says who answers
// for a rule, and the tag stays among the rule's tags. A rule with two has no
// one owner, which is a finding naming both.
// Risk: a release says of no rule who owns it, and the guard over owners sees
// nothing.
func TestARulesOwnerIsItsOwnerTag(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "a.b.1", Statement: "a"}, {ID: "a.b.2", Statement: "b"}, {ID: "a.b.3", Statement: "c"}}}
	tags := map[model.RuleID][]model.RuleTag{
		"a.b.1": {{Tag: "cli", Dimension: "kind"}, {Tag: "owner.alex", Dimension: "owner"}},
		"a.b.2": {{Tag: "owner.alex", Dimension: "owner"}, {Tag: "owner.kim", Dimension: "owner"}},
	}
	got, _, err := loadedTables(t, map[string]string{"tags.jsonl": "{}\n"}, nil, tablesOf(book, "draft", tags), roomyTotal)
	if err != nil {
		t.Fatal(err)
	}
	rules := got.Book.Rules
	if owners := []string{rules[0].Owner, rules[1].Owner, rules[2].Owner}; !slices.Equal(owners, []string{"alex", "", ""}) {
		t.Errorf("owners %q, want alex and none for the other two", owners)
	}
	if !slices.Equal(rules[0].Tags, tags["a.b.1"]) {
		t.Errorf("tags %v, want the store's rows %v", rules[0].Tags, tags["a.b.1"])
	}
	want := []Finding{{of: "a.b.2", File: "tags.jsonl", Msg: "rule a.b.2 has the owner tags owner.alex and owner.kim: a rule has one owner, so keep one"}}
	if !slices.Equal(got.Findings, want) {
		t.Errorf("findings %v, want %v", got.Findings, want)
	}
	// the finding stands at the rule's own site, in the second rule file
	w := porttest.NewWorld(t)
	sites := map[string]Site{"rule:a.b.2": {File: "a/b/rules/two.jsonl", Line: 3}}
	if err := CheckTables(w.Ports().Tree, w.Seed("/book", map[string]string{}), &got, sites); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Findings, func(f Finding) bool {
		return strings.Contains(f.Msg, "owner tags") && f.File == "a/b/rules/two.jsonl" && f.Line == 3
	}) {
		t.Errorf("findings %v, want the owner tags at the rule's site", got.Findings)
	}
}

// TestARuleOfAPartNoTagNamesIsAFinding: where the tables name parts, the first
// word of every rule's id is one of them.
// Risk: a rule applies to no project and validate says nothing.
func TestARuleOfAPartNoTagNamesIsAFinding(t *testing.T) {
	t.Parallel()
	book := model.Book{
		Vocabulary: model.Vocabulary{Tags: []model.VocabularyTag{{ID: "go", Dimension: "part"}}},
		Rules:      []model.Rule{{ID: "go.style.1", Statement: "a"}, {ID: "og.style.1", Statement: "b"}},
	}
	got := placed("rules.jsonl", book.Rules, book.Vocabulary)
	want := []Finding{{File: "rules.jsonl", Msg: `rule og.style.1 is of the part "og", which no part tag names, so it applies to no project: give it a part of tags.jsonl`}}
	if !slices.Equal(got, want) {
		t.Errorf("findings %v, want %v", got, want)
	}
}

// TestAPlaceExampleNotReadIsAFinding: a place's example that names a key
// twice is a finding, and one that reads, or none, is not.
// Risk: the place is filled with nothing and validate says nothing.
func TestAPlaceExampleNotReadIsAFinding(t *testing.T) {
	t.Parallel()
	got := unread("places.jsonl", []model.Place{{ID: "a", Example: `{"k":[1]}`}, {ID: "b"}, {ID: "c", Example: `{"k":1,"k":2}`}})
	if len(got) != 1 || got[0].File != "places.jsonl" || !strings.Contains(got[0].Msg, "place c cannot be read") {
		t.Errorf("findings %v, want one of the place c", got)
	}
}

// TestARuleTheIDsFileLacksIsAFinding: where a rulebook of tables has ids.lock,
// it lists every rule's id.
// Risk: a rule whose id was never listed is removed and no check says so.
func TestARuleTheIDsFileLacksIsAFinding(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/book", map[string]string{"ids.lock": "go.style.1\n"})
	l := Loaded{Book: model.Book{Rules: []model.Rule{{ID: "go.style.1", Statement: "Wrap errors."}, {ID: "go.style.2", Statement: "Name returns."}}}}
	if err := CheckTables(w.Ports().Tree, root, &l, map[string]Site{}); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range l.Findings {
		if f.File == LockFile {
			got = append(got, f.Msg)
		}
	}
	want := []string{"go.style.2 is not in ids.lock: add it on a line of its own, so that its id is never used again"}
	if !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

// TestARuleFileIsNamedInSlugs: a file where the rule files lie, by a name that
// is no slug, is refused by name, also where its layer holds no other.
// Risk: a name with a space or a ";" is read, or the file is passed over and
// its rules are lost.
func TestARuleFileIsNamedInSlugs(t *testing.T) {
	t.Parallel()
	if !RuleFile("book", "book/core/go/rules/error-wrapping.jsonl") {
		t.Error("a rule file in slugs is none")
	}
	for _, p := range []string{"core/go/rules/a b.jsonl", "core/go/rules/a;b.jsonl", "core/Go/rules/a.jsonl", "core/go/rules/.jsonl"} {
		if RuleFile("", p) {
			t.Errorf("%q is taken for a rule file", p)
		}
		err := listed("", []model.Entry{{Path: p}}, nil)
		if !errors.Is(err, ErrBadTables) || !strings.Contains(err.Error(), strconv.Quote(p)) {
			t.Errorf("err %v, want %q refused by name", err, p)
		}
	}
}

// TestARuleMapInYAMLIsAFinding: a rule map is read as JSON alone, and one
// written in YAML is named with what to write in its place.
// Risk: the map is passed over, and the release computes its marks with no
// declared row and no word on it.
func TestARuleMapInYAMLIsAFinding(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"rulemap/other.yaml", "rulemap/other.yml"} {
		got := findingsBeside(t, file)
		want := []Finding{{File: "book/" + file, Msg: notARuleMap}}
		if !slices.Equal(got, want) {
			t.Errorf("findings %+v, want %+v", got, want)
		}
	}
}

// TestAReleasesOwnRuleMapsAreNotReadAsDeclaredOnes: the maps in a release's
// rulemap/ are the computed ones, in a form of their own. Control: the same
// file beside a rulebook's own tables is a finding.
func TestAReleasesOwnRuleMapsAreNotReadAsDeclaredOnes(t *testing.T) {
	t.Parallel()
	for _, released := range []bool{false, true} {
		w := porttest.NewWorld(t)
		w.SeedStore(porttest.StoreSeed{Selects: tablesOf(model.Book{}, "", nil)})
		root := w.Seed("repo", map[string]string{"places.jsonl": "r\n", "rulemap/other.json": `{"format": 1, "rows": []}`})
		w.SeedSchemas(rulemapSchema)
		p := w.Ports()
		store := TableStore{Value: decodeJSON, Schema: p.Schema, Load: func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
			return p.Store.Load(ctx, oneTable(p.Store), []port.TableCheck{{Name: "a check", Query: "SELECT 1"}}, nil, files)
		}}
		if released {
			store.OfRelease = []string{"places.jsonl"}
		}
		got, err := LoadTables(context.Background(), p.Tree, root, "", store, roomyTotal)
		if err != nil {
			t.Fatal(err)
		}
		if released != (len(got.Findings) == 0) || len(got.Book.RuleMaps) != 0 {
			t.Errorf("released %v: findings %+v, maps %+v", released, got.Findings, got.Book.RuleMaps)
		}
	}
}

// TestOwnGroupsOnAPlaceThatIsNoSetIsAFinding.
//
// Risk: the mark stands on a place that has no groups and nothing says so.
func TestOwnGroupsOnAPlaceThatIsNoSetIsAFinding(t *testing.T) {
	t.Parallel()
	got := unread("places.jsonl", []model.Place{{ID: "a", Shape: "sets", OwnGroups: true}, {ID: "b", Shape: "paths", OwnGroups: true}, {ID: "c", Shape: "words"}, {ID: "d", Shape: "sets", OwnGroups: true, One: true}})
	if len(got) != 2 || !strings.Contains(got[0].Msg, "place b takes groups of the project's own and is no set") ||
		!strings.Contains(got[1].Msg, "place d takes groups of the project's own and one value") {
		t.Errorf("findings %v, want one of the place b and one of d", got)
	}
}
