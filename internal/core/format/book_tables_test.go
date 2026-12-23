package format

import (
	"cmp"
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
	rows := map[string]model.StoreRows{
		rulesQuery:     {Columns: []string{"rule_id", "statement", "strength", "status", "origin", "replaced_by_rule_id", "review_by", "zero_by"}},
		reasoningQuery: {Columns: []string{"rule_id", "definition", "decision"}},
		prosQuery:      {Columns: []string{"rule_id", "n", "pro"}},
		consQuery:      {Columns: []string{"rule_id", "n", "con"}},
		tagsQuery:      {Columns: []string{"rule_id", "tag_id", "dimension_id"}},
		relationsQuery: {Columns: []string{"rule_id", "related_rule_id", "relation"}},
		sourcesQuery:   {Columns: []string{"rule_id", "source_id", "backs", "location", "says"}},
		standingQuery:  {Columns: []string{"rule_id", "standing"}},
		pairsQuery:     {Columns: []string{"rule_id", "number", "target"}},
		bindingsQuery:  {Columns: bindingColumns()},

		matchersQuery:   {Columns: []string{"tag_id", "matcher_kind", "pattern"}},
		scopesQuery:     {Columns: []string{"rule_id", "scope_id", "tag_id", "dimension_id", "excluded"}},
		exemptionsQuery: {Columns: []string{"rule_id", "scope_id", "reason", "tag_id", "dimension_id", "excluded"}},
	}
	maps.Copy(rows, identityRows())
	maps.Copy(rows, entityRows())
	maps.Copy(rows, vocabularyRows())
	add := func(q string, cells ...any) { r := rows[q]; r.Rows = append(r.Rows, cells); rows[q] = r }
	for _, r := range book.Rules {
		id := string(r.ID)
		add(rulesQuery, id, r.Statement, string(r.Strength), string(r.Status), string(r.Origin), nullable(string(r.ReplacedBy)), nullable(r.ReviewBy), nullable(r.ZeroBy))
		if w := r.Reasoning; w != nil {
			add(reasoningQuery, id, nullable(w.Definition), nullable(w.Decision))
			for i, p := range w.Pros {
				add(prosQuery, id, int64(i+1), p)
			}
			for i, c := range w.Cons {
				add(consQuery, id, int64(i+1), c)
			}
		}
		for _, t := range tags[r.ID] {
			add(tagsQuery, id, t.Tag, t.Dimension)
		}
		if rel := r.Relations; rel != nil {
			for kind, to := range map[string][]model.RuleID{"relates": rel.Relates, "conflicts": rel.Conflicts, "depends": rel.Depends, "covers": rel.Covers} {
				for _, o := range to {
					add(relationsQuery, id, string(o), kind)
				}
			}
		}
		for _, c := range r.Sources {
			add(sourcesQuery, id, c.Ref, string(c.Backs), nullable(c.Where), nullable(c.Says))
		}
		for _, p := range r.Pairs {
			add(pairsQuery, id, strconv.Itoa(p.Number), string(p.Target))
		}
		for i, b := range r.Bindings {
			// b is a copy: its row is at the place its position gives.
			b.Place = i + 1
			add(bindingsQuery, bindingCells(id, b)...)
		}
		add(standingQuery, id, standing)
		// scope is the rows of one scope: a tag a part, a kind and a set of globs.
		scope := func(q, sid string, parts, paths, kinds []string, head ...any) {
			row := func(tag, dimension string) {
				add(q, append(append([]any{id, sid}, head...), tag, dimension, "false")...)
			}
			for _, p := range parts {
				row(p, "part")
			}
			if len(paths) > 0 {
				row(sid+"-paths", "path")
				for _, g := range paths {
					add(matchersQuery, sid+"-paths", "path", g)
				}
			}
			for _, k := range kinds {
				row("kind."+k, "kind")
			}
		}
		if s := r.Scope; s != nil {
			scope(scopesQuery, id+"-scope", s.Parts, s.Paths, s.Kinds)
		}
		for i, x := range r.Exemptions {
			scope(exemptionsQuery, id+"-x"+strconv.Itoa(i), nil, x.Paths, x.Kinds, x.Reason)
		}
	}
	return rows
}

// bindingCells is a binding as the row bindingsQuery answers.
func bindingCells(id string, b model.Binding) []any {
	asJSON := func(v any) any {
		if v == nil {
			return nil
		}
		data, err := json.Marshal(v)
		if err != nil {
			panic(err)
		}
		return string(data)
	}
	var options, fills, pair, owner any
	if b.Fills != nil {
		fills = asJSON(b.Fills)
	}
	if b.Owner != nil {
		owner = asJSON(b.Owner)
	}
	if b.Options != nil {
		options = asJSON(b.Options)
	}
	if b.Pair != 0 {
		pair = strconv.Itoa(b.Pair)
	}
	return []any{id, b.Tool, string(b.Target), b.Key, asJSON(b.Value), options, string(b.Severity), nullable(b.Reason), nullable(b.Misses), fills,
		strconv.Itoa(int(b.Rung)), string(b.RunPoint), nullable(b.Remedy), pair, nullable(b.PairPath), nullable(string(b.Tightens)), nullable(b.Checker), owner, strconv.Itoa(cmp.Or(b.Place, 1))}
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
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
//   - Aliases, Owner: the target has no table or column for them.
//   - Relations: kept by kind, each kind in id order, and none when empty.
//   - Tags and Standing: the store's rows; the YAML has neither.
func targetOf(r model.Rule, standing string, tags []model.RuleTag) model.Rule {
	r.Aliases, r.Owner = nil, ""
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

// TestLoadTablesGivesTheYAMLBookForTheOldFixture: the rows the tables hold of
// fixture/base load to the YAML loader's rules, but for the differences
// targetOf lists. What else the book holds is
// held by the tests of the identity and of the entities. The store's answers are rows tablesOf builds
// from the YAML book, seeded in the fake Store, so this holds how the loader
// reads the rows, not how a store makes them.
func TestLoadTablesGivesTheYAMLBookForTheOldFixture(t *testing.T) {
	t.Parallel()
	yaml := loadFixture(t, "base").Book
	if len(yaml.Rules) < 10 {
		t.Fatalf("fixture/base has %d rules: the fixture this compares moved", len(yaml.Rules))
	}
	first := yaml.Rules[0].ID
	// An exemption by paths, which a tag holds in the tables.
	yaml.Rules[0].Exemptions = []model.Exemption{{Paths: []string{"gen/**"}, Kinds: []string{}, Reason: "generated"}}
	tags := map[model.RuleID][]model.RuleTag{first: {{Tag: "go", Dimension: "language"}, {Tag: "cli", Dimension: "kind"}}}
	got, _, err := loadTables(t, map[string]string{"rules.jsonl": "{}\n"}, tablesOf(yaml, "in force", tags))
	if err != nil {
		t.Fatal(err)
	}
	want := slices.SortedFunc(slices.Values(yaml.Rules), func(a, b model.Rule) int { return strings.Compare(string(a.ID), string(b.ID)) })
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
	if !reflect.DeepEqual(got, model.Book{Identity: got.Identity, Rules: got.Rules, Terms: got.Terms, Sources: got.Sources, Decisions: got.Decisions, Vocabulary: got.Vocabulary, Structure: got.Structure, ToolParts: got.ToolParts}) {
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
	files := map[string]string{"tags.jsonl": "t\n", "arch.jsonl": "a\n", "history.jsonl": "h\n", "README.md": "r\n", "go/errors.jsonl": "e\n"}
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
	if want := []string{"arch.jsonl", "tags.jsonl"}; !slices.Equal(names, want) {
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
	got, _, err := loadTables(t, map[string]string{"r.jsonl": "{}\n"}, tablesOf(book, "draft", tags))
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
		}), `the rule "a.b.1": the tag "web" of the scope "s" has a matcher that is no path`},
		{"a scope that names a layer", edit(func(m map[string]model.StoreRows) { push(m, scopesQuery, "a.b.1", "s", "base", "layer", "false") }), `names the layer "base"`},
		{"a rule with two scopes", edit(func(m map[string]model.StoreRows) {
			push(m, scopesQuery, "a.b.1", "s", "cli", "kind", "false")
			push(m, scopesQuery, "a.b.1", "u", "cli", "kind", "false")
		}), `the scopes "s" and "u"`},
		{"an exemption of paths and kinds", edit(func(m map[string]model.StoreRows) {
			push(m, matchersQuery, "gen", "path", "gen/**")
			push(m, exemptionsQuery, "a.b.1", "s", "why", "gen", "path", "false")
			push(m, exemptionsQuery, "a.b.1", "s", "why", "library", "kind", "false")
		}), "names both paths and kinds"},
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
		{"a binding of a rule the rules table lacks", edit(func(m map[string]model.StoreRows) { push(m, bindingsQuery, bindingCells("x.y.9", model.Binding{})...) }), `bindings has a row for the rule "x.y.9"`},
		{"options that are no mapping", edit(func(m map[string]model.StoreRows) {
			cells := bindingCells("a.b.1", model.Binding{})
			cells[5] = "[1]"
			push(m, bindingsQuery, cells...)
		}), "options that are no mapping"},
		{"a value that is not JSON", edit(func(m map[string]model.StoreRows) {
			cells := bindingCells("a.b.1", model.Binding{})
			cells[4] = "{"
			push(m, bindingsQuery, cells...)
		}), "which is not JSON"},
		{"a rule twice", edit(func(m map[string]model.StoreRows) {
			push(m, rulesQuery, "a.b.1", "c", "must", "active", "authored", nil, nil, nil)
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
		_, _, err := loadTables(t, map[string]string{"r.jsonl": "{}\n"}, c.rows)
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
		_, w, err := loadTables(t, map[string]string{"r.jsonl": strings.Repeat("x", c.size)}, tablesOf(model.Book{}, "", nil))
		if (err == nil) != c.ok || (c.ok && len(w.StoreLoaded()) != 1) || (!c.ok && len(w.StoreLoaded()) != 0) {
			t.Errorf("%s: %v, %d loads; want loaded %v", c.name, err, len(w.StoreLoaded()), c.ok)
		}
	}
}

// TestTheTablesAreListedInAtMostTheirFileCap holds the most files the tables
// are listed in: at the cap every file is handed to the store, and one over
// is refused before a file is read.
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
			files[fmt.Sprintf("%05d.jsonl", i)] = "x"
		}
		_, w, err := loadTables(t, files, tablesOf(model.Book{}, "", nil))
		loads := w.StoreLoaded()
		switch {
		case c.ok && (err != nil || len(loads) != 1 || len(loads[0].Files) != c.count):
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
	atCap := map[string]string{"a.jsonl": "xxxx", "b.jsonl": "xxxxxx"}
	over := maps.Clone(atCap)
	over["c.jsonl"] = "x"
	for _, c := range []struct {
		name     string
		files    map[string]string
		links    map[string]string
		maxBytes int64
		refusal  string
	}{
		{"at the cap", atCap, nil, most, ""},
		{"one over", over, nil, most, fmt.Sprintf("c.jsonl is 1 bytes, over the 0 left of the %d the tables hold in all, and was not read", most)},
		{"a read error below the cap", over, map[string]string{"c.jsonl": "a.jsonl"}, 100, "reading the rulebook's table file c.jsonl: "},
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
	root := w.Seed("book", map[string]string{"a.jsonl": "xxxx", "c.jsonl": "xxxxxx"})
	p := w.Ports()
	load := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return p.Store.Load(ctx, oneTable(p.Store), []port.TableCheck{{Name: "a check", Query: "SELECT 1"}}, nil, files)
	}
	_, err := LoadTables(context.Background(), shrunk{Tree: p.Tree, path: "c.jsonl", size: 1}, root, "", TableStore{Load: load, Value: decodeJSON}, 8)
	const want = "reading the rulebook's table file c.jsonl: read c.jsonl: it is over the 4 bytes allowed"
	if err == nil || !strings.Contains(err.Error(), want) || len(w.StoreLoaded()) != 0 {
		t.Errorf("%v, %d loads; want refused saying %q and nothing loaded", err, len(w.StoreLoaded()), want)
	}
}

// identityRows is the rows the identity's tables hold for one rulebook that
// extends one, imports one and was tested.
func identityRows() map[string]model.StoreRows {
	return map[string]model.StoreRows{
		rulebookQuery: {Columns: slices.Concat(rulebookColumns()), Rows: [][]any{{
			"base", "base", "1.2.0", "de-CH", "0.9.0", "https://docs.example", nil, "house-style", "open", "tested", "CC-BY-4.0", "Apache-2.0", "MIT",
			int64(40), int64(0), int64(2), int64(180), int64(8192), true, false}}},
		ownersQuery:         {Columns: []string{"owner_id", "checker_publishers"}, Rows: [][]any{{"ann", true}, {"bo", false}}},
		extendsQuery:        {Columns: []string{"other_rulebook", "version", "source", "content_hash"}, Rows: [][]any{{"root", "2.0.0", "dir:../root", "sha256:aa"}}},
		importsQuery:        {Columns: []string{"other_rulebook", "version", "source", "content_hash"}, Rows: [][]any{{"web", "1.0.0", nil, "sha256:bb"}}},
		takesQuery:          {Columns: []string{"other_rulebook", "n", "take"}, Rows: [][]any{{"web", int64(1), "part:go"}, {"web", int64(2), "part:cli"}, {"web", int64(3), "part:ui"}}},
		testedToolsQuery:    {Columns: []string{"tool_id", "version"}, Rows: [][]any{{"lint", "1.0.0"}}},
		testedPluginsQuery:  {Columns: []string{"name", "version"}, Rows: [][]any{{"go", "0.2.0"}}},
		testedAdaptersQuery: {Columns: []string{"name", "version"}, Rows: [][]any{{"lint-adapter", "2.0.0"}}},
		handPresetToolQuery: {Columns: []string{"tool_id"}, Rows: [][]any{{"style"}}},
		toolPartsQuery:      {Columns: []string{"tool_id", "part"}, Rows: [][]any{{"style", "go"}, {"style", "ts"}}},
	}
}

// TestLoadTablesReadsWhoTheRulebookIs: the identity is what its tables hold,
// with no committed list, which no table has.
func TestLoadTablesReadsWhoTheRulebookIs(t *testing.T) {
	t.Parallel()
	got, _, err := loadTables(t, map[string]string{"r.jsonl": "{}\n"}, tablesOf(model.Book{}, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	want := model.RulebookIdentity{
		Format: model.FormatVersion, Name: "base", Version: "1.2.0", Kind: "base", Language: "de-CH", DocsURL: "https://docs.example",
		DocsProfile: "house-style",
		Licences:    model.Licences{Rules: "CC-BY-4.0", CheckerCode: "Apache-2.0", Presets: "MIT"},
		Owners:      []string{"ann", "bo"},
		Extends:     &model.Extends{Rulebook: "root", Version: "2.0.0", Source: "dir:../root", ContentHash: "sha256:aa"},
		Imports:     []model.Import{{Rulebook: "web", Version: "1.0.0", ContentHash: "sha256:bb", Parts: []string{"go", "cli", "ui"}}},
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
}

// TestAnAddressWithAPortIsReadFromTheTables: a parent and an import whose address
// has a port, after a name or an IPv6 address, are read as they are. Risk: a colon
// alone is read as a login's.
func TestAnAddressWithAPortIsReadFromTheTables(t *testing.T) {
	t.Parallel()
	for _, address := range []string{"https://host.example:443/r", "https://[::1]:8443/r"} {
		rows := tablesOf(model.Book{}, "", nil)
		rows[extendsQuery].Rows[0][2], rows[importsQuery].Rows[0][2] = address, address
		got, _, err := loadTables(t, map[string]string{"r.jsonl": "{}\n"}, rows)
		if err != nil || got.Identity.Extends == nil || got.Identity.Extends.Source != address || len(got.Identity.Imports) != 1 || got.Identity.Imports[0].Source != address {
			t.Errorf("a parent and an import at %q are read as %+v, %v, want them as they are", address, got.Identity, err)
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
		{"two parents", extendsQuery, func(r model.StoreRows) model.StoreRows { r.Rows = append(r.Rows, r.Rows[0]); return r }, "rulebook_extends has 2 rows"},
		{"a parent's address with a password in it", extendsQuery, func(r model.StoreRows) model.StoreRows {
			r.Rows[0][2] = "https://someone:kumquat/x@host.example/r"
			return r
		}, "rulebook_extends row 1: source holds "},
		{"a parent named by such an address", extendsQuery, func(r model.StoreRows) model.StoreRows {
			r.Rows[0][0] = "https://someone:kumquat@host.example/r"
			return r
		}, "rulebook_extends row 1: other_rulebook holds "},
		{"an import's address with a password in it", importsQuery, func(r model.StoreRows) model.StoreRows {
			r.Rows[0][2] = "https://someone:kumquat@host.example/r"
			return r
		}, "rulebook_imports row 1: source holds "},
		{"an import named by such an address", importsQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = "kumquat@host.example:org/r"; return r }, "rulebook_imports row 1: other_rulebook holds "},
		{"a parent's address with two slashes first", extendsQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][2] = "//someone:kumquat/r"; return r }, "rulebook_extends row 1: source holds "},
		{"a parent named by such an address", extendsQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = "//someone:kumquat/r"; return r }, "rulebook_extends row 1: other_rulebook holds "},
		{"an import's address with two slashes first", importsQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][2] = "//someone:kumquat/r"; return r }, "rulebook_imports row 1: source holds "},
		{"a parent's address with a colon and no port", extendsQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][2] = "https://someone:kumquat/r"; return r }, "rulebook_extends row 1: source holds "},
		{"a parent named by an address with a colon and no port", extendsQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = "https://bob:kumquat"; return r }, "rulebook_extends row 1: other_rulebook holds "},
		{"an import's address with a colon and no port", importsQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][2] = "https://someone:kumquat/r"; return r }, "rulebook_imports row 1: source holds "},
		{"an import named by an address with a colon and no port", importsQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = "https://bob:kumquat"; return r }, "rulebook_imports row 1: other_rulebook holds "},
		{"a take that is no part", takesQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][2] = "layer:x"; return r }, `takes "layer:x" from "web", and only a part is taken`},
		{"a take of no import", takesQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = "other"; return r }, "names no import"},
		{"an owner who is no text", ownersQuery, func(r model.StoreRows) model.StoreRows { r.Rows[0][0] = int64(1); return r }, "rulebook_owners row 1"},
	} {
		rows := tablesOf(model.Book{}, "", nil)
		rows[c.query] = c.edit(rows[c.query])
		_, _, err := loadTables(t, map[string]string{"r.jsonl": "{}\n"}, rows)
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
	got, _, err := loadTables(t, map[string]string{"r.jsonl": "{}\n"}, tablesOf(model.Book{}, "", nil))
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
		if _, _, err := loadTables(t, map[string]string{"r.jsonl": "{}\n"}, rows); !errors.Is(err, ErrBadTables) {
			t.Errorf("%s: %v, want ErrBadTables", c.name, err)
		}
	}
}

// vocabularyRows is the rows the tables hold of two dimensions, two tags of
// which one implies the other, and the dimensions of a rule's file.
func vocabularyRows() map[string]model.StoreRows {
	return map[string]model.StoreRows{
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
	got, _, err := loadTables(t, map[string]string{"r.jsonl": "{}\n"}, tablesOf(model.Book{}, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	want := model.Vocabulary{
		Dimensions: []model.Dimension{{ID: "alpha", Description: "a", WhenMissing: "refuse"}, {ID: "beta", Description: "b", WhenMissing: "nothing"}},
		Tags: []model.VocabularyTag{{ID: "one", Dimension: "alpha", Description: "first", Name: "One", Implies: []string{"two"}},
			{ID: "two", Dimension: "beta", Description: "second"}},
		RuleFileDimensions: []string{"beta", "alpha"},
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
		if _, _, err := loadTables(t, map[string]string{"r.jsonl": "{}\n"}, rows); !errors.Is(err, ErrBadTables) {
			t.Errorf("%s: %v, want ErrBadTables", c.name, err)
		}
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
		"book/rules.jsonl": "r\n",
		"book/tags.jsonl":  "t\n", "book/sub/terms.jsonl": "s\n", "rules.jsonl": "stray\n",
	})
	p := w.Ports()
	load := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		return p.Store.Load(ctx, oneTable(p.Store), []port.TableCheck{{Name: "a check", Query: "SELECT 1"}}, nil, files)
	}
	got, err := LoadTables(context.Background(), p.Tree, root, "book", TableStore{Load: load, Value: decodeJSON}, roomyTotal)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"book/rules.jsonl", "book/tags.jsonl"}; got.Dir != "book" || !slices.Equal(got.Files, want) {
		t.Errorf("folder %q, files %v, want book and %v", got.Dir, got.Files, want)
	}
}

// TestATableRulebookKeepsItsRuleMaps: rulemap/<name>.yaml is read beside the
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
			"rules.jsonl":        "r\n",
			"rulemap/other.yaml": "format: 3\ntoward: other\nrows:\n  - left: " + c.left + "\n    mark: none\n    reason: it has none\n",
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
		"rules.jsonl":        "r\n",
		"rulemap/other.yaml": "format: 3\ntoward: other\nrows:\n  - left: base.a.9\n    mark: none\n    reason: it has none\n",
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
	tree := map[string]string{"book/rules.jsonl": "r\n"}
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
			want := []Finding{{File: "book/" + name, Msg: droppedByTheNextRelease}}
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
	got := findingsBeside(t, "base/arch/tools.yaml", "parts.yaml", "products.yaml", "identity-answers.yaml",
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
	got, _, err := loadedTables(t, map[string]string{"r.jsonl": "{}\n"}, nil, tablesOf(book, "draft", tags), roomyTotal)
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
	want := []Finding{{File: "rule_tags.jsonl", Msg: "rule a.b.2 has the owner tags owner.alex and owner.kim: a rule has one owner, so keep one"}}
	if !slices.Equal(got.Findings, want) {
		t.Errorf("findings %v, want %v", got.Findings, want)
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
