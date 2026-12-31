package link_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

func TestJoinWritesALaterBooksRulesUnderItsName(t *testing.T) {
	t.Parallel()
	shared := model.Rule{ID: "go.errors.1", Statement: "same", Sources: []model.Citation{{Ref: "a"}}}
	alike := model.Rule{ID: "go.errors.2", Statement: "one", Aliases: []model.RuleID{"go.errors.9"}}
	other := alike
	other.Statement = "another"
	other.Relations = &model.Relations{Depends: []model.RuleID{"go.errors.1", "go.errors.9"}}
	only := model.Rule{ID: "ts.types.1", ReplacedBy: "ts.types.2", Sources: []model.Citation{{Ref: "a"}}}
	got, err := link.Join([]link.NamedBook{
		{Name: "base", Book: model.Book{Rules: []model.Rule{shared, alike}}},
		{Name: "web", Book: model.Book{Rules: []model.Rule{shared, other, only}}},
		{Name: "team", Book: model.Book{Rules: []model.Rule{other}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	type said struct {
		id            model.RuleID
		books, others []string
	}
	var rules []said
	for _, r := range got.Rules {
		s := said{id: r.ID, books: r.Books}
		for _, a := range r.Aliases {
			s.others = append(s.others, "alias "+string(a))
		}
		if r.Relations != nil {
			for _, d := range r.Relations.Depends {
				s.others = append(s.others, "depends "+string(d))
			}
		}
		if r.ReplacedBy != "" {
			s.others = append(s.others, "replaced by "+string(r.ReplacedBy))
		}
		for _, c := range r.Sources {
			s.others = append(s.others, "cites "+c.Ref)
		}
		rules = append(rules, s)
	}
	want := []said{
		{id: "go.errors.1", books: []string{"base", "web"}, others: []string{"cites a"}},
		{id: "go.errors.2", books: []string{"base"}, others: []string{"alias go.errors.9"}},
		{id: "web:go.errors.2", books: []string{"web", "team"}, others: []string{"alias web:go.errors.9", "depends go.errors.1", "depends web:go.errors.9"}},
		{id: "web:ts.types.1", books: []string{"web"}, others: []string{"replaced by web:ts.types.2", "cites web:a"}},
	}
	if !reflect.DeepEqual(rules, want) {
		t.Errorf("the rules of the join are\n%+v\nwant\n%+v", rules, want)
	}
}

func TestJoinCutsABookNameAtItsLastColon(t *testing.T) {
	t.Parallel()
	alike := model.Rule{ID: "go.errors.2", Statement: "one"}
	other := model.Rule{ID: "go.errors.2", Statement: "another", Aliases: []model.RuleID{"go.errors.9"}}
	later := model.Rule{ID: "go.errors.3", Relations: &model.Relations{Depends: []model.RuleID{"go.errors.9"}}}
	got, err := link.Join([]link.NamedBook{
		{Name: "base", Book: model.Book{Rules: []model.Rule{alike}}},
		{Name: "a:b", Book: model.Book{Rules: []model.Rule{other}}},
		{Name: "team", Book: model.Book{Rules: []model.Rule{other, later}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	last := got.Rules[len(got.Rules)-1]
	if want := []model.RuleID{"a:b:go.errors.9"}; last.ID != "team:go.errors.3" || !reflect.DeepEqual(last.Relations.Depends, want) {
		t.Errorf("%s depends on %v, want %v", last.ID, last.Relations.Depends, want)
	}
}

// TestARuleOfALaterBookIsLinkedAtItsOwnSite: explain links a later book's rule
// at that book's address under that book's id, a name with a ':' in it too.
// Risk: the first rulebook's site is linked for another's rule.
func TestARuleOfALaterBookIsLinkedAtItsOwnSite(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.errors.1", Statement: "one", Bindings: []model.Binding{{Tool: "lint", Key: "k"}}}
	other := rule
	other.Statement = "another"
	book, err := link.Join([]link.NamedBook{
		{Name: "base", Book: model.Book{Identity: model.RulebookIdentity{ExplorerURL: "https://first.example/x"}, Rules: []model.Rule{rule}}},
		{Name: "a:b", Book: model.Book{Identity: model.RulebookIdentity{ExplorerURL: "https://second.example/x"}, Rules: []model.Rule{other}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range link.ExplainEntry(book, nil, nil, nil, "lint", "k").Rules {
		got = append(got, r.Explorer)
	}
	want := []string{"https://first.example/x#/rules/go.errors.1", "https://second.example/x#/rules/go.errors.1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("linked at %q, want %q", got, want)
	}
}

func TestJoinOfOneBookIsThatBook(t *testing.T) {
	t.Parallel()
	b := model.Book{Rules: []model.Rule{{ID: "go.errors.1"}}}
	got, err := link.Join([]link.NamedBook{{Name: "base", Book: b}})
	if err != nil || !reflect.DeepEqual(got, b) {
		t.Errorf("got %+v, %v", got, err)
	}
}

// TestListsOfTwoBooksAddUp: banned imports two rulebooks name apart are no
// conflict where the tool's plugin says the option's members add, and are one
// where it says nothing, or both name one list another way.
func TestListsOfTwoBooksAddUp(t *testing.T) {
	t.Parallel()
	ban := func(id, list, pkg string) model.Book {
		return model.Book{Rules: []model.Rule{{ID: model.RuleID(id), Status: model.Active, Bindings: []model.Binding{{
			Tool: "lint-a", Key: "depguard", Severity: model.SeverityError,
			Options: map[string]any{"rules": map[string]any{list: map[string]any{"deny": []any{pkg}}}},
		}}}}}
	}
	for name, c := range map[string]struct {
		second    string
		adds      []string
		conflicts int
	}{
		"two lists":                   {"theirs", []string{"rules"}, 0},
		"two lists, no plugin's word": {"theirs", nil, 1},
		"one list two ways":           {"ours", []string{"rules"}, 1},
	} {
		joined, err := link.Join([]link.NamedBook{
			{Name: "first", Book: ban("go.x.1", "ours", "unsafe")},
			{Name: "second", Book: ban("go.x.1", c.second, "syscall")},
		})
		if err != nil {
			t.Fatal(err)
		}
		told := link.Told(joined, func(string, string) []string { return c.adds })
		if got := link.Conflicts(told, nil); len(got) != c.conflicts {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestJoinKeepsWhatEachBookLocks: the join names each book that locks, with its
// entries and lines of allow by what the join calls the rules, so that a later
// book's lock holds its own rule and not the first book's of the same id.
//
// Risk: a later rulebook's locked rule is locked under an id no rule has.
func TestJoinKeepsWhatEachBookLocks(t *testing.T) {
	t.Parallel()
	book := func(statement string, lock ...string) model.Book {
		b := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Statement: statement}}}
		if len(lock) > 0 {
			b.Identity.Lock, b.Identity.Allow = lock, []model.Allow{{Rule: "go.errors.1", Project: "billing"}}
		}
		return b
	}
	got, err := link.Join([]link.NamedBook{{Name: "base", Book: book("one")}, {Name: "web", Book: book("another", "go.errors.1", "subject:errors")}})
	if err != nil {
		t.Fatal(err)
	}
	want := []model.BookLock{{Rulebook: "web", Lock: []string{"web:go.errors.1", "subject:errors"}, Allow: []model.Allow{{Rule: "web:go.errors.1", Project: "billing"}}}}
	if !reflect.DeepEqual(got.Locks, want) {
		t.Errorf("the join locks %+v, want %+v", got.Locks, want)
	}
}

// A project that follows a base and a rulebook on it has the base's rule once,
// though the second writes where it was born. A changed level or value is
// another rule, as between any two rulebooks.
func TestJoinCountsABasesRuleOnce(t *testing.T) {
	t.Parallel()
	rule := model.Rule{ID: "go.errors.1", Statement: "same", Strength: "must"}
	taken := rule
	taken.From = "company"
	louder := taken
	louder.Level = "silent"
	softer := taken
	softer.Strength = "should"
	for name, row := range map[string]struct {
		over model.Rule
		want []model.RuleID
	}{
		"as the base has it": {taken, []model.RuleID{"go.errors.1"}},
		"another level":      {louder, []model.RuleID{"go.errors.1", "mine:go.errors.1"}},
		"another value":      {softer, []model.RuleID{"go.errors.1", "mine:go.errors.1"}},
	} {
		got, err := link.Join([]link.NamedBook{
			{Name: "company", Book: model.Book{Rules: []model.Rule{rule}}},
			{Name: "mine", Book: model.Book{Rules: []model.Rule{row.over}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var ids []model.RuleID
		for _, r := range got.Rules {
			ids = append(ids, r.ID)
		}
		if !reflect.DeepEqual(ids, row.want) {
			t.Errorf("%s: the rules are %v, want %v", name, ids, row.want)
		}
	}
}

// A release over a base marks the bindings it takes from the base, and the
// base's own release marks none. The two are one rule still, in either order.
func TestJoinTellsNoRuleApartByWhoseCheckItIs(t *testing.T) {
	t.Parallel()
	bound := func(taken bool, level model.Loudness) model.Book {
		return model.Book{Rules: []model.Rule{{ID: "go.errors.1", Level: level, Bindings: []model.Binding{{Tool: "gragas", Checker: "lint-a", Taken: taken}}}}}
	}
	for name, row := range map[string]struct {
		first, second model.Book
		want          []model.RuleID
	}{
		"the base first":             {bound(false, ""), bound(true, ""), []model.RuleID{"go.errors.1"}},
		"the rulebook over it first": {bound(true, ""), bound(false, ""), []model.RuleID{"go.errors.1"}},
		"another level":              {bound(false, ""), bound(true, "silent"), []model.RuleID{"go.errors.1", "second:go.errors.1"}},
	} {
		first, second := row.first.Rules[0].Bindings[0].Taken, row.second.Rules[0].Bindings[0].Taken
		got, err := link.Join([]link.NamedBook{{Name: "first", Book: row.first}, {Name: "second", Book: row.second}})
		if err != nil {
			t.Fatal(err)
		}
		var ids []model.RuleID
		for _, r := range got.Rules {
			ids = append(ids, r.ID)
		}
		if !reflect.DeepEqual(ids, row.want) {
			t.Errorf("%s: the rules are %v, want %v", name, ids, row.want)
		} else if len(ids) == 1 && (!reflect.DeepEqual(got.Rules[0].Books, []string{"first", "second"}) || got.Rules[0].Bindings[0].Taken != first) {
			t.Errorf("%s: the rule is of %v and taken %v, want the first book's", name, got.Rules[0].Books, got.Rules[0].Bindings[0].Taken)
		}
		if row.first.Rules[0].Bindings[0].Taken != first || row.second.Rules[0].Bindings[0].Taken != second {
			t.Errorf("%s: the join changed a book it was given", name)
		}
	}
}

// TestJoinKeepsWhatEachBookAsks: the join names each book that asks for fields
// of a line, with what it asks, so that a line is asked by its rules' books.
func TestJoinKeepsWhatEachBookAsks(t *testing.T) {
	t.Parallel()
	asks := func(f ...string) model.Book { return model.Book{Identity: model.RulebookIdentity{Require: f}} }
	got, err := link.Join([]link.NamedBook{{Name: "base", Book: asks()}, {Name: "web", Book: asks("owner")}, {Name: "sec", Book: asks("approved_by")}})
	if err != nil {
		t.Fatal(err)
	}
	want := []model.BookAsks{{Rulebook: "web", Require: []string{"owner"}}, {Rulebook: "sec", Require: []string{"approved_by"}}}
	if !reflect.DeepEqual(got.Asks, want) {
		t.Errorf("the join asks %+v, want %+v", got.Asks, want)
	}
}
