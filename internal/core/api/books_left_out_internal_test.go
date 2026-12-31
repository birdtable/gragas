package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// twoApart is a book of two rules that set one setting two ways, each followed
// from the rulebooks of books.
func twoApart(books ...[]string) model.Book {
	set := func(id model.RuleID, of []string, value bool) model.Rule {
		return model.Rule{ID: id, Books: of, Status: model.Active, Strength: "must", Scope: &model.RuleScope{Parts: []string{"std"}}, Bindings: []model.Binding{{Tool: "standin", Target: "source", Key: "a", Value: value}}}
	}
	return model.Book{Rules: []model.Rule{set("std.errors.9", books[0], true), set("second:std.errors.9", books[1], false)}}
}

func secondLeftOut() []plugin.RuleLeftOut {
	return []plugin.RuleLeftOut{{Rule: "second:std.errors.9"}}
}

// TestOneRulebookAloneKeepsWhatItLeavesOut: two rules of one rulebook that set
// a setting two ways are the rulebook's to mend, whatever is left out.
func TestOneRulebookAloneKeepsWhatItLeavesOut(t *testing.T) {
	t.Parallel()
	got := settledByLeftOut(twoApart(nil, nil), goneOf(secondLeftOut(), func(model.Rule) bool { return true }))
	if len(got.Rules[1].Bindings) != 1 {
		t.Errorf("the rule left out binds %+v", got.Rules[1].Bindings)
	}
}

// TestThePlaceFillIsOfTheChainTheProjectHas: the chain a config is compared
// with the release by holds the rule that stays, its pair left out.
func TestThePlaceFillIsOfTheChainTheProjectHas(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	p := pluginTools{book: twoApart([]string{"fixture-parent"}, []string{"second"}), show: func(s string) string { return s }, pinOut: secondLeftOut()}
	fill, _ := p.placeFillOf(t.Context(), AuditPlugins{Plugins: w.Ports().Plugins, Root: "/repo"}, &pinnedRelease{})
	stays := p.book.Rules[0]
	if fill == nil || fill.unchained != nil || fill.chain.Withholds(stays.Bindings[0].Ref(stays.ID)) {
		t.Fatalf("the fill is %+v: %s is left out of its chain", fill, stays.ID)
	}
}

// TestARuleLeftOutOfSomeFoldersStays: a line of some folders leaves the rule in
// the others, so it is not gone.
func TestARuleLeftOutOfSomeFoldersStays(t *testing.T) {
	t.Parallel()
	gone := goneOf([]plugin.RuleLeftOut{{Rule: "second:std.errors.9", Folders: []string{"sub"}}}, func(model.Rule) bool { return true })
	if r := twoApart(nil, nil).Rules[1]; gone(r) {
		t.Errorf("%s is gone", r.ID)
	}
}

// TestTheSettingsOfARuleThatStaysAreRead: the settings a move compares hold the
// rule that stays, its pair left out.
func TestTheSettingsOfARuleThatStaysAreRead(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	book := twoApart([]string{"fixture-parent"}, []string{"second"})
	read := settingsRead{plugins: w.Ports().Plugins, root: "/repo", tools: []string{"standin"}, targets: map[string][]plugin.Target{"standin": {"source"}}}
	booked := projectBooked{book: book, units: []unit{{dir: ".", scope: project.ScopeFrom([]string{"part:std"})}}}
	// the list is the read's, or the caller's with its own book
	for name, c := range map[string]struct{ reads, books []plugin.RuleLeftOut }{
		"the read says": {reads: secondLeftOut()},
		"the book says": {books: secondLeftOut()},
	} {
		read.leftOut, booked.leftOut = c.reads, c.books
		got, err := read.of(t.Context(), booked)
		if _, held := got[project.WaitEntry{Rule: "std.errors.9", Tool: "standin", Target: "source", Key: "a"}]; err != nil || !held {
			t.Errorf("%s: the settings are %+v, %v", name, got, err)
		}
	}
}

// TestTheRuleLeftOutIsBoundNoMoreWhereTheChainFindsAPair: the pair is found as
// the chain finds it, by tool and key, and by target only for a tool whose
// presets are written by hand. A binding is dropped only where the two differ.
// Risk: a rule left out still holds the other out of force.
func TestTheRuleLeftOutIsBoundNoMoreWhereTheChainFindsAPair(t *testing.T) {
	t.Parallel()
	const first, second = model.RuleID("std.errors.9"), model.RuleID("second:std.errors.9")
	other := func(b *model.Book) { b.Rules[1].Bindings[0].Target = "test" }
	for name, c := range map[string]struct {
		edit func(b *model.Book)
		gone model.RuleID
		left int
	}{
		"another target, the second gone": {edit: other, gone: second},
		"another target, the first gone":  {edit: other, gone: first},
		"another target, written by hand": {edit: func(b *model.Book) {
			other(b)
			b.Identity.HandWrittenPresets = []string{"standin"}
		}, gone: second, left: 1},
		"filled from other places": {edit: func(b *model.Book) {
			b.Rules[1].Bindings[0].Value = true
			b.Rules[0].Bindings[0].Fills = map[string]any{"value": "one"}
			b.Rules[1].Bindings[0].Fills = map[string]any{"value": "two"}
		}, gone: second},
		"set alike": {edit: func(b *model.Book) { b.Rules[1].Bindings[0].Value = true }, gone: second, left: 1},
	} {
		book := twoApart([]string{"fixture-parent"}, []string{"second"})
		c.edit(&book)
		got := settledByLeftOut(book, func(r model.Rule) bool { return r.ID == c.gone })
		for _, r := range got.Rules {
			if want := 1; r.ID == c.gone && len(r.Bindings) != c.left || r.ID != c.gone && len(r.Bindings) != want {
				t.Errorf("%s: %s binds %+v", name, r.ID, r.Bindings)
			}
		}
	}
}
