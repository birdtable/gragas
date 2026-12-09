package link_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// mapBinding is a binding of the tool lint-a at key with value v and severity s.
func mapBinding(key string, v any, s model.Severity) model.Binding {
	return model.Binding{Tool: "lint-a", Target: model.TargetType("file"), Key: key, Value: v, Severity: s, Rung: 1, RunPoint: model.RunPoint("commit")}
}

// TestMapMarkComparesTheBindingsOfTheTwoRulesAndSaysWhereItCannot: a binding
// dropped or ranked lower is weaker whatever else is unknown, one added or
// ranked higher is tighter, a change of options, rung or run point or a value
// no plugin ranks leaves the declared mark to decide. Risk: a release map that
// calls a weaker rule the same, and a switch that loses a check unseen (S28).
func TestMapMarkComparesTheBindingsOfTheTwoRulesAndSaysWhereItCannot(t *testing.T) {
	t.Parallel()
	sc := scale{off: []any{false}, order: []any{"warn", "strict"}}.rank()
	rankFor := func(tool string) link.Rank {
		if tool == "lint-a" {
			return sc
		}
		return nil
	}
	e := model.SeverityError
	a := mapBinding("a", "warn", e)
	b := mapBinding("b", "warn", e)
	withOptions := a
	withOptions.Options = map[string]any{"depth": 2}
	otherRung := a
	otherRung.Rung = 2
	for _, tc := range []struct {
		name          string
		left, arrived []model.Binding
		want          model.MapMark
		ok            bool
	}{
		{"same", []model.Binding{a, b}, []model.Binding{b, a}, model.MapSame, true},
		{"a binding dropped", []model.Binding{a, b}, []model.Binding{a}, model.MapWeaker, true},
		{"a binding added", []model.Binding{a}, []model.Binding{a, b}, model.MapTighter, true},
		{"a value ranked higher", []model.Binding{a}, []model.Binding{mapBinding("a", "strict", e)}, model.MapTighter, true},
		{"a value ranked lower", []model.Binding{mapBinding("a", "strict", e)}, []model.Binding{a}, model.MapWeaker, true},
		{"turned off", []model.Binding{a}, []model.Binding{mapBinding("a", false, e)}, model.MapWeaker, true},
		{"a lower severity", []model.Binding{a}, []model.Binding{mapBinding("a", "warn", model.SeverityWarning)}, model.MapWeaker, true},
		{"a higher severity", []model.Binding{mapBinding("a", "warn", model.SeverityInfo)}, []model.Binding{a}, model.MapTighter, true},
		{"a value off the scale", []model.Binding{a}, []model.Binding{mapBinding("a", "elsewhere", e)}, "", false},
		{"other options", []model.Binding{a}, []model.Binding{withOptions}, "", false},
		{"another rung", []model.Binding{a}, []model.Binding{otherRung}, "", false},
		{"weaker beats unknown", []model.Binding{a, b}, []model.Binding{withOptions}, model.MapWeaker, true},
		{"unknown beats tighter", []model.Binding{a}, []model.Binding{withOptions, b}, "", false},
		{"no bindings", nil, nil, "", false},
		{"an off binding on the left is skipped", []model.Binding{a, mapBinding("b", "warn", model.SeverityOff)}, []model.Binding{a}, model.MapSame, true},
		{"an off binding on the arrival is skipped", []model.Binding{a}, []model.Binding{a, mapBinding("b", "warn", model.SeverityOff)}, model.MapSame, true},
		{"only off bindings hold none", []model.Binding{mapBinding("a", "warn", model.SeverityOff)}, []model.Binding{mapBinding("a", "strict", model.SeverityOff)}, "", false},
	} {
		got, ok := link.MapMark(rankFor, tc.left, tc.arrived)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s: MapMark = %q, %v; want %q, %v", tc.name, got, ok, tc.want, tc.ok)
		}
	}
	if got, ok := link.MapMark(nil, []model.Binding{a}, []model.Binding{mapBinding("a", "strict", e)}); ok {
		t.Errorf("a value change with no plugin to rank it is marked %q", got)
	}
}

// TestMapMarkReadTheOtherWayIsTheOppositeMark: for generated pairs of rules,
// where the map from the rule left marks the same or tighter, the map back
// from the arrival marks the same or weaker, and the order of the bindings
// never changes a mark. It is a property of S28's
// direction, not a merge: each direction stays its own map. Risk: a mark that
// depends on the order of the bindings, or a comparison that is not one.
func TestMapMarkReadTheOtherWayIsTheOppositeMark(t *testing.T) {
	t.Parallel()
	sc := scale{off: []any{false}, order: []any{"warn", "strict"}}.rank()
	rankFor := func(string) link.Rank { return sc }
	values := []any{"warn", "strict", false, "elsewhere"}
	sevs := []model.Severity{model.SeverityError, model.SeverityWarning, model.SeverityInfo}
	keys := []string{"a", "b", "c"}
	opposite := map[model.MapMark]model.MapMark{model.MapSame: model.MapSame, model.MapTighter: model.MapWeaker, model.MapWeaker: model.MapTighter}
	r := rng(0x9e3779b97f4a7c15)
	gen := func() []model.Binding {
		var out []model.Binding
		for _, k := range keys {
			if r.n(3) > 0 {
				out = append(out, mapBinding(k, values[r.n(len(values))], sevs[r.n(len(sevs))]))
			}
		}
		return out
	}
	for i := range 2000 {
		left, arrived := gen(), gen()
		there, okThere := link.MapMark(rankFor, left, arrived)
		back, okBack := link.MapMark(rankFor, arrived, left)
		if okThere && there != model.MapWeaker && (!okBack || back != opposite[there]) {
			t.Fatalf("case %d: %v to %v is %q, and back is %q, %v", i, left, arrived, there, back, okBack)
		}
		reversed := make([]model.Binding, len(arrived))
		for j, b := range arrived {
			reversed[len(arrived)-1-j] = b
		}
		if again, ok := link.MapMark(rankFor, left, reversed); again != there || ok != okThere {
			t.Fatalf("case %d: the order of the arrival's bindings changed the mark from %q to %q", i, there, again)
		}
	}
}

// TestGuessPicksTheRuleSharingTheMostBindings: with no rule map, the rule
// left is matched to the arrived rule whose bindings share the most tool,
// target and key pairs with its own, the first on a tie, and marked as
// MapMark marks the two; an off binding shares nothing, and no shared
// binding is no guess. Risk: a guess that picks a rule checking something
// else, so a waiver is re-keyed onto it.
func TestGuessPicksTheRuleSharingTheMostBindings(t *testing.T) {
	t.Parallel()
	sc := scale{off: []any{false}, order: []any{"warn", "strict"}}.rank()
	rankFor := func(string) link.Rank { return sc }
	e := model.SeverityError
	rule := func(id string, bs ...model.Binding) model.Rule { return model.Rule{ID: model.RuleID(id), Bindings: bs} }
	a, b, c := mapBinding("a", "warn", e), mapBinding("b", "warn", e), mapBinding("c", "warn", e)
	left := rule("l.1", a, b)
	for _, tc := range []struct {
		name    string
		arrived []model.Rule
		want    model.RuleID
		mark    model.MapMark
		ok      bool
	}{
		{"the most shared", []model.Rule{rule("g.1", a, c), rule("g.2", a, b)}, "g.2", model.MapSame, true},
		{"the first on a tie", []model.Rule{rule("g.1", a), rule("g.2", b)}, "g.1", model.MapWeaker, true},
		{"tighter", []model.Rule{rule("g.1", a, mapBinding("b", "strict", e))}, "g.1", model.MapTighter, true},
		{"an off binding shares nothing", []model.Rule{rule("g.1", mapBinding("a", "warn", model.SeverityOff)), rule("g.2", c)}, "", "", false},
		{"another tool shares nothing", []model.Rule{rule("g.1", model.Binding{Tool: "lint-b", Target: a.Target, Key: "a", Value: "warn", Severity: e})}, "", "", false},
		{"nothing arrived", nil, "", "", false},
	} {
		id, mark, ok := link.Guess(rankFor, left, tc.arrived)
		if id != tc.want || mark != tc.mark || ok != tc.ok {
			t.Errorf("%s: Guess = %q, %q, %v; want %q, %q, %v", tc.name, id, mark, ok, tc.want, tc.mark, tc.ok)
		}
	}
}
