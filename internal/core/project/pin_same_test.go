package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAPairGivesTheNewRuleTheOldId: what names the old id of a pair finds the
// new rule, and a pair no rulebook bears out is refused by name. The book given
// is left as it was.
func TestAPairGivesTheNewRuleTheOldId(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Aliases: []model.RuleID{"go.a.0"}}, {ID: "go.b.1"}}}
	pair := func(old, to string) []model.PinPair { return []model.PinPair{{Old: old, New: to}} }
	for name, c := range map[string]struct {
		pairs []model.PinPair
		says  string
		ids   []model.RuleID
	}{
		"a new id":                 {pairs: pair("acme.x.1", "go.a.1"), ids: []model.RuleID{"go.a.0", "acme.x.1"}},
		"new by an earlier id":     {pairs: pair("acme.x.1", "go.a.0"), ids: []model.RuleID{"go.a.0", "acme.x.1"}},
		"an id it already has":     {pairs: pair("go.a.0", "go.a.1"), ids: []model.RuleID{"go.a.0"}},
		"new that no rulebook has": {pairs: pair("acme.x.1", "go.c.1"), says: "go.c.1 as new"},
		"old that is a rule":       {pairs: pair("go.b.1", "go.a.1"), says: "go.b.1 still goes by it"},
		"old of another rule":      {pairs: pair("go.a.0", "go.b.1"), says: "go.a.1 still goes by it"},
		"a pair of one rule":       {pairs: pair("go.a.1", "go.a.0"), says: "with itself"},
	} {
		got, err := project.Paired("pin.json", book, c.pairs)
		switch {
		case c.says != "":
			if err == nil || !strings.Contains(err.Error(), c.says) {
				t.Errorf("%s: %v, want %q", name, err, c.says)
			}
		case err != nil || !slices.Equal(got.Rules[0].Aliases, c.ids):
			t.Errorf("%s: %v, %v", name, got.Rules, err)
		}
	}
	got, err := project.Paired("pin.json", book, pair("acme.x.1", "go.a.1"))
	// what is recorded under the old id is read under the new one
	if err != nil || project.CurrentIDs(got.Rules)("acme.x.1") != "go.a.1" {
		t.Errorf("a record of the old id is not the new rule's: %v", err)
	}
	if !slices.Equal(book.Rules[0].Aliases, []model.RuleID{"go.a.0"}) {
		t.Errorf("the book given now has %v", book.Rules[0].Aliases)
	}
}

// TestThePinHoldsItsPairs reads same, writes it and reads it back, and refuses
// each form that pairs nothing.
func TestThePinHoldsItsPairs(t *testing.T) {
	t.Parallel()
	p, err := project.ParsePin(pinNames(t), "pin.json", preferringPin(`"same":[{"old":"a:go.x.1","new":"b:go.y.1"}]`))
	if err != nil {
		t.Fatal(err)
	}
	data, err := project.RenderPin(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := project.ParsePin(pinNames(t), "pin.json", data)
	if err != nil {
		t.Fatal(err)
	}
	if want := []model.PinPair{{Old: "a:go.x.1", New: "b:go.y.1"}}; !slices.Equal(again.Same, want) {
		t.Errorf("read back %+v", again.Same)
	}
	for name, c := range map[string]struct{ more, says string }{
		"empty":           {`"same":[]`, "at least one object"},
		"not an object":   {`"same":["a"]`, "at least one object"},
		"a third member":  {`"same":[{"old":"a","new":"b","x":1}]`, "at least one object"},
		"no new":          {`"same":[{"old":"a","x":"b"}]`, "at least one object"},
		"one number":      {`"same":[{"old":"go.a.1","new":"go.a.1"}]`, "with itself"},
		"an old given 2x": {`"same":[{"old":"go.a.1","new":"go.b.1"},{"old":"go.a.1","new":"go.c.1"}]`, "as old twice"},
	} {
		_, err := project.ParsePin(pinNames(t), "pin.json", preferringPin(c.more))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal saying %q, got %v", name, c.says, err)
		}
	}
}
