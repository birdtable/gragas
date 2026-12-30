package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// ruleLines are the lines on rules in the plan of in, as they are held.
func ruleLines(t *testing.T, in project.UpgradeInput) []string {
	t.Helper()
	_, secs := project.PlanUpgrade(in)
	var out []string
	for _, l := range sectionOf(t, secs, project.UpgradeChanges) {
		if strings.HasPrefix(l, "rule ") || strings.Contains(l, "not apply in this project") {
			out = append(out, l)
		}
	}
	return out
}

// TestThePlanListsTheRulesOfThisProjectAndCountsTheRest: a rule that changes is
// left out only where it is out of scope in every package in both releases, and
// the number left out is said, none being no line.
// Risk: a rule the project has to meet that the plan hides, or one hidden
// without a word.
func TestThePlanListsTheRulesOfThisProjectAndCountsTheRest(t *testing.T) {
	t.Parallel()
	rule := func(id string, strength model.Strength, scope *model.RuleScope, lifted ...model.Exemption) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Active, Strength: strength, Scope: scope, Exemptions: lifted}
	}
	lib := &model.RuleScope{Kinds: []string{"library"}}
	golang, web := project.Scope{Parts: []string{"go"}, Kinds: []string{"cli"}}, project.Scope{Parts: []string{"web"}, Kinds: []string{"cli"}}
	noKind := project.Scope{Parts: []string{"go"}}
	gone := func(id, by string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Status: model.Retired, Strength: model.Must, ReplacedBy: model.RuleID(by)}
	}
	webOnes := []model.Rule{rule("web.a.1", model.Must, nil), rule("web.a.2", model.Must, nil)}
	for name, c := range map[string]struct {
		old, now         []model.Rule
		oldScope, newSco []project.Scope
		want             []string
	}{
		"one of another part is counted": {
			now:      []model.Rule{rule("go.a.1", model.Must, nil), rule("web.a.1", model.Must, nil)},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"rule go.a.1: added", "1 rule changes that does not apply in this project, and is not listed"},
		},
		"two are counted, one of them gone": {
			old: []model.Rule{rule("web.b.2", model.Must, nil)}, now: []model.Rule{rule("web.a.1", model.Must, nil)},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"2 rules change that do not apply in this project, and are not listed"},
		},
		"one that changes in nothing is not counted": {
			old: []model.Rule{rule("web.a.1", model.Must, nil)}, now: []model.Rule{rule("web.a.1", model.Must, nil)},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
		},
		"one of a second package is listed": {
			now:      []model.Rule{rule("web.a.1", model.Must, nil)},
			oldScope: []project.Scope{golang, web}, newSco: []project.Scope{golang, web},
			want: []string{"rule web.a.1: added"},
		},
		"one that applied before and does not now is listed": {
			old: []model.Rule{rule("go.a.1", model.Should, nil)}, now: []model.Rule{rule("go.a.1", model.Must, lib)},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"rule go.a.1: should to must"},
		},
		"one that applies now and did not before is listed": {
			old: []model.Rule{rule("go.a.1", model.Should, lib)}, now: []model.Rule{rule("go.a.1", model.Must, nil)},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"rule go.a.1: should to must"},
		},
		"an undecided one is listed": {
			now:      []model.Rule{rule("go.a.1", model.Must, lib)},
			oldScope: []project.Scope{noKind}, newSco: []project.Scope{noKind},
			want: []string{"rule go.a.1: added"},
		},
		"an exempt one is listed": {
			now:      []model.Rule{rule("go.a.1", model.Must, nil, model.Exemption{Kinds: []string{"cli"}, Reason: "r"})},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"rule go.a.1: added"},
		},
		"one replaced by a rule of this project is listed": {
			old: webOnes[:1], now: []model.Rule{gone("web.a.1", "go.a.1"), rule("go.a.1", model.Must, nil)},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"rule web.a.1: replaced by go.a.1", "rule go.a.1: added"},
		},
		"one replaced by another part's rule is counted with it": {
			old: webOnes[:1], now: []model.Rule{gone("web.a.1", "web.a.3"), rule("web.a.3", model.Must, nil)},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"2 rules change that do not apply in this project, and are not listed"},
		},
		"one replaced by way of a second rule is listed": {
			old: webOnes, now: []model.Rule{gone("web.a.1", "web.a.2"), gone("web.a.2", "go.a.1"), rule("go.a.1", model.Must, nil)},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"rule web.a.1: replaced by web.a.2", "rule web.a.2: replaced by go.a.1", "rule go.a.1: added"},
		},
		"one replaced by a rule the release does not hold is listed": {
			old: webOnes[:1], now: []model.Rule{gone("web.a.1", "go.a.9")},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"rule web.a.1: replaced by go.a.9"},
		},
		"two that replace each other are counted": {
			old: webOnes, now: []model.Rule{gone("web.a.1", "web.a.2"), gone("web.a.2", "web.a.1")},
			oldScope: []project.Scope{golang}, newSco: []project.Scope{golang},
			want: []string{"2 rules change that do not apply in this project, and are not listed"},
		},
		"no package read in the old release lists all": {
			now: []model.Rule{rule("web.a.1", model.Must, nil)}, newSco: []project.Scope{golang},
			want: []string{"rule web.a.1: added"},
		},
		"no package read in the new release lists all": {
			now: []model.Rule{rule("web.a.1", model.Must, nil)}, oldScope: []project.Scope{golang},
			want: []string{"rule web.a.1: added"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			in := project.UpgradeInput{Rulebook: "acme", From: "1.2.0", To: "1.3.0", Old: c.old, New: c.now, OldScopes: c.oldScope, NewScopes: c.newSco}
			if got := ruleLines(t, in); !slices.Equal(got, c.want) {
				t.Errorf("the rule lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// TestAMaskedRuleIsCountedAsItIs: what is left out is chosen on the rules as
// they are held, so the shown plan has the same lines.
// Risk: a name hidden on a screen that changes which rules a person is told of.
func TestAMaskedRuleIsCountedAsItIs(t *testing.T) {
	t.Parallel()
	in := project.UpgradeInput{Rulebook: "acme", From: "1.2.0", To: "1.3.0",
		New:       []model.Rule{{ID: "go.a.1", Status: model.Active}, {ID: "web.a.1", Status: model.Active}},
		OldScopes: []project.Scope{{Parts: []string{"go"}}}, NewScopes: []project.Scope{{Parts: []string{"go"}}},
		Say: func(string) string { return "<name>" }}
	_, secs := project.PlanUpgrade(in)
	if secs[0].Shown == nil {
		t.Fatal("the plan has no shown form")
	}
	held, shown := secs[0].Lines, secs[0].Shown.Lines
	if len(held) != len(shown) || held[len(held)-1] != shown[len(shown)-1] || !strings.HasPrefix(held[len(held)-1], "1 rule ") {
		t.Errorf("held =\n%s\nshown =\n%s", strings.Join(held, "\n"), strings.Join(shown, "\n"))
	}
}
