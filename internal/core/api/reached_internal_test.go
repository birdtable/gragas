package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestALineReachesAnotherRuleOnlyWhereTheRuleIsNotTheSame: a rule is the same
// one with its id or an old id in one rulebook, or with its id and all its
// content in another layer. Risk: a line leaves out a rule it was not written
// for, or a rule that only moved stops every project that names it.
func TestALineReachesAnotherRuleOnlyWhereTheRuleIsNotTheSame(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, from, says string, old ...model.RuleID) model.Rule {
		return model.Rule{ID: id, From: from, Statement: says, Aliases: old}
	}
	shared := rule("std.a", "", "a")
	shared.Books = []string{"one", "two"}
	for name, c := range map[string]struct {
		old, now []model.Rule
		name     string
		reached  model.RuleID
	}{
		"gone to another layer as it was": {old: []model.Rule{rule("std.a", "", "a")}, now: []model.Rule{rule("std.a", "base", "a")}, name: "std.a"},
		"another layer's rule has the id": {old: []model.Rule{rule("std.a", "", "a")}, now: []model.Rule{rule("std.a", "base", "b")}, name: "std.a", reached: "std.a"},
		"renamed where it was":            {old: []model.Rule{rule("std.a", "base", "a")}, now: []model.Rule{rule("std.b", "base", "b", "std.a")}, name: "std.a"},
		"another layer claims the old id": {old: []model.Rule{rule("std.a", "", "a")}, now: []model.Rule{rule("std.b", "base", "a", "std.a")}, name: "std.a", reached: "std.b"},
		"the old id is on another rule":   {old: []model.Rule{rule("std.a", "", "a", "std.x")}, now: []model.Rule{rule("std.a", "", "a"), rule("std.b", "", "b", "std.x")}, name: "std.x", reached: "std.b"},
		"named no rule before":            {old: []model.Rule{rule("std.a", "", "a")}, now: []model.Rule{rule("std.b", "", "b", "std.x")}, name: "std.x", reached: "std.b"},
		"its rule is gone":                {old: []model.Rule{rule("std.a", "", "a")}, now: []model.Rule{rule("std.b", "", "b")}, name: "std.a"},
		"renamed, its old id to a new one": {old: []model.Rule{rule("std.a", "", "a", "std.x")},
			now: []model.Rule{rule("std.b", "", "a", "std.a"), rule("std.x", "", "c")}, name: "std.x", reached: "std.x"},
		"it stays, its old id to a new one": {old: []model.Rule{rule("std.a", "", "a", "std.x")},
			now: []model.Rule{rule("std.a", "", "a"), rule("std.x", "", "c")}, name: "std.x", reached: "std.x"},
		"gone, its old id to a new one":             {old: []model.Rule{rule("std.a", "", "a", "std.x")}, now: []model.Rule{rule("std.x", "", "c")}, name: "std.x", reached: "std.x"},
		"one id two bases have for different rules": {old: []model.Rule{rule("std.a", "one", "a")}, now: []model.Rule{rule("std.a", "two", "b")}, name: "std.a", reached: "std.a"},
		"a shared rule by one rulebook":             {old: []model.Rule{shared}, now: []model.Rule{rule("std.b", "base", "b", "two:std.a")}, name: "two:std.a", reached: "std.b"},
	} {
		if to, other := project.Reached(c.old, c.now, link.SameRule, c.name); to != c.reached || other != (c.reached != "") {
			t.Errorf("%s: %s reaches %q, %v; want %q", name, c.name, to, other, c.reached)
		}
	}
}
