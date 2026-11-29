package lifecycle_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

func demote(reason string) model.DemoteRule {
	return model.DemoteRule{ID: "go.errors.9", Reason: reason, Files: files()}
}

// TestDemoteTakesAnActiveOrTrialRuleBackToProposedAndSaysWhy: one status
// change, the id kept, a demote entry, and the reason in the plan. Risk: a
// rule that loses its id on the way down, or a demote no history line names.
func TestDemoteTakesAnActiveOrTrialRuleBackToProposedAndSaysWhy(t *testing.T) {
	t.Parallel()
	for _, st := range []model.Status{model.Active, model.Trial} {
		t.Run(string(st), func(t *testing.T) {
			t.Parallel()
			p, err := lifecycle.PlanDemote(ready(model.Must, st), demote("its only source is private"), moment())
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Delta.Changes) != 1 {
				t.Fatalf("changes = %+v, want the one status change", p.Delta.Changes)
			}
			if c := changeFor(t, p, "rule:go.errors.9", "status"); c.Before != string(st) || c.After != string(model.Proposed) {
				t.Errorf("status change = %+v, want %s to proposed", c, st)
			}
			if p.Record.Kind != "demote" || p.Record.Entity != "rule:go.errors.9" || p.Record.Before == nil ||
				p.Record.Before.Status != st || p.Record.After.Status != model.Proposed {
				t.Errorf("record = %+v, want a demote of rule:go.errors.9 from %s to proposed", p.Record, st)
			}
			if text := strings.Join(p.Sections[0].Lines, "\n"); !strings.Contains(text, "its only source is private") || !strings.Contains(text, "the id kept") {
				t.Errorf("changes section = %q, want the reason and the id kept", text)
			}
		})
	}
}

// TestDemoteRefusesWithoutAReasonAndPlansNothingForAProposedRule. Risk: a
// rule taken down with no word of why, a reason over two lines that the
// history line cannot hold, or a retired rule brought back by demote.
func TestDemoteRefusesWithoutAReasonAndPlansNothingForAProposedRule(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		b         model.Book
		req       model.DemoteRule
		hint, msg string
	}{
		{"no reason", ready(model.Must, model.Active), demote(""), "--reason", "needs a reason"},
		{"a blank reason", ready(model.Must, model.Active), demote("  \t "), "--reason", "needs a reason"},
		{"a reason on two lines", ready(model.Must, model.Active), demote("one\ntwo"), "one line", "more than one line"},
		{"a retired rule", ready(model.Must, model.Retired), demote("why"), "gragas rule restore go.errors.9", "retired"},
		{"a rule the book lacks", ready(model.Must, model.Active), model.DemoteRule{ID: "go.errors.8", Reason: "why", Files: files()}, "gragas rule list", "go.errors.8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := lifecycle.PlanDemote(tc.b, tc.req, moment())
			refusal(t, err, tc.hint, tc.msg)
		})
	}
	p, err := lifecycle.PlanDemote(ready(model.Must, model.Proposed), demote("why"), moment())
	if err != nil || len(p.Delta.Changes) != 0 || !strings.Contains(strings.Join(p.Sections[0].Lines, " "), "proposed already") {
		t.Errorf("a proposed rule: plan = %+v, err = %v, want nothing to do", p, err)
	}
}

// TestOnceDemotedARuleMayLoseItsLastSource: an active rule keeps its last
// source and the refusal names demote; the same rule proposed lets it go.
// Risk: a demote that leaves the rule as stuck to its private source as before.
func TestOnceDemotedARuleMayLoseItsLastSource(t *testing.T) {
	t.Parallel()
	uncite := model.EditRule{ID: "go.errors.9", Uncite: []string{"effective-go"}, Files: files()}
	_, err := lifecycle.PlanRuleEdit(ready(model.Must, model.Active), uncite, moment())
	refusal(t, err, "gragas rule demote go.errors.9 --reason", "takes away its last source")
	p, err := lifecycle.PlanRuleEdit(ready(model.Must, model.Proposed), uncite, moment())
	if err != nil {
		t.Fatal(err)
	}
	if c := changeFor(t, p, "rule:go.errors.9", "sources{}"); !strings.Contains(c.Before, "effective-go") {
		t.Errorf("uncite change = %+v, want effective-go taken out", c)
	}
}

// TestARetiredRuleTakesAnUnciteAloneEvenOfItsLastSource: a retired rule is
// not live, so it may lose a source, its last one too, to free that source
// for removal; any other change is still refused with a hint at restore.
// Risk: a retired citation that pins a source no live rule needs, or a
// retired rule edited back to life by the back door.
func TestARetiredRuleTakesAnUnciteAloneEvenOfItsLastSource(t *testing.T) {
	t.Parallel()
	uncite := model.EditRule{ID: "go.errors.9", Uncite: []string{"effective-go"}, Files: files()}
	p, err := lifecycle.PlanRuleEdit(ready(model.Must, model.Retired), uncite, moment())
	if err != nil {
		t.Fatal(err)
	}
	if c := changeFor(t, p, "rule:go.errors.9", "sources{}"); !strings.Contains(c.Before, "effective-go") {
		t.Errorf("uncite change = %+v, want effective-go taken out", c)
	}
	owner := "team-b"
	for name, r := range map[string]model.EditRule{
		"an owner":           {ID: "go.errors.9", Owner: &owner, Files: files()},
		"an uncite and more": {ID: "go.errors.9", Uncite: []string{"effective-go"}, Owner: &owner, Files: files()},
		"a cite":             {ID: "go.errors.9", Cite: []string{"effective-go"}, Files: files()},
	} {
		_, err := lifecycle.PlanRuleEdit(ready(model.Must, model.Retired), r, moment())
		if err == nil {
			t.Errorf("%s on a retired rule was planned, want refused", name)
			continue
		}
		refusal(t, err, "gragas rule restore go.errors.9", "retired")
	}
}
