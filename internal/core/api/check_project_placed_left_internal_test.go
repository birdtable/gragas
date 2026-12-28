package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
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

// linesOf is the words of each line.
func linesOf(left []lackingLine) []string {
	var out []string
	for _, l := range left {
		out = append(out, l.msg)
	}
	return out
}
