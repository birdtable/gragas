package link_test

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// ovBook is the overlay "over" with the rules.
func ovBook(rules ...model.Rule) model.Book {
	return model.Book{Identity: model.RulebookIdentity{Name: "over"}, Rules: rules}
}

// ovDrops is the book with a standing exclusion of the rule by the overlay named by.
func ovDrops(b model.Book, by string, rule model.RuleID) model.Book {
	b.Exclusions = append(b.Exclusions, model.Exclusion{Overlay: by, Rule: rule, Number: 1, Decision: "drop"})
	return b
}

// TestTheChainOverAParentHoldsTheConflictsOfBothLayers: of every way an
// overlay's rule and its parent's can meet at one entry, the rules of each
// conflict the chain has.
//
// Risk: an overlay released over a parent it contradicts, or one refused over
// an entry that is the parent's own to settle.
func TestTheChainOverAParentHoldsTheConflictsOfBothLayers(t *testing.T) {
	t.Parallel()
	const src, conf = model.TargetSource, model.TargetConfig
	const errs, warns = model.SeverityError, model.SeverityWarning
	parent := func(rules ...model.Rule) model.Book {
		return model.Book{Identity: model.RulebookIdentity{Name: "base"}, Rules: rules}
	}
	hand := func(b model.Book) model.Book { b.Identity.HandWrittenPresets = []string{"lint"}; return b }
	lifted := ovDrops(ovBook(cfRule("a.o.1", chAt(src, errs))), "over", "a.b.1")
	lifted.Exclusions[0].Lifted = &model.Lifted{Decision: "back"}
	settled := ovBook(cfRule("a.o.1", chAt(src, errs)))
	settled.Rules[0].Relations = &model.Relations{Conflicts: []model.RuleID{"a.b.1"}}
	settled.Decisions = []model.Decision{{Slug: "d", Cites: &model.Cites{Bindings: []string{"a.o.1 lint k"}}}}
	two := parent(cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(conf, warns)))
	for _, c := range []struct {
		name         string
		book, parent model.Book
		want         []string
		winner       model.RuleID
	}{
		{"stated alike", ovBook(cfRule("a.o.1", chAt(src, errs))), parent(cfRule("a.b.1", chAt(src, errs))), nil, ""},
		{"stated otherwise", ovBook(cfRule("a.o.1", chAt(src, errs))), parent(cfRule("a.b.1", chAt(src, warns))), []string{"a.b.1 a.o.1"}, ""},
		{"the parent's is retired", ovBook(cfRule("a.o.1", chAt(src, errs))), parent(chOn(model.Retired, cfRule("a.b.1", chAt(src, warns)))), nil, ""},
		{"tightened", ovBook(cfRule("a.o.1", chTightens("a.b.1", chAt(src, errs)))), parent(cfRule("a.b.1", chAt(src, warns))), nil, ""},
		{"loosened", ovBook(cfRule("a.o.1", chTightens("a.b.1", chAt(src, warns)))), parent(cfRule("a.b.1", chAt(src, errs))), []string{"a.b.1 a.o.1"}, ""},
		{"excluded", ovDrops(ovBook(cfRule("a.o.1", chAt(src, errs))), "over", "a.b.1"), parent(cfRule("a.b.1", chAt(src, warns))), nil, ""},
		{"excluded by another overlay", ovDrops(ovBook(cfRule("a.o.1", chAt(src, errs))), "else", "a.b.1"), parent(cfRule("a.b.1", chAt(src, warns))), []string{"a.b.1 a.o.1"}, ""},
		{"an exclusion that was lifted", lifted, parent(cfRule("a.b.1", chAt(src, warns))), []string{"a.b.1 a.o.1"}, ""},
		{"settled by the overlay's decision", settled, parent(cfRule("a.b.1", chAt(src, warns))), []string{"a.b.1 a.o.1"}, "a.o.1"},
		{"the parent alone", ovBook(), two, []string{"a.b.1 a.b.2"}, ""},
		{"the parent alone, by hand", ovBook(), hand(two), nil, ""},
		{"the parent alone, by the overlay's hand", hand(ovBook()), two, []string{"a.b.1 a.b.2"}, ""},
		{"the parent alone, one tightened", ovBook(cfRule("a.o.1", chTightens("a.b.2", chAt(conf, errs)))), two, nil, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			var winner model.RuleID
			for _, x := range link.ChainOver(c.book, c.parent, nil).Conflicts {
				ids := cfIDs(x)
				got, winner = append(got, fmt.Sprint(ids)), x.Winner
			}
			var want []string
			for _, w := range c.want {
				want = append(want, "["+w+"]")
			}
			if !slices.Equal(got, want) || winner != c.winner {
				t.Errorf("conflicts %q won by %q, want %q won by %q", got, winner, want, c.winner)
			}
		})
	}
}

// TestTheChainOverAParentIsTheChainOfOneBook: of 300 overlays, two layers that
// write no settings by hand have the conflicts one book of the same rules has,
// at the same entries; a parent with nothing left of it changes nothing; and
// no rule the overlay excludes is in the effective book or a side of anything.
// Neither layer is changed by the reading.
//
// Risk: a conflict that is there in one book and lost where a layer lies
// between its sides.
func TestTheChainOverAParentIsTheChainOfOneBook(t *testing.T) {
	t.Parallel()
	entries := func(c model.Chain) []string {
		var out []string
		for _, x := range c.Conflicts {
			out = append(out, fmt.Sprint(x.Entry.Tool, " ", x.Entry.Key))
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	met := 0
	for seed := range 300 {
		r := rng(uint64(seed+1) * 2654435761)
		rules := func(part string) []model.Rule {
			var out []model.Rule
			for i := range 1 + r.n(4) {
				b := cfEntry(fmt.Sprintf("k%d", r.n(3)), r.n(2), []model.Severity{model.SeverityWarning, model.SeverityError}[r.n(2)])
				if part == "o" && r.n(3) == 0 {
					b.Tightens = model.RuleID(fmt.Sprintf("a.b.%d", 1+r.n(4)))
				}
				out = append(out, chOn([]model.Status{model.Active, model.Active, model.Trial, model.Retired}[r.n(4)], cfRule(fmt.Sprintf("%s.b.%d", part, i+1), b)))
			}
			return out
		}
		parent := model.Book{Identity: model.RulebookIdentity{Name: "base"}, Rules: rules("a")}
		book := ovBook(rules("o")...)
		gone := model.RuleID(fmt.Sprintf("a.b.%d", 1+r.n(4)))
		book = ovDrops(book, "over", gone)
		before := fmt.Sprintf("%#v %#v", book, parent)
		chain, whole := link.ChainOver(book, parent, nil), link.Effective(book, parent)
		if got, want := entries(chain), entries(link.ChainOf(whole, nil)); !slices.Equal(got, want) {
			t.Fatalf("seed %d: conflicts at %q, one book has them at %q", seed, got, want)
		}
		met += len(chain.Conflicts)
		if slices.ContainsFunc(whole.Rules, func(x model.Rule) bool { return x.ID == gone }) {
			t.Fatalf("seed %d: %s is excluded and in the effective book", seed, gone)
		}
		for _, x := range chain.Conflicts {
			if slices.Contains(cfIDs(x), string(gone)) {
				t.Fatalf("seed %d: %s is excluded and a side of %v", seed, gone, cfIDs(x))
			}
		}
		if got, want := link.ChainOver(book, model.Book{}, nil), link.ChainOf(book, nil); !reflect.DeepEqual(got, want) {
			t.Fatalf("seed %d: over no parent %+v, alone %+v", seed, got, want)
		}
		if after := fmt.Sprintf("%#v %#v", book, parent); after != before {
			t.Fatalf("seed %d: the reading changed a layer", seed)
		}
	}
	if met == 0 {
		t.Fatal("no overlay met its parent at an entry, so nothing was held")
	}
}
