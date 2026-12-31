package link_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestAcrossOrdersEachRuleByItsOwnRulebookOrBase: a rule renamed between two
// releases of the rulebook or base it was born in is one rule whichever way the
// move goes there. Risk: a move back under a release that goes forward is
// refused, or a move forward takes a new rule for the one that had its id.
func TestAcrossOrdersEachRuleByItsOwnRulebookOrBase(t *testing.T) {
	t.Parallel()
	release := func(name, version, base, at string) model.RulebookIdentity {
		out := model.RulebookIdentity{Name: name, Version: version}
		if base != "" {
			out.Base = &model.Base{Name: base, Version: at}
		}
		return out
	}
	// renamed is std.old and the rule that has its id among its old ones
	old := model.Rule{ID: "std.old", From: "base", Statement: "a", Books: []string{"one"}}
	renamed := model.Rule{ID: "std.new", From: "base", Statement: "a", Aliases: []model.RuleID{"std.old"}, Books: []string{"one"}}
	own := func(r model.Rule) model.Rule {
		r.From, r.Books = "", []string{"two"}
		return r
	}
	at := func(one, base, two string) []model.RulebookIdentity {
		return []model.RulebookIdentity{release("one", one, "base", base), release("two", two, "", "")}
	}
	// another is a new rule under the id renamed had before
	another := old
	another.Statement = "b"
	of := func(r model.Rule, books ...string) model.Rule {
		r.Books = books
		return r
	}
	onBase := func(one, two string) []model.RulebookIdentity {
		return []model.RulebookIdentity{release("one", "1.0.0", "base", one), release("two", "1.0.0", "base", two)}
	}
	for name, c := range map[string]struct {
		was, now []model.RulebookIdentity
		a, b     model.Rule
		same     bool
	}{
		"renamed going forward":            {was: at("1.0.0", "1.0.0", "1.0.0"), now: at("1.1.0", "1.1.0", "1.0.0"), a: old, b: renamed, same: true},
		"the base goes back":               {was: at("1.0.0", "1.1.0", "1.0.0"), now: at("1.1.0", "1.0.0", "1.0.0"), a: renamed, b: old, same: true},
		"the id is taken from the new":     {was: at("1.0.0", "1.0.0", "1.0.0"), now: at("1.1.0", "1.1.0", "1.0.0"), a: renamed, b: old},
		"the second goes back":             {was: at("1.0.0", "1.0.0", "1.1.0"), now: at("1.1.0", "1.1.0", "1.0.0"), a: own(renamed), b: own(old), same: true},
		"the first forward, second back":   {was: at("1.0.0", "1.0.0", "1.1.0"), now: at("1.1.0", "1.1.0", "1.0.0"), a: old, b: renamed, same: true},
		"one version has no order":         {was: at("1.0.0", "1.1.0", "1.0.0"), now: at("1.1.0", "01.0.0", "1.0.0"), a: renamed, b: old},
		"the same version keeps the order": {was: at("1.0.0", "1.0.0", "1.0.0"), now: at("1.0.0", "1.0.0", "1.0.0"), a: renamed, b: old},
		// two rulebooks of one pin on one base, at different versions
		"its own base goes back, another's stays":      {was: onBase("1.1.0", "1.1.0"), now: onBase("1.0.0", "1.1.0"), a: of(renamed, "one"), b: of(old, "one"), same: true},
		"its own base goes back, from the second":      {was: onBase("1.1.0", "1.1.0"), now: onBase("1.1.0", "1.0.0"), a: of(renamed, "two"), b: of(old, "two"), same: true},
		"its own base goes forward, another's back":    {was: onBase("1.1.0", "1.0.0"), now: onBase("1.0.0", "1.1.0"), a: of(renamed, "two"), b: of(old, "two")},
		"an old id of a rule gone, from the second":    {was: onBase("1.0.0", "1.1.0"), now: onBase("1.1.0", "1.0.0"), a: of(renamed, "two"), b: of(old, "two"), same: true},
		"the same, its base going forward":             {was: onBase("1.1.0", "1.0.0"), now: onBase("1.0.0", "1.1.0"), a: of(renamed, "two"), b: of(another, "two")},
		"a shared rule splits, its rulebook goes back": {was: onBase("1.0.0", "1.1.0"), now: onBase("1.0.0", "1.0.0"), a: of(renamed, "one", "two"), b: of(old, "two"), same: true},
	} {
		if got := link.Across(c.was, c.now)(c.a, c.b); got != c.same {
			t.Errorf("%s: same is %v, want %v", name, got, c.same)
		}
	}
}
