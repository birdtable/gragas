package link_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestBoundKeysAreThoseOfTheRulesThatCount: each key a binding of the tool
// names, with its rules, each once; a proposed or retired rule binds nothing.
// Risk: a list held back for a rule nobody holds to yet.
func TestBoundKeysAreThoseOfTheRulesThatCount(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, keys ...string) model.Rule {
		r := model.Rule{ID: id}
		for _, k := range keys {
			r.Bindings = append(r.Bindings, model.Binding{Tool: "lint-a", Key: k})
		}
		r.Bindings = append(r.Bindings, model.Binding{Tool: "lint-b", Key: "other"})
		return r
	}
	book := model.Book{Rules: []model.Rule{rule("a", "x", "x"), rule("b", "x"), rule("c", "proposed"), rule("d", "retired")}}
	held := []model.Held{{Rule: "a", Standing: model.StandingEnforced}, {Rule: "b", Standing: model.StandingEnforced},
		{Rule: "c", Standing: model.StandingProposed}, {Rule: "d", Standing: model.StandingRetired}}
	got := link.BoundKeys(book, held, "lint-a")
	if !slices.Equal(slices.Collect(maps.Keys(got)), []string{"x"}) || !slices.Equal(got["x"], []model.RuleID{"a", "b"}) {
		t.Errorf("bound %v", got)
	}
}
