package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAValueIsKeptForOneSettingGivenAnotherValue: a line of change is made
// only where one setting of the rule has the value the release asks, and the
// project's line gives another of its kind that does not switch it off.
// Planted failure: a line that switches the rule off, or gives a value of
// another kind, is written as a change.
func TestAValueIsKeptForOneSettingGivenAnotherValue(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "go.a.1", Bindings: []model.Binding{{Tool: "lint", Key: "max", Value: int64(3)}}},
		{ID: "go.a.2", Bindings: []model.Binding{{Tool: "lint", Key: "max", Value: int64(3)}, {Tool: "lint", Key: "min", Value: int64(3)}}},
		{ID: "go.a.3", Bindings: []model.Binding{{Tool: "lint", Key: "level", Value: "error"}}},
		{ID: "go.a.4", Bindings: []model.Binding{{Tool: "lint", Key: "strict", Value: true}}},
		{ID: "go.a.5", Bindings: []model.Binding{{Tool: "lint", Key: "loose", Value: false}}},
	}
	is := func(want any) func(any) bool { return func(v any) bool { return v == want } }
	for name, c := range map[string]struct {
		rule   model.RuleID
		theirs string
		ours   any
		kept   bool
	}{
		"another value":   {"go.a.1", "5", int64(3), true},
		"the same value":  {"go.a.1", "3", int64(3), false},
		"another kind":    {"go.a.1", `"five"`, int64(3), false},
		"switched off":    {"go.a.3", `"off"`, "error", false},
		"another word":    {"go.a.3", `"warn"`, "error", true},
		"true, false":     {"go.a.4", "false", true, false},
		"false, true":     {"go.a.5", "true", false, false},
		"two settings":    {"go.a.2", "5", int64(3), false},
		"not ours":        {"go.a.1", "5", int64(4), false},
		"no such rule":    {"go.a.9", "5", int64(3), false},
		"not JSON at all": {"go.a.1", "five", int64(3), false},
	} {
		got, of, _, ok := project.KeptValue(rules, c.rule, "lint", c.theirs, is(c.ours))
		if ok != c.kept || ok && (got.Rule != string(c.rule) || got.Was != c.ours || got.Tool != "" || ok && of != "lint") {
			t.Errorf("%s: kept %+v, %t", name, got, ok)
		}
	}
}

// TestAChangeIsAddedAsTheLastLineOfThePin: a pin with no change member gets
// one, one that has lines gets another after them, and no other byte moves.
// Planted failure: a second change member, or the lines before are lost.
func TestAChangeIsAddedAsTheLastLineOfThePin(t *testing.T) {
	t.Parallel()
	const bare = "{\n  \"format\": 1,\n  \"rulebooks\": [{\"name\": \"a\", \"version\": \"1.0.0\", \"source\": \"https://example.com/a.git\"}],\n  \"tags\": [\"part:base\"]\n}\n"
	first, err := project.AddChange([]byte(bare), model.PinChange{Rule: "go.a.1", Value: int64(5), Was: int64(3), Reason: "r"})
	if err != nil {
		t.Fatal(err)
	}
	const one = `{"rule": "go.a.1", "value": 5, "was": 3, "reason": "r"}`
	two, err := project.AddChange(first, model.PinChange{Rule: "go.a.2", Value: "warn", In: []string{"web"}, Reason: "s"})
	if err != nil {
		t.Fatal(err)
	}
	pin, err := project.ParsePin(porttest.NewWorld(t).Ports().FileNames, "pin.json", two)
	if err != nil || len(pin.Changes) != 2 || pin.Changes[0].Rule != "go.a.1" || pin.Changes[1].Rule != "go.a.2" {
		t.Errorf("the pin reads %+v, %v:\n%s", pin.Changes, err, two)
	}
	if want := bare[:len(bare)-3] + ",\n  \"change\": [" + one + "]\n}\n"; string(first) != want {
		t.Errorf("got\n%s\nwant\n%s", first, want)
	}
}
