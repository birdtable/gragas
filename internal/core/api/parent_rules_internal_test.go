package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// overlayOf is an overlay name that extends parent, with rules.
func overlayOf(name, parent string, rules ...model.Rule) model.Book {
	id := model.RulebookIdentity{Name: name}
	if parent != "" {
		id.Kind, id.Extends = model.KindOverlay, &model.Extends{Rulebook: parent}
	}
	return model.Book{Identity: id, Rules: rules}
}

// booksHeld reads the books held, by rulebook name.
func booksHeld(held map[string]model.Book) releaseReader {
	return func(pin pinned) (model.Book, bool) {
		b, ok := held[pin.rulebook]
		return b, ok
	}
}

func active(ids ...model.RuleID) []model.Rule {
	out := make([]model.Rule, len(ids))
	for i, id := range ids {
		out[i] = model.Rule{ID: id, Status: model.Active}
	}
	return out
}

// Planted failure: an excluded or retired rule counted as not judged, a chain
// read one release deep, or a number for a release that was not read.
func TestTheParentsUnjudgedRulesAreThoseInForceHere(t *testing.T) {
	t.Parallel()
	mid := overlayOf("mid", "root", append(active("a.b.1"), model.Rule{ID: "a.b.2", Status: model.Trial},
		model.Rule{ID: "a.b.3", Status: model.Retired}, model.Rule{ID: "a.b.4", Status: model.Proposed})...)
	mid.Exclusions = []model.Exclusion{{Overlay: "mid", Rule: "r.b.2"}}
	held := map[string]model.Book{"mid": mid, "root": overlayOf("root", "", active("r.b.1", "r.b.2")...)}
	excluding := overlayOf("child", "mid")
	excluding.Exclusions = []model.Exclusion{{Overlay: "child", Rule: "a.b.2"}}
	row := func(name string, n int) model.UnjudgedRulebook {
		return model.UnjudgedRulebook{Rulebook: name, As: model.UnjudgedParent, Rules: n}
	}
	for name, c := range map[string]struct {
		book model.Book
		held map[string]model.Book
		want []model.UnjudgedRulebook
	}{
		"no parent":         {overlayOf("child", ""), held, nil},
		"a chain of two":    {overlayOf("child", "mid"), held, []model.UnjudgedRulebook{row("mid", 2), row("root", 1)}},
		"an excluded rule":  {excluding, held, []model.UnjudgedRulebook{row("mid", 1), row("root", 1)}},
		"a rule of its own": {overlayOf("child", "mid", active("a.b.1")...), held, []model.UnjudgedRulebook{row("mid", 1), row("root", 1)}},
		"the second release missing": {overlayOf("child", "mid"), map[string]model.Book{"mid": mid},
			[]model.UnjudgedRulebook{row("mid", 2), {Rulebook: "root", As: model.UnjudgedParent}}},
	} {
		if got := parentsUnjudged(c.book, booksHeld(c.held)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

// Planted failure: an import one of whose parts the rulebook does not carry
// said nowhere, or one not at hand passed over.
func TestAnImportsRulesNotCarriedAreCounted(t *testing.T) {
	t.Parallel()
	book := overlayOf("child", "", model.Rule{ID: "a.x.1", Origin: model.Imported, Status: model.Active})
	book.Identity.Imports = []model.Import{
		{Rulebook: "half", Parts: []string{"a", "b"}}, {Rulebook: "whole", Parts: []string{"a"}}, {Rulebook: "gone", Parts: []string{"c"}},
	}
	held := map[string]model.Book{
		"half":  overlayOf("half", "", active("a.x.1", "b.x.1", "z.x.1")...),
		"whole": overlayOf("whole", "", active("a.x.1")...),
	}
	want := []model.UnjudgedRulebook{{Rulebook: "half", As: model.UnjudgedImport, Rules: 1}, {Rulebook: "gone", As: model.UnjudgedImport}}
	if got := importsUnjudged(book, booksHeld(held)); !slices.Equal(got, want) {
		t.Errorf("counted %+v, want %+v", got, want)
	}
}

// TestARuleANearerLayerReplacesIsNotCounted: a binding that tightens another
// rulebook's rule takes its entry's place, so a rule all of whose bindings are
// replaced is judged in the tighter form. Planted failure: such a rule counted
// as not judged, or one with a binding left, or with none, left out. An
// import's excluded rule is not counted either.
func TestARuleANearerLayerReplacesIsNotCounted(t *testing.T) {
	t.Parallel()
	bound := func(id model.RuleID, keys ...string) model.Rule {
		r := active(id)[0]
		for _, k := range keys {
			r.Bindings = append(r.Bindings, model.Binding{Tool: "linter", Key: k})
		}
		return r
	}
	far := []model.Rule{bound("a.x.1", "one"), bound("a.x.2", "one", "two"), bound("a.x.3")}
	tighter := active("b.y.1")[0]
	for _, id := range []model.RuleID{"a.x.1", "a.x.2", "a.x.3"} {
		tighter.Bindings = append(tighter.Bindings, model.Binding{Tool: "linter", Key: "one", Tightens: id})
	}
	overlay := overlayOf("team", "root", tighter)
	if got, want := parentsUnjudged(overlay, booksHeld(map[string]model.Book{"root": overlayOf("root", "", far...)})),
		[]model.UnjudgedRulebook{{Rulebook: "root", As: model.UnjudgedParent, Rules: 2}}; !slices.Equal(got, want) {
		t.Errorf("parent: %+v, want %+v", got, want)
	}

	trying := tighter
	trying.Status = model.Trial
	onTrial := bound("a.x.4", "one")
	onTrial.Status = model.Trial
	trying.Bindings = append(slices.Clone(trying.Bindings), model.Binding{Tool: "linter", Key: "one", Tightens: "a.x.4"})
	root := overlayOf("root", "", append(slices.Clone(far), onTrial)...)
	if got, want := parentsUnjudged(overlayOf("team", "root", trying), booksHeld(map[string]model.Book{"root": root})),
		[]model.UnjudgedRulebook{{Rulebook: "root", As: model.UnjudgedParent, Rules: 3}}; !slices.Equal(got, want) {
		t.Errorf("on trial: %+v, want the active rules and not the trial one: %+v", got, want)
	}

	importer := overlayOf("team", "", tighter)
	importer.Identity.Imports = []model.Import{{Rulebook: "lib", Version: "1.0.0", Parts: []string{"a"}}}
	importer.Exclusions = []model.Exclusion{{Rule: "a.x.3", Overlay: "team"}}
	if got, want := importsUnjudged(importer, booksHeld(map[string]model.Book{"lib": overlayOf("lib", "", far...)})),
		[]model.UnjudgedRulebook{{Rulebook: "lib", As: model.UnjudgedImport, Rules: 1}}; !slices.Equal(got, want) {
		t.Errorf("import: %+v, want %+v", got, want)
	}
}
