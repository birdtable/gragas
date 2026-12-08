package lifecycle_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

func addPair(n int) model.AddPair {
	return model.AddPair{ID: "go.errors.9", Number: n, Target: "config", Good: "g.yaml", Bad: "b.yaml", Files: files()}
}

// TestRulePairListsOnePairAndASecondRunHasNothingToDo: the plan adds one
// record to the rule's pairs and one history entry, the next free number
// passes over the folders already there, and the same pair again plans
// nothing. Risk: a pair written twice, or a number that lands on a folder an
// earlier hand left unlisted.
func TestRulePairListsOnePairAndASecondRunHasNothingToDo(t *testing.T) {
	t.Parallel()
	book := ready(model.Must, model.Proposed)
	req := addPair(0)
	req.Taken = []int{1, 4}
	p, err := lifecycle.PlanRulePair(book, req, moment())
	if err != nil || len(p.Delta.Changes) != 1 || p.Record.Kind != "pair" {
		t.Fatalf("plan = %+v, err = %v", p, err)
	}
	if c := p.Delta.Changes[0]; c.Field != "pairs{}" || c.After != "number: 5\ntarget: config" {
		t.Errorf("change = %+v, want pair 5, one past the folder 4", c)
	}
	listed := ready(model.Must, model.Proposed, func(r *model.Rule) {
		r.Pairs = append(r.Pairs, model.Pair{Number: 5, Target: "config"})
	})
	again, err := lifecycle.PlanRulePair(listed, addPair(5), moment())
	if err != nil || len(again.Delta.Changes) != 0 {
		t.Errorf("the same pair again plans %+v (%v), want nothing", again.Delta, err)
	}
	other := addPair(5)
	other.Target = "source"
	if _, err := lifecycle.PlanRulePair(listed, other, moment()); !strings.Contains(refusalOf(t, err).Msg, "pair 5") {
		t.Error("a listed number as another target is not refused naming the pair")
	}
}

// TestRulePairRefusesWhatTakesNoPair: a retired or imported rule, a target
// that is none, a negative number and a rule that is not there are each
// refused with a hint. Risk: a pair written into a rule the rulebook does not
// own.
func TestRulePairRefusesWhatTakesNoPair(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		book model.Book
		req  model.AddPair
	}{
		"retired":  {ready(model.Must, model.Retired), addPair(0)},
		"imported": {ready(model.Must, model.Active, func(r *model.Rule) { r.Origin = model.Imported }), addPair(0)},
		"target":   {ready(model.Must, model.Proposed), func() model.AddPair { r := addPair(0); r.Target = "nowhere"; return r }()},
		"number":   {ready(model.Must, model.Proposed), addPair(-1)},
		"missing":  {ready(model.Must, model.Proposed), func() model.AddPair { r := addPair(0); r.ID = "go.errors.77"; return r }()},
	} {
		_, err := lifecycle.PlanRulePair(c.book, c.req, moment())
		if err == nil {
			t.Errorf("%s: planned, want a refusal", name)
			continue
		}
		if r := refusalOf(t, err); r.Hint == "" {
			t.Errorf("%s: refusal %+v has no hint", name, r)
		}
	}
}

// TestNextPairPassesOverListedAndTakenNumbers. Risk: a new pair's folder
// written over one that holds another pair's files.
func TestNextPairPassesOverListedAndTakenNumbers(t *testing.T) {
	t.Parallel()
	rule := model.Rule{Pairs: []model.Pair{{Number: 2}, {Number: 7}}}
	for _, c := range []struct {
		taken []int
		want  int
	}{{nil, 8}, {[]int{3}, 8}, {[]int{9}, 10}} {
		if got := lifecycle.NextPair(rule, c.taken); got != c.want {
			t.Errorf("NextPair(taken %v) = %d, want %d", c.taken, got, c.want)
		}
	}
	if got := lifecycle.NextPair(model.Rule{}, nil); got != 1 {
		t.Errorf("NextPair of a rule with none = %d, want 1", got)
	}
}

// TestABindingsPairPathNeedsItsPair: a pair path with no pair is refused, and
// an in-place rebind of hand-written options cannot add a pair. Risk: a path
// prove cannot place, written into the rules file.
func TestABindingsPairPathNeedsItsPair(t *testing.T) {
	t.Parallel()
	b := lintBinding(model.SeverityError)
	b.PairPath = "src/bad.go"
	_, err := lifecycle.PlanBind(ready(model.Must, model.Proposed), model.BindRule{ID: "go.errors.9", Binding: b, Files: files()}, moment())
	if r := refusalOf(t, err); !strings.Contains(r.Msg, "pair path") || !strings.Contains(r.Hint, "--pair") {
		t.Errorf("refusal %+v, want one naming the pair path and --pair", r)
	}
	nested := lintBinding(model.SeverityWarning)
	nested.Options = map[string]any{"ignore": map[string]any{"tests": []any{"a"}}}
	book := ready(model.Must, model.Proposed, func(r *model.Rule) { r.Bindings = []model.Binding{nested} })
	one := 1
	req := model.RebindRule{ID: "go.errors.9", Tool: "lint-a", Target: "config", Key: "wrap-errors", Pair: &one, Files: files()}
	hand, err := lifecycle.PlanRebind(book, req, moment())
	if err != nil || len(hand.Delta.Changes) != 1 {
		t.Fatalf("rebind --pair 1 on hand-written options plans %+v (%v), want one change in place", hand.Delta, err)
	}
	if c := hand.Delta.Changes[0]; strings.Contains(c.Before, "pair") || !strings.Contains(c.After, "pair: 1\n") || strings.Contains(c.After, "ignore") {
		t.Errorf("the change %+v, want the record gaining pair: 1 and no options in either", c)
	}
	taken := ready(model.Must, model.Proposed, func(r *model.Rule) {
		held := nested
		held.Pair = 1
		r.Bindings = []model.Binding{held}
	})
	zero := 0
	out := model.RebindRule{ID: "go.errors.9", Tool: "lint-a", Target: "config", Key: "wrap-errors", Pair: &zero, Files: files()}
	if _, err := lifecycle.PlanRebind(taken, out, moment()); !strings.Contains(refusalOf(t, err).Msg, "take out its pair") {
		t.Errorf("a pair taken out of hand-written options is not refused naming it: %v", err)
	}
	plain := ready(model.Must, model.Proposed, func(r *model.Rule) { r.Bindings = []model.Binding{lintBinding(model.SeverityWarning)} })
	p, err := lifecycle.PlanRebind(plain, req, moment())
	if err != nil || len(p.Delta.Changes) != 2 || !strings.Contains(p.Delta.Changes[1].After, "pair: 1\n") {
		t.Errorf("rebind --pair 1 plans %+v (%v), want the record with pair: 1", p.Delta, err)
	}
}
