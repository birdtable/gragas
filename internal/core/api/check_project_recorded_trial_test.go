package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARefusedRunIsALineWhereEveryRuleIsOnTrial checks runs that are refused before any rule is held to them. Risk: a
// rule on trial stops a project, or a run nobody can place is a line where a rule in force may be the one it was for.
func TestARefusedRunIsALineWhereEveryRuleIsOnTrial(t *testing.T) {
	t.Parallel()
	second := func(status string) model.Rule { return recordedRow("go.errors.2", status, "compare-write") }
	for name, book := range map[string]struct {
		first string
		rules []model.Rule
		red   bool
	}{
		"one rule, on trial":       {"trial", nil, false},
		"two rules, both on trial": {"trial", goRules(second("trial")), false},
		"one of two is active":     {"trial", goRules(second("active")), true},
		"one of two is active, a should": {
			"trial", goRules(changed(second("active"), func(r *model.Rule) { r.Strength = model.Should })), true,
		},
		"one of two is active, from a later point": {
			"trial", goRules(changed(second("active"), func(r *model.Rule) { r.Bindings[0].RunPoint = "release" })), false,
		},
	} {
		for what, c := range map[string]struct {
			in   recordedCase
			said string
		}{
			"a changed file": {recordedCase{head: func(h *model.HeadTree) { h.Changes = 2 }}, "the recorded runs are refused"},
			"a run no row made": {
				recordedCase{ask: func(_ *porttest.World, row *model.HeldCheck, _ *waived) { row.Command = "shelf show" }},
				"names the command that made it",
			},
			"no folder of runs": {
				recordedCase{none: true, beside: map[string]string{".gragas/runs": "x"}},
				".gragas/runs is not a folder; no recorded run was read",
			},
		} {
			t.Run(name+"/"+what, func(t *testing.T) {
				t.Parallel()
				in := c.in
				in.at, in.status, in.rules = model.RunPush, book.first, book.rules
				got := in.check(t)
				if red := slices.Contains(recordedKinds(got), model.GateRecordedRunRefused); red != book.red {
					t.Errorf("red is %v, want %v: %+v", red, book.red, got.Findings)
				}
				if said := everyWord(t, got); !strings.Contains(said, c.said) {
					t.Errorf("%q is not said: %s", c.said, said)
				}
			})
		}
	}
}
