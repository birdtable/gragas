package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestAReleaseRefusesAnIDThatWouldBeReadAsAnotherRule: an id, current or old,
// stays with its rule, and an old id stays while its rule does. Risk: a
// project's line written for one rule switches off another, or names none
// after the release is taken.
func TestAReleaseRefusesAnIDThatWouldBeReadAsAnotherRule(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, from, says string, old ...model.RuleID) model.Rule {
		return model.Rule{ID: id, From: from, Statement: says, Aliases: old}
	}
	was := []model.Rule{rule("std.a", "base", "a", "std.x"), rule("std.b", "", "b")}
	for name, c := range map[string]struct {
		is      []model.Rule
		refused int
	}{
		"as it was":                         {is: was},
		"renamed":                           {is: []model.Rule{rule("std.c", "base", "a", "std.x", "std.a"), was[1]}},
		"two rules become one":              {is: []model.Rule{rule("std.a", "base", "a", "std.x", "std.b")}, refused: 1},
		"gone to another layer as it was":   {is: []model.Rule{was[0], rule("std.b", "base", "b")}},
		"gone with its old id":              {is: []model.Rule{was[1]}},
		"an old id from another layer":      {is: []model.Rule{rule("std.c", "", "a", "std.x", "std.a"), was[1]}, refused: 2},
		"an old id on another rule":         {is: []model.Rule{rule("std.a", "base", "a"), rule("std.b", "", "b", "std.x")}, refused: 1},
		"renamed, its old id to a new one":  {is: []model.Rule{rule("std.c", "base", "a", "std.a"), rule("std.x", "base", "c"), was[1]}, refused: 1},
		"an old id dropped":                 {is: []model.Rule{rule("std.a", "base", "a"), was[1]}, refused: 1},
		"an old id is another rule's id":    {is: []model.Rule{rule("std.a", "base", "a"), rule("std.x", "base", "c"), was[1]}, refused: 1},
		"an id on another layer's new rule": {is: []model.Rule{was[0], rule("std.b", "base", "c")}, refused: 1},
	} {
		if got := oldIDRefusals(was, c.is, link.SameRule); len(got) != c.refused {
			t.Errorf("%s: %d refused, want %d: %v", name, len(got), c.refused, got)
		}
	}
}
