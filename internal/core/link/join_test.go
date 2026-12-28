package link_test

import (
	"reflect"
	"slices"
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
		"two lists, each under a name of its own": {[]opts{{"r": opts{"x": opts{"a": 1}}}, {"r": opts{"y": opts{"a": 2}}}}, opts{"r": opts{"x": opts{"a": 1}, "y": opts{"a": 2}}}, ""},
		"one name with the same content":          {[]opts{{"r": opts{"x": opts{"a": 1}}}, {"r": opts{"x": opts{"a": 1}}}}, opts{"r": opts{"x": opts{"a": 1}}}, ""},
		"one name where a side holds a key more":  {[]opts{{"r": opts{"x": opts{"a": 1}}}, {"r": opts{"x": opts{"a": 1, "b": 2}}}}, nil, "r.x"},
		"one value twice":                         {[]opts{{"l": []any{"a"}}, {"l": []any{"a"}}}, opts{"l": []any{"a"}}, ""},
		"a whole number two ways":                 {[]opts{{"n": 2}, {"n": 2.0}}, opts{"n": 2}, ""},
		"two values":                              {[]opts{{"r": opts{"a": 1}}, {"r": opts{"a": 2}}}, nil, "r.a"},
		"two lists":                               {[]opts{{"l": []any{"a"}}, {"l": []any{"b"}}}, nil, "l"},
		"an object and a value":                   {[]opts{{"r": opts{}}, {"r": true}}, nil, "r"},
		"a value and an object":                   {[]opts{{"r": true}, {"r": opts{}}}, nil, "r"},
		"the third against a pair":                {[]opts{{"r": opts{"x": 1}}, {"r": opts{"y": 1}}, {"r": opts{"x": 2}}}, nil, "r.x"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, clash := link.JoinOptions(c.in...)
			if clash != c.clash || !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v and %q, want %v and %q", got, clash, c.want, c.clash)
			}
		})
	}
}

// TestJoinOptionsChangesNoArgument: the join writes into objects of its own.
func TestJoinOptionsChangesNoArgument(t *testing.T) {
	t.Parallel()
	a, b := opts{"r": opts{"a": 1}}, opts{"r": opts{"b": 2}}
	link.JoinOptions(a, b)
	if !reflect.DeepEqual(a, opts{"r": opts{"a": 1}}) || !reflect.DeepEqual(b, opts{"r": opts{"b": 2}}) {
		t.Errorf("the arguments are now %v and %v", a, b)
	}
}

// TestTheBindingsOfOneEntryAreJoined: options that join make no conflict and
// ship as one entry with every rule; two values of one key, and a trial rule
// that puts something to an active rule's, are the conflict.
func TestTheBindingsOfOneEntryAreJoined(t *testing.T) {
	t.Parallel()
	bound := func(id string, status model.Status, o opts) model.Rule {
		b := cfEntry("guard", nil, model.SeverityError)
		b.Options = o
		r := cfRule(id, b)
		r.Status = status
		return r
	}
	list := func(name string) opts { return opts{"r": opts{name: 1}} }
	for name, c := range map[string]struct {
		rules    []model.Rule
		conflict bool
		want     opts
		holds    []model.RuleID
	}{
		"two active": {
			[]model.Rule{bound("a.b.1", model.Active, list("x")), bound("a.b.2", model.Active, list("y"))},
			false, opts{"r": opts{"x": 1, "y": 1}}, []model.RuleID{"a.b.1", "a.b.2"},
		},
		"one with options and one with none": {
			[]model.Rule{bound("a.b.1", model.Active, opts{"includes": []any{"G112", "G114"}}), bound("a.b.2", model.Active, nil)},
			true, nil, nil,
		},
		"two values": {
			[]model.Rule{bound("a.b.1", model.Active, opts{"x": 1}), bound("a.b.2", model.Active, opts{"x": 2})},
			true, nil, nil,
		},
		"a trial that adds": {
			[]model.Rule{bound("a.b.1", model.Active, opts{"x": 1}), bound("a.b.2", model.Trial, opts{"x": 1, "y": 2})},
			true, opts{"x": 1}, []model.RuleID{"a.b.1"},
		},
		"a trial that adds nothing": {
			[]model.Rule{bound("a.b.1", model.Active, list("x")), bound("a.b.2", model.Active, list("y")), bound("a.b.3", model.Trial, list("x"))},
			false, opts{"r": opts{"x": 1, "y": 1}}, []model.RuleID{"a.b.1", "a.b.2", "a.b.3"},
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
			if es := entries["lint"]; len(es) == 1 {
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
		b := cfEntry("guard", nil, model.SeverityError)
		b.Options, b.Pair = o, pair
		return cfRule(id, b)
	}
	for name, rules := range map[string][]model.Rule{
		"options that join": {bound("a.b.1", opts{"r": opts{"x": 1}}, 0), bound("a.b.2", opts{"r": opts{"y": 2}}, 0)},
		"two pairs":         {bound("a.b.1", nil, 1), bound("a.b.2", nil, 2)},
	} {
		book := model.Book{Rules: rules}
		entries, _ := link.Shippable(book, link.ChainOf(book, nil), func(string) bool { return true },
			func(string) ([]model.TargetType, bool) { return []model.TargetType{"code"}, true })
		e := link.ExplainEntry(book, nil, nil, link.ShippedRows(entries["lint"], "preset.yml"), "lint", "guard")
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
