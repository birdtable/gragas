package link_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

type opts = map[string]any

func TestJoinOptions(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		in    []opts
		want  opts
		clash string
	}{
		"none":                     {[]opts{nil, nil}, opts{}, ""},
		"none beside an empty one": {[]opts{nil, {}}, opts{}, ""},
		"none beside some":         {[]opts{nil, {"a": 1}}, nil, "a"},
		"two keys":                 {[]opts{{"a": 1}, {"b": 2}}, nil, "a"},
		"one key more":             {[]opts{{"a": 1}, {"a": 1, "b": 2}}, nil, "b"},
		"two lists, each under a name of its own": {[]opts{{"rules": opts{"x": opts{"a": 1}}}, {"rules": opts{"y": opts{"a": 2}}}}, opts{"rules": opts{"x": opts{"a": 1}, "y": opts{"a": 2}}}, ""},
		"an empty object beside a filled one":     {[]opts{{"rules": opts{}}, {"rules": opts{"x": 1}}}, nil, "rules"},
		"a filled one beside an empty object":     {[]opts{{"rules": opts{"x": 1}}, {"rules": opts{}}}, nil, "rules"},
		"two empty objects":                       {[]opts{{"rules": opts{}}, {"rules": opts{}}}, opts{"rules": opts{}}, ""},
		"members of an option not listed":         {[]opts{{"ignore": opts{"string": true}}, {"ignore": opts{"number": true}}}, nil, "ignore"},
		"one name with the same content":          {[]opts{{"rules": opts{"x": opts{"a": 1}}}, {"rules": opts{"x": opts{"a": 1}}}}, opts{"rules": opts{"x": opts{"a": 1}}}, ""},
		"one name where a side holds a key more":  {[]opts{{"rules": opts{"x": opts{"a": 1}}}, {"rules": opts{"x": opts{"a": 1, "b": 2}}}}, nil, "rules.x"},
		"one value twice":                         {[]opts{{"l": []any{"a"}}, {"l": []any{"a"}}}, opts{"l": []any{"a"}}, ""},
		"a whole number two ways":                 {[]opts{{"n": 2}, {"n": 2.0}}, opts{"n": 2}, ""},
		"two values":                              {[]opts{{"rules": opts{"a": 1}}, {"rules": opts{"a": 2}}}, nil, "rules.a"},
		"two lists":                               {[]opts{{"l": []any{"a"}}, {"l": []any{"b"}}}, nil, "l"},
		"an object and a value":                   {[]opts{{"rules": opts{}}, {"rules": true}}, nil, "rules"},
		"a value and an object":                   {[]opts{{"rules": true}, {"rules": opts{}}}, nil, "rules"},
		"the third against a pair":                {[]opts{{"rules": opts{"x": 1}}, {"rules": opts{"y": 1}}, {"rules": opts{"x": 2}}}, nil, "rules.x"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, clash := link.JoinOptions("golangci-lint", "depguard", c.in...)
			if clash != c.clash || !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v and %q, want %v and %q", got, clash, c.want, c.clash)
			}
		})
	}
}

// TestJoinOptionsChangesNoArgument: the join writes into objects of its own.
func TestJoinOptionsChangesNoArgument(t *testing.T) {
	t.Parallel()
	a, b := opts{"rules": opts{"a": 1}}, opts{"rules": opts{"b": 2}}
	link.JoinOptions("golangci-lint", "depguard", a, b)
	if !reflect.DeepEqual(a, opts{"rules": opts{"a": 1}}) || !reflect.DeepEqual(b, opts{"rules": opts{"b": 2}}) {
		t.Errorf("the arguments are now %v and %v", a, b)
	}
}

// TestTheBindingsOfOneEntryAreJoined: options that join make no conflict and
// ship as one entry with every rule, a trial rule's new member among them; two
// values of one key, and a trial rule that brings another key or another value
// of a member, are the conflict.
func TestTheBindingsOfOneEntryAreJoined(t *testing.T) {
	t.Parallel()
	bound := func(id string, status model.Status, o opts) model.Rule {
		b := dgEntry(model.SeverityError)
		b.Options = o
		r := cfRule(id, b)
		r.Status = status
		return r
	}
	list := func(name string) opts { return opts{"rules": opts{name: 1}} }
	for name, c := range map[string]struct {
		rules    []model.Rule
		conflict bool
		want     opts
		holds    []model.RuleID
	}{
		"two active": {
			[]model.Rule{bound("a.b.1", model.Active, list("x")), bound("a.b.2", model.Active, list("y"))},
			false, opts{"rules": opts{"x": 1, "y": 1}}, []model.RuleID{"a.b.1", "a.b.2"},
		},
		"one with options and one with none": {
			[]model.Rule{bound("a.b.1", model.Active, opts{"includes": []any{"G112", "G114"}}), bound("a.b.2", model.Active, nil)},
			true, nil, nil,
		},
		"two values": {
			[]model.Rule{bound("a.b.1", model.Active, opts{"x": 1}), bound("a.b.2", model.Active, opts{"x": 2})},
			true, nil, nil,
		},
		"a trial with a member of a new name": {
			[]model.Rule{bound("a.b.1", model.Active, list("x")), bound("a.b.2", model.Trial, list("y"))},
			false, opts{"rules": opts{"x": 1, "y": 1}}, []model.RuleID{"a.b.1", "a.b.2"},
		},
		"a trial with another value of a name": {
			[]model.Rule{bound("a.b.1", model.Active, list("x")), bound("a.b.2", model.Trial, opts{"rules": opts{"x": 2}})},
			true, opts{"rules": opts{"x": 1}}, []model.RuleID{"a.b.1"},
		},
		"a trial with another key": {
			[]model.Rule{bound("a.b.1", model.Active, opts{"x": 1}), bound("a.b.2", model.Trial, opts{"x": 1, "y": 2})},
			true, opts{"x": 1}, []model.RuleID{"a.b.1"},
		},
		"a trial with a member of an option that may exempt": {
			[]model.Rule{bound("a.b.1", model.Active, opts{"ignore": opts{"string": true}}), bound("a.b.2", model.Trial, opts{"ignore": opts{"number": true}})},
			true, opts{"ignore": opts{"string": true}}, []model.RuleID{"a.b.1"},
		},
		"a trial with a list beside an empty object": {
			[]model.Rule{bound("a.b.1", model.Active, opts{"rules": opts{}}), bound("a.b.2", model.Trial, list("y"))},
			true, opts{"rules": opts{}}, []model.RuleID{"a.b.1"},
		},
		"a trial that adds nothing": {
			[]model.Rule{bound("a.b.1", model.Active, list("x")), bound("a.b.2", model.Active, list("y")), bound("a.b.3", model.Trial, list("x"))},
			false, opts{"rules": opts{"x": 1, "y": 1}}, []model.RuleID{"a.b.1", "a.b.2", "a.b.3"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := model.Book{Rules: c.rules}
			chain := link.ChainOf(book, nil)
			if got := len(chain.Conflicts) > 0; got != c.conflict {
				t.Fatalf("conflict %v, want %v: %+v", got, c.conflict, chain.Conflicts)
			}
			entries, _ := link.Shippable(book, chain, func(string) bool { return true },
				func(string) ([]model.TargetType, bool) { return []model.TargetType{"code"}, true })
			var got opts
			var holds []model.RuleID
			if es := entries["golangci-lint"]; len(es) == 1 {
				got, holds = es[0].Binding.Options, es[0].Rules
			}
			if !reflect.DeepEqual(got, c.want) || !slices.Equal(holds, c.holds) {
				t.Errorf("ships %v of %v, want %v of %v", got, holds, c.want, c.holds)
			}
		})
	}
}

// TestAnEntrySwitchedOffIsNoPartOfTheJoin: two rules that switch one entry off
// ship it once, whatever one of them says of options.
func TestAnEntrySwitchedOffIsNoPartOfTheJoin(t *testing.T) {
	t.Parallel()
	off := func(id string, o opts) model.Rule {
		b := cfEntry("guard", nil, model.SeverityOff)
		b.Options = o
		return cfRule(id, b)
	}
	book := model.Book{Rules: []model.Rule{off("a.b.1", opts{"x": 1}), off("a.b.2", nil)}}
	if c := link.ChainOf(book, nil).Conflicts; len(c) != 0 {
		t.Errorf("conflicts %+v, want none", c)
	}
}

// TestExplainOfAJoinedEntryNamesTheFileForEveryRule: each rule's own binding
// is shipped, though the entry holds the options of all of them, and so is each
// of two rules of one statement and two pairs.
func TestExplainOfAJoinedEntryNamesTheFileForEveryRule(t *testing.T) {
	t.Parallel()
	bound := func(id string, o opts, pair int) model.Rule {
		b := dgEntry(model.SeverityError)
		b.Options, b.Pair = o, pair
		return cfRule(id, b)
	}
	for name, rules := range map[string][]model.Rule{
		"options that join": {bound("a.b.1", opts{"rules": opts{"x": 1}}, 0), bound("a.b.2", opts{"rules": opts{"y": 2}}, 0)},
		"two pairs":         {bound("a.b.1", nil, 1), bound("a.b.2", nil, 2)},
	} {
		book := model.Book{Rules: rules}
		entries, _ := link.Shippable(book, link.ChainOf(book, nil), func(string) bool { return true },
			func(string) ([]model.TargetType, bool) { return []model.TargetType{"code"}, true })
		e := link.ExplainEntry(book, nil, nil, link.ShippedRows(entries["golangci-lint"], "preset.yml"), "golangci-lint", "depguard")
		for _, r := range e.Rules {
			if len(r.Bindings) != 1 || r.Bindings[0].Preset != "preset.yml" {
				t.Errorf("%s: %s is shipped in %+v, want preset.yml", name, r.Rule, r.Bindings)
			}
		}
		if len(e.Rules) != 2 {
			t.Errorf("%s: explained %+v, want both rules", name, e.Rules)
		}
	}
}

// TestATrialOfAnotherSeverityOrOffIsStillAConflict: a new member does not let
// a trial rule state the entry's severity otherwise, or switch it off.
func TestATrialOfAnotherSeverityOrOffIsStillAConflict(t *testing.T) {
	t.Parallel()
	for _, sev := range []model.Severity{model.SeverityWarning, model.SeverityOff} {
		held := dgEntry(model.SeverityError)
		held.Options = opts{"rules": opts{"x": 1}}
		tried := dgEntry(sev)
		tried.Options = opts{"rules": opts{"y": 1}}
		trial := cfRule("a.b.2", tried)
		trial.Status = model.Trial
		got := link.Conflicts(model.Book{Rules: []model.Rule{cfRule("a.b.1", held), trial}}, nil)
		if len(got) != 1 || !slices.Contains(got[0].Differs, model.DiffSeverity) {
			t.Errorf("%s: conflicts %+v, want one over severity", sev, got)
		}
	}
}

// TestAConflictOfOptionsIsAFindingThatNamesEveryRule: it needs no plugin, so
// validate says it; bindings that join make none.
func TestAConflictOfOptionsIsAFindingThatNamesEveryRule(t *testing.T) {
	t.Parallel()
	bound := func(id string, o opts) model.Rule {
		b := cfEntry("guard", nil, model.SeverityError)
		b.Options = o
		return cfRule(id, b)
	}
	lists := func(id, name string) model.Rule {
		b := dgEntry(model.SeverityError)
		b.Options = opts{"rules": opts{name: 1}}
		return cfRule(id, b)
	}
	apart := model.Book{Rules: []model.Rule{bound("a.b.1", opts{"x": 1}), bound("a.b.2", opts{"x": 2})}}
	got := link.OptionConflictFindings(apart)
	if len(got) != 1 || !strings.Contains(got[0].Msg, "a.b.1") || !strings.Contains(got[0].Msg, "a.b.2") {
		t.Errorf("findings %+v, want one naming both rules", got)
	}
	joined := model.Book{Rules: []model.Rule{lists("a.b.1", "x"), lists("a.b.2", "y")}}
	if got := link.OptionConflictFindings(joined); len(got) != 0 {
		t.Errorf("findings %+v, want none", got)
	}
}

// dgEntry is a binding of the one entry whose lists join by name.
func dgEntry(sev model.Severity) model.Binding {
	b := cfEntry("depguard", nil, sev)
	b.Tool = "golangci-lint"
	return b
}
