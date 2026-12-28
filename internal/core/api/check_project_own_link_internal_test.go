package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALinkedConfigOfAUnitNamesItsTool: a unit's own config that is a link is
// not compared, so the row names the tool and its must rules are not judged.
// Planted failure: a row of no tool, which ends nothing.
func TestALinkedConfigOfAUnitNamesItsTool(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{"a.cfg": "x\n"})
	w.Link(root, "own.cfg", "a.cfg")
	c := &placedCheck{
		tree: w.Ports().Tree, l: project.Loaded{Root: root}, units: []unit{{}},
		from:    toPlace{linters: map[string][]string{"lint": {"own.cfg"}}},
		rulesOf: func(string) (int, []model.RuleID) { return 1, []model.RuleID{"go.errors.1"} },
	}
	read, all := c.linterFiles("lint", nil)
	named := slices.ContainsFunc(c.out.Unjudged(), func(n model.NotChecked) bool { return n.Tool == "lint" })
	if len(read) != 0 || all || !named || !slices.Contains(c.out.Unread, "go.errors.1") {
		t.Errorf("read %v, unread %v, rows %+v", read, c.out.Unread, c.out.NotChecked)
	}
}

// Planted failure: a unit's own config that was compared is not of the record,
// so what was counted from it stands after it changes.
func TestAUnitsOwnConfigThatWasReadIsOfTheRecord(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{"own.cfg": "x\n"})
	c := &placedCheck{
		tree: w.Ports().Tree, l: project.Loaded{Root: root}, units: []unit{{}},
		from: toPlace{linters: map[string][]string{"lint": {"own.cfg", "none.cfg"}}},
	}
	c.ask.read = &heldInputs{first: map[string]string{}}
	if read, all := c.linterFiles("lint", nil); len(read) != 1 || !all {
		t.Fatalf("read %v, all %v", read, all)
	}
	if got := c.ask.read.first; len(got) != 1 || got["own.cfg"] == "" {
		t.Errorf("of the record: %v", got)
	}
}
