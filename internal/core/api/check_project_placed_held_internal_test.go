package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// TestPlacedNamesAreThoseOfTheRequest: a placed file is named to a plugin as
// the config is, and answered as a path of the root.
//
// Risk: a plugin is sent a name it cannot find, or one of a file outside the
// folder it reads in.
func TestPlacedNamesAreThoseOfTheRequest(t *testing.T) {
	t.Parallel()
	placed := []string{"svc/.gragas/presets/t/a", "svc/.gragas/presets/t/b"}
	for name, c := range map[string]struct {
		dir, keep string
		want      []string
	}{
		"from the root":           {want: placed},
		"in the folder":           {dir: "svc", want: []string{".gragas/presets/t/a", ".gragas/presets/t/b"}},
		"the folder's shape kept": {dir: "svc", keep: "svc", want: placed},
		"outside the folder":      {dir: "web"},
	} {
		sent := placedUnder(placed, c.dir, c.keep)
		if !slices.Equal(sent, c.want) {
			t.Errorf("%s: sent %q, want %q", name, sent, c.want)
		}
		if sent != nil && !slices.Equal(heldOfRoot(placed, sent, sent[1:]), placed[1:]) {
			t.Errorf("%s: the second held is %q", name, heldOfRoot(placed, sent, sent[1:]))
		}
	}
	if sent := placedUnder([]string{"svc/a", "web/b"}, "svc", ""); sent != nil {
		t.Errorf("one of two outside the folder: sent %q, want none", sent)
	}
}

// TestOnlyTheFilledRulesAreLeftOutOfAConfigThatHoldsNoPlacedFile: the other
// rules of the tool are judged as before, and a config that was not read or is
// not there is said by its own row alone.
//
// Risk: a dropped placed file takes every rule of the tool out of the check.
func TestOnlyTheFilledRulesAreLeftOutOfAConfigThatHoldsNoPlacedFile(t *testing.T) {
	t.Parallel()
	bound := func(id model.RuleID, key string) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Bindings: []model.Binding{{Tool: "t", Target: "source", Key: key, Rung: 1}}}
	}
	p := pluginTools{
		book:     model.Book{Rules: []model.Rule{bound("go.a.1", "filled"), bound("go.b.1", "plain")}},
		placed:   map[string][]string{"t": {"a"}},
		onlyHeld: map[waitingBinding]bool{{"go.a.1", "t", "filled"}: true},
	}
	g := configGroup{bindings: []audit.Binding{{Rule: "go.a.1", Tool: "t", Key: "filled"}, {Rule: "go.b.1", Tool: "t", Key: "plain"}}}
	all := boundIn(p.book, func(model.Rule, model.Binding) bool { return true })
	for name, c := range map[string]struct {
		got        toolConfig
		kept, said int
	}{
		"not held":  {kept: 1, said: 1},
		"held":      {got: toolConfig{Held: []string{"a"}}, kept: 2},
		"not read":  {got: toolConfig{Uncompared: "why"}, kept: 2},
		"not there": {got: toolConfig{Missing: "why"}, kept: 2},
	} {
		res := audit.Result{}
		kept, _ := p.holding(&res, g, "t", "source", all, c.got)
		p.holding(&res, g, "t", "source", all, c.got) // a second target says nothing twice
		if len(kept) != c.kept || len(res.NotChecked) != c.said {
			t.Errorf("%s: %d entries kept and %d rows, want %d and %d", name, len(kept), len(res.NotChecked), c.kept, c.said)
		}
	}
}
