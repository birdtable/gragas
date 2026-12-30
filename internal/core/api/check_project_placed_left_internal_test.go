package coreapi

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// A must rule left out of a placed file is counted as not judged. Where the
// project can have it written there, the run is not ready. Planted failure: the
// line listed with no rule, and the run done.
func TestAMustRuleLeftOutOfAPlacedFileIsNotJudged(t *testing.T) {
	t.Parallel()
	for _, ends := range []bool{true, false} {
		c := &placedCheck{rulesOf: func(string) (int, []model.RuleID) { return 2, []model.RuleID{"go.errors.1"} }}
		c.leftOut(lackingLine{tool: "lint-a", rules: []model.RuleID{"go.errors.1", "go.errors.9"}, msg: "left out", ends: ends})
		word := model.Done
		if ends {
			word = model.NotReady
		}
		if !slices.Equal(c.out.Unread, []model.RuleID{"go.errors.1"}) || c.out.Word() != word {
			t.Errorf("ends %v: unread %v, ends %q", ends, c.out.Unread, c.out.Word())
		}
	}
}

// A tool's placed files that the release can't be held to, and a placed file
// that can't be read, leave a must rule of the tool not judged: the run is not
// ready, and with no must rule it is done. Planted failure: either row said
// alone, and the run done.
func TestAPlacedFileThatWasNotHeldEndsNotReadyOverAMustRule(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", map[string]string{"README": "x\n"})
	shut := answering{w.Ports().Tree, nil, errors.New("shut")}
	for name, hold := range map[string]func(c *placedCheck){
		"the release refuses the pin's places": func(c *placedCheck) {
			if looked, err := c.eachTool(t.Context(), nil); looked || err != nil {
				t.Errorf("the tool reads as looked at: %v, %v", looked, err)
			}
		},
		"the file can't be read": func(c *placedCheck) { c.bytes(project.PlaceFile{Tool: "lint-a", Name: "a.json"}) },
	} {
		for _, must := range [][]model.RuleID{{"go.errors.1"}, nil} {
			c := &placedCheck{tree: shut, from: toPlace{builds: []string{"lint-a"}}, unheld: map[string]bool{"lint-a": true},
				off: map[string]bool{"lint-a": true}, hooks: &[]model.WiringLine{}, rulesOf: func(string) (int, []model.RuleID) { return 2, must }}
			c.l.Root, c.l.Records.Lock = root, &model.LockRecord{}
			hold(c)
			word := model.Done
			if len(must) > 0 {
				word = model.NotReady
			}
			if len(c.out.NotChecked) != 1 || !slices.Equal(c.out.Unread, must) || c.out.Word() != word {
				t.Errorf("%s, must rules %v: rows %+v, unread %v, ends %q, want %q", name, must, c.out.NotChecked, c.out.Unread, c.out.Word(), word)
			}
		}
	}
}

// linesOf is the words of each line.
func linesOf(left []lackingLine) []string {
	var out []string
	for _, l := range left {
		out = append(out, l.msg)
	}
	return out
}
