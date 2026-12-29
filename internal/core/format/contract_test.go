package format

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/model"
)

// ruleOf is a whole rule under id, and its aliases, which only a book built
// in the code holds: no table has them.
func ruleOf(id model.RuleID, aliases ...model.RuleID) model.Rule {
	return model.Rule{ID: id, Aliases: aliases, Statement: "x.", Strength: model.Must, Status: model.Active, Origin: model.Authored}
}

// composed is the overlay's parent and import, both handed in: base and other.
func composed() Composed {
	parent := Foreign{Rulebook: "base", Version: "2.1.0", Parts: []string{"base"},
		Rules: []model.Rule{ruleOf("base.errors.1", "base.errs.1"), ruleOf("base.errors.2")}}
	other := Foreign{Rulebook: "other", Version: "0.3.0", Parts: []string{"go", "cli", "web"},
		Rules: []model.Rule{ruleOf("cli.flags.1"), ruleOf("go.errors.1"), ruleOf("go.errors.5"), ruleOf("web.forms.1")}}
	return Composed{Parent: &parent, Imports: []Foreign{other}}
}

// overlayWith is the overlay, which extends base and imports parts of other,
// with plant applied to it. Its first rule tightens one of the parent's.
func overlayWith(plant func(*model.Book)) model.Book {
	tightening := ruleOf("go.errors.1", "go.errs.1")
	tightening.Bindings = []model.Binding{{Tool: "golangci-lint", Target: model.TargetConfig, Key: "wrapcheck", Value: true,
		Severity: model.SeverityError, Rung: 1, RunPoint: model.RunPush, Tightens: "base.errors.1"}}
	b := model.Book{
		Identity: model.RulebookIdentity{Name: "example", Version: "1.0.0", Kind: model.KindOverlay,
			Extends: &model.Extends{Rulebook: "base", Version: "2.1.0"},
			Imports: []model.Import{{Rulebook: "other", Version: "0.3.0", Parts: []string{"go", "cli"}}}},
		Rules: []model.Rule{tightening, ruleOf("go.errors.2"), ruleOf("go.layout.1")},
	}
	if plant != nil {
		plant(&b)
	}
	return b
}

// tightens is a plant that moves the overlay's tightening to id.
func tightens(id model.RuleID) func(*model.Book) {
	return func(b *model.Book) { b.Rules[0].Bindings[0].Tightens = id }
}

// withRule is a plant that adds a rule after the overlay's three.
func withRule(id model.RuleID, aliases ...model.RuleID) func(*model.Book) {
	return func(b *model.Book) { b.Rules = append(b.Rules, ruleOf(id, aliases...)) }
}

// contractsOf is what TableContracts finds over the book b, each rule's row a
// line of rulesTable in the book's order.
func contractsOf(b model.Book, c Composed) ([]Finding, []Finding, error) {
	sites := map[string]Site{}
	for i, r := range b.Rules {
		sites["rule:"+string(r.ID)] = Site{File: rulesTable, Line: i + 1}
	}
	return TableContracts(Loaded{Book: b}, c, sites, TableFiles{Extends: extendsTable, Imports: importsTable})
}

// TestTheFixtureOverlayHoldsItsContractsWithItsParentAndImportHandedIn: the
// fixture overlay, its parent base and its import other handed in, is no
// finding and no notice, though its own part go shares the id go.errors.1
// with the import's: an import is namespaced by its rulebook's name.
// Tightening an imported rule passes as tightening the parent's does.
func TestTheFixtureOverlayHoldsItsContractsWithItsParentAndImportHandedIn(t *testing.T) {
	t.Parallel()
	for name, plant := range map[string]func(*model.Book){
		"the fixture":            nil,
		"tightening an import's": tightens("cli.flags.1"),
		"tightening by an alias": tightens("base.errs.1"),
		"a rule in its own part": withRule("go.errors.3"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			found, notices, err := contractsOf(overlayWith(plant), composed())
			if err != nil || len(found) != 0 || len(notices) != 0 {
				t.Errorf("Contracts = %v, %v, %v; want nothing", found, notices, err)
			}
		})
	}
}

// TestEachPlantedBreachOfTheContractsIsOneFinding: with the parent and the
// import handed in, each breach is exactly one finding, at the file and line
// of what breaks it, saying so. Planted failures: each check of Contracts
// taken out in turn.
func TestEachPlantedBreachOfTheContractsIsOneFinding(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		plant  func(*model.Book)
		parent func(*Foreign)
		at     string
		says   string
		// aliased is a case of an alias, which no table holds
		aliased bool
	}{
		{name: "a rule under a parent's id", plant: withRule("base.errors.1"),
			at: rulesTable + ":4", says: "base.errors.1 is the parent base 2.1.0's rule base.errors.1, and an overlay never edits a parent's rule in place"},
		{name: "an alias that is a parent's alias", plant: withRule("go.errors.3", "base.errs.1"),
			at: rulesTable + ":4", says: "go.errors.3 is the parent base 2.1.0's rule base.errs.1", aliased: true},
		{name: "a rule added in the parent's part", plant: withRule("base.errors.9"),
			at: rulesTable + ":4", says: "base.errors.9 is added in the part base, which the parent base 2.1.0 holds"},
		{name: "an import of a part not there", plant: func(b *model.Book) { b.Identity.Imports[0].Parts = []string{"go", "ui"} },
			at: importsTable + ":0", says: "imports the part ui, which other 0.3.0 does not hold"},
		{name: "a tightening of its own rule", plant: tightens("go.errors.2"),
			at: rulesTable + ":1", says: "tightens names go.errors.2, this rulebook's own rule"},
		{name: "a tightening of its own alias", plant: tightens("go.errs.1"),
			at: rulesTable + ":1", says: "tightens names go.errs.1, this rulebook's own rule", aliased: true},
		{name: "a tightening of a rule no one holds", plant: tightens("base.errors.9"),
			at: rulesTable + ":1", says: "tightens names base.errors.9, which neither the parent nor an imported part holds"},
		{name: "a tightening of a part not imported", plant: tightens("web.forms.1"),
			at: rulesTable + ":1", says: "tightens names web.forms.1, which neither the parent nor an imported part holds"},
		{name: "a tightening two books hold", plant: tightens("cli.flags.1"),
			parent: func(p *Foreign) { p.Rules = append(p.Rules, model.Rule{ID: "cli.flags.1"}) },
			at:     rulesTable + ":1", says: "tightens names cli.flags.1, which the parent base 2.1.0 and the import other 0.3.0 all hold"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			comp := composed()
			if c.parent != nil {
				c.parent(comp.Parent)
			}
			found, notices, err := contractsOf(overlayWith(c.plant), comp)
			if err != nil || len(notices) != 0 {
				t.Fatalf("Contracts: notices %v, %v", notices, err)
			}
			if len(found) != 1 {
				t.Fatalf("Contracts found %d: %v; want one", len(found), found)
			}
			if got := fmt.Sprintf("%s:%d", found[0].File, found[0].Line); got != c.at || !strings.Contains(found[0].Msg, c.says) {
				t.Errorf("the finding is %s, want at %s saying %q", found[0], c.at, c.says)
			}
			if c.aliased {
				return
			}
			over := tableContracts(t, overlayWith(c.plant), comp)
			if len(over) != 1 || over[0].Msg != found[0].Msg || over[0].File != found[0].File {
				t.Errorf("read from tables: %v; want the same finding: %s", over, found[0])
			}
		})
	}
}

// TestABookNotHandedInIsANoticeNamingWhatWasNotChecked: with the parent or
// an import left out, Contracts gives one notice for each, naming the pin
// and the checks it skipped, and no finding, so the closing word is what
// Load's findings make it. A breach only the parent could show is not
// judged, and a tightening of the book's own rule still is. Planted
// failure: the notice taken out, or a subject held by none judged while the
// parent or an import is unread.
func TestABookNotHandedInIsANoticeNamingWhatWasNotChecked(t *testing.T) {
	t.Parallel()
	parentNotice := "parent not fetched: base 2.1.0, so the overlay contract against it was not checked"
	importNotice := "import not fetched: other 0.3.0, so the import contract against it was not checked"
	full := composed()
	cases := []struct {
		name  string
		plant func(*model.Book)
		comp  Composed
		want  []string
		finds int
	}{
		{name: "no parent", comp: Composed{Imports: full.Imports}, want: []string{parentNotice}},
		{name: "no import", comp: Composed{Parent: full.Parent}, want: []string{importNotice}},
		{name: "neither", want: []string{parentNotice, importNotice}},
		{name: "no parent, and a rule under a parent's id", comp: Composed{Imports: full.Imports},
			plant: withRule("base.errors.2"), want: []string{parentNotice}},
		{name: "no parent, and a tightening of a rule only it could hold", comp: Composed{Imports: full.Imports},
			plant: tightens("base.errors.9"), want: []string{parentNotice}},
		{name: "no import, and a tightening of a rule only it could hold", comp: Composed{Parent: full.Parent},
			plant: tightens("cli.flags.1"), want: []string{importNotice}},
		{name: "neither, and a tightening of its own rule", plant: tightens("go.errors.2"),
			want: []string{parentNotice, importNotice}, finds: 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			found, notices, err := contractsOf(overlayWith(c.plant), c.comp)
			if err != nil || len(found) != c.finds {
				t.Fatalf("Contracts = %v, %v; want %d findings", found, err, c.finds)
			}
			if len(notices) != len(c.want) {
				t.Fatalf("notices %v, want %d", notices, len(c.want))
			}
			for i, n := range notices {
				at := extendsTable
				if strings.HasPrefix(c.want[i], "import") {
					at = importsTable
				}
				if n.File != at || !strings.HasPrefix(n.Msg, c.want[i]) {
					t.Errorf("notice %d is %s: %s, want %s: %s", i, n.File, n.Msg, at, c.want[i])
				}
			}
		})
	}
}

// TestARefusedBookIsAFindingNamingTheFieldToMend: a parent or an import
// left out because its release was refused is a finding of the pin's table,
// naming the pin, why and the content hash field to mend, not the notice of
// one not fetched, since fetching again does not mend it. One the caller
// gives a way out for names that and no field. Planted failure: a refusal
// left a notice, the field to mend not named, or named where no hash mends
// the release.
func TestARefusedBookIsAFindingNamingTheFieldToMend(t *testing.T) {
	t.Parallel()
	full := composed()
	const why = "refused (hash-mismatch): the hash is another"
	cases := []struct {
		name, says, table string
		comp              Composed
	}{
		{"the parent", "the parent base 2.1.0 was " + why + ", so the overlay contract against it was not checked", extendsTable,
			Composed{Imports: full.Imports, ParentWhy: why, ParentRefused: true}},
		{"an import", "the import other 0.3.0 was " + why + ", so the import contract against it was not checked", importsTable,
			Composed{Parent: full.Parent, ImportWhy: map[string]string{"other 0.3.0": why}, ImportRefused: map[string]bool{"other 0.3.0": true}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			found, notices, err := contractsOf(overlayWith(nil), c.comp)
			if err != nil || len(notices) != 0 || len(found) != 1 {
				t.Fatalf("Contracts = %v, notices %v, %v; want one finding and no notice", found, notices, err)
			}
			over := tableContracts(t, overlayWith(nil), c.comp)
			if len(over) != 1 {
				t.Fatalf("read from tables: %v; want one finding", over)
			}
			for _, f := range []Finding{found[0], over[0]} {
				if f.File != c.table || f.Msg != c.says || !strings.Contains(f.Fix, "content_hash in "+c.table) {
					t.Errorf("the finding is %s (fix %q), want %s: %s, the fix naming content_hash in it", f, f.Fix, c.table, c.says)
				}
			}
			// no hash mends this one, so the field to hold is not named
			const way = "ask the maintainer of base for another release"
			c.comp.ParentWay, c.comp.ImportWay = way, map[string]string{"other 0.3.0": way}
			found, _, err = contractsOf(overlayWith(nil), c.comp)
			over = tableContracts(t, overlayWith(nil), c.comp)
			if err != nil || len(found) != 1 || len(over) != 1 {
				t.Fatalf("with a way out: %v, over tables %v, %v; want one finding each", found, over, err)
			}
			for _, f := range []Finding{found[0], over[0]} {
				if f.Msg != c.says || !strings.HasPrefix(f.Fix, way+", then ") || strings.Contains(f.Fix, "content_hash") {
					t.Errorf("with a way out, the finding is %s (fix %q), want %s, the fix %s", f, f.Fix, c.says, way)
				}
			}
		})
	}
}

// TestABookHandedInThatIsNotThePinIsAnError: a parent or an import of
// another name or release than the identity pins, a parent for a book that
// extends none, and the same import twice are ErrNotThePin, and nothing is
// checked. Planted failure: the match on name or on version taken out.
func TestABookHandedInThatIsNotThePinIsAnError(t *testing.T) {
	t.Parallel()
	full := composed()
	other := full.Imports[0]
	moved := *full.Parent
	moved.Version = "2.2.0"
	renamed := other
	renamed.Rulebook = "another"
	cases := map[string]struct {
		plant func(*model.Book)
		comp  Composed
	}{
		"a parent at another release": {comp: Composed{Parent: &moved, Imports: full.Imports}},
		"an import of another name":   {comp: Composed{Parent: full.Parent, Imports: []Foreign{renamed}}},
		"an import twice":             {comp: Composed{Parent: full.Parent, Imports: []Foreign{other, other}}},
		"a parent where none is pinned": {comp: Composed{Parent: full.Parent, Imports: full.Imports},
			plant: func(b *model.Book) { b.Identity.Extends, b.Identity.Kind = nil, model.KindBase }},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			found, notices, err := contractsOf(overlayWith(c.plant), c.comp)
			if !errors.Is(err, ErrNotThePin) || found != nil || notices != nil {
				t.Errorf("Contracts = %v, %v, %v; want ErrNotThePin alone", found, notices, err)
			}
			if _, err := overTables(t, overlayWith(c.plant), c.comp); !errors.Is(err, ErrNotThePin) || strings.Contains(err.Error(), IdentityFile) {
				t.Errorf("over tables: %v; want ErrNotThePin naming a table", err)
			}
		})
	}
}

// TestABookHandedInThatHoldsAnIDTwiceIsOneHolder: a parent whose rules name
// one id twice still holds it once, so a tightening of it says which rule is
// meant and is no finding. Planted failure: a holder recorded at each name.
func TestABookHandedInThatHoldsAnIDTwiceIsOneHolder(t *testing.T) {
	t.Parallel()
	comp := composed()
	comp.Parent.Rules = append(comp.Parent.Rules, model.Rule{ID: "base.other.1", Aliases: []model.RuleID{"base.errors.1"}})
	found, notices, err := contractsOf(overlayWith(nil), comp)
	if err != nil || len(found) != 0 || len(notices) != 0 {
		t.Errorf("Contracts = %v, %v, %v; want nothing", found, notices, err)
	}
}

// overlayOf is a generated overlay and its parent: parts from a short list,
// so ids collide often, each book's ids and aliases used once.
func overlayOf(r *configtest.Draw) (Loaded, Foreign) {
	parts := []string{"a", "b", "c", "d"}
	id := func() model.RuleID {
		return model.RuleID(fmt.Sprintf("%s.%s.%d", parts[r.IntN(len(parts))], []string{"x", "y"}[r.IntN(2)], 1+r.IntN(3)))
	}
	book := func(n int) []model.Rule {
		used := map[model.RuleID]bool{}
		var out []model.Rule
		for range n {
			rule := model.Rule{ID: id()}
			if used[rule.ID] {
				continue
			}
			used[rule.ID] = true
			for range r.IntN(3) {
				if a := id(); !used[a] {
					used[a] = true
					rule.Aliases = append(rule.Aliases, a)
				}
			}
			out = append(out, rule)
		}
		return out
	}
	parent := Foreign{Rulebook: "base", Version: "2.1.0", Rules: book(r.IntN(8))}
	for _, p := range parts {
		if r.IntN(2) == 0 {
			parent.Parts = append(parent.Parts, p)
		}
	}
	l := Loaded{Book: model.Book{
		Identity: model.RulebookIdentity{Name: "example", Version: "1.0.0", Kind: model.KindOverlay, Extends: &model.Extends{Rulebook: "base", Version: "2.1.0"}},
		Rules:    book(r.IntN(10)),
	}}
	return l, parent
}

// breaches is, by the contract's own words and not its code, which rules of
// l an overlay may not define: an id or alias the parent uses, or an id in
// a part the parent holds.
func breaches(l Loaded, parent Foreign) []model.RuleID {
	var taken []model.RuleID
	for _, r := range parent.Rules {
		taken = append(taken, r.ID)
		taken = append(taken, r.Aliases...)
	}
	var out []model.RuleID
	for _, r := range l.Book.Rules {
		mine := append([]model.RuleID{r.ID}, r.Aliases...)
		part, _, _ := strings.Cut(string(r.ID), ".")
		if slices.ContainsFunc(mine, func(x model.RuleID) bool { return slices.Contains(taken, x) }) || slices.Contains(parent.Parts, part) {
			out = append(out, r.ID)
		}
	}
	return out
}

// anOverlayNeverDefinesAParentsRule is the property: over a generated
// overlay and parent, the findings are exactly one for each rule that is
// the parent's or in its part, naming it, and none for any other.
func anOverlayNeverDefinesAParentsRule(t *testing.T, seed uint64) {
	t.Helper()
	l, parent := overlayOf(configtest.NewDraw(seed))
	found, _, err := Contracts(l, Composed{Parent: &parent})
	if err != nil {
		t.Fatal(err)
	}
	want := breaches(l, parent)
	var got []model.RuleID
	for _, f := range found {
		id, _, _ := strings.Cut(f.Msg, " ")
		got = append(got, model.RuleID(id))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("seed %d: the findings name %q, want %q (rules %v, parent %v)", seed, got, want, l.Book.Rules, parent)
	}
}

// TestAnOverlayNeverDefinesAParentsRuleOverGeneratedOverlays
// (tests.generated.2): the property over two thousand generated overlays.
// Planted failure: the alias or the part check of overlay taken out.
func TestAnOverlayNeverDefinesAParentsRuleOverGeneratedOverlays(t *testing.T) {
	t.Parallel()
	for seed := range uint64(2000) {
		anOverlayNeverDefinesAParentsRule(t, seed)
	}
}

// FuzzAnOverlayNeverDefinesAParentsRule is the same property over seeds the
// fuzzer picks.
func FuzzAnOverlayNeverDefinesAParentsRule(f *testing.F) {
	for _, s := range []uint64{0, 1, 7, 1 << 40} {
		f.Add(s)
	}
	f.Fuzz(anOverlayNeverDefinesAParentsRule)
}

const rulesTable, importsTable, extendsTable = "rules.jsonl", "rulebook_imports.jsonl", "rulebook_extends.jsonl"

// tableContracts is what TableContracts finds over the tables of the book b,
// read back through LoadTables as a rulebook kept as tables is.
func tableContracts(t *testing.T, b model.Book, c Composed) []Finding {
	t.Helper()
	found, err := overTables(t, b, c)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// overTables is the contracts of the book b read from tables.
func overTables(t *testing.T, b model.Book, c Composed) ([]Finding, error) {
	t.Helper()
	id := b.Identity
	rows := tablesOf(b, "in force", nil)
	rows[rulebookQuery].Rows[0][0], rows[rulebookQuery].Rows[0][1] = string(id.Kind), id.Name
	rows[rulebookQuery].Rows[0][2] = id.Version
	set := func(q string, cells [][]any) { r := rows[q]; r.Rows = cells; rows[q] = r }
	var extends, imports, takes [][]any
	if e := id.Extends; e != nil {
		extends = append(extends, []any{e.Rulebook, e.Version, nil, string(e.ContentHash)})
	}
	for _, im := range id.Imports {
		imports = append(imports, []any{im.Rulebook, im.Version, nil, string(im.ContentHash)})
		for n, part := range im.Parts {
			takes = append(takes, []any{im.Rulebook, int64(n + 1), "part:" + part})
		}
	}
	set(extendsQuery, extends)
	set(importsQuery, imports)
	set(takesQuery, takes)
	book, _, err := loadTables(t, map[string]string{"places.jsonl": "{}\n"}, rows)
	if err != nil {
		t.Fatal(err)
	}
	found, _, err := contractsOf(book, c)
	return found, err
}
