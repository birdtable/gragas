package link_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestCompleteFillsEachBindingThenJoins: a binding that waits is left out and
// said, the entry is whole with the preset's binding, and an entry with no
// place is the preset's. Risk: a waiting rule reads as held, or a merge
// writes an entry over the preset's with half its options.
func TestCompleteFillsEachBindingThenJoins(t *testing.T) {
	t.Parallel()
	bound := func(rule model.RuleID, key, opt string, fills any) link.Bound {
		return link.Bound{Rule: rule, Binding: model.Binding{Key: key, Options: map[string]any{opt: nil}, Fills: fills}}
	}
	plain := link.Bound{Rule: "a.b.1", Binding: model.Binding{Key: "k", Options: map[string]any{"deny": []any{"x"}}}}
	views := bound("a.b.2", "k", "deny", map[string]any{"/deny": "views"})
	bus := bound("a.b.3", "k", "deny", map[string]any{"/deny": "bus"})
	alone := bound("a.b.4", "m", "in", map[string]any{"/in": "bus"})
	entries := []link.Entry{
		{Bound: []link.Bound{plain, views, bus}},
		{Bound: []link.Bound{alone}},
		{Bound: []link.Bound{{Rule: "a.b.5", Binding: model.Binding{Key: "n"}}}},
	}
	places := map[string]link.Place{"views": {Values: []string{"x"}}, "bus": {}}
	got, err := link.Complete(entries, places, false, func(r model.RuleID) bool { return r == "a.b.2" })
	if err != nil {
		t.Fatal(err)
	}
	waits := []link.Unnamed{{Rule: "a.b.3", Key: "k", Places: []string{"bus"}}, {Rule: "a.b.4", Key: "m", Places: []string{"bus"}}}
	if !reflect.DeepEqual(got.Waits, waits) || len(got.Everywhere) != 0 {
		t.Errorf("waits %v, everywhere %v", got.Waits, got.Everywhere)
	}
	if len(got.Entries) != 1 {
		t.Fatalf("entries %v", got.Entries)
	}
	e := got.Entries[0]
	if !reflect.DeepEqual(e.Rules, []model.RuleID{"a.b.1", "a.b.2"}) || e.Trial || !reflect.DeepEqual(e.Binding.Options, map[string]any{"deny": []any{"x"}}) {
		t.Errorf("entry %v trial %v options %v", e.Rules, e.Trial, e.Binding.Options)
	}
}
