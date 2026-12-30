package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestWhereARuleAppliesGivesItItsHeading: a rule that ceases to apply is
// loosened, one that begins to is tightened, and one whose release gives it
// another scope is changed; what is known to be looser comes first, and a rule
// left out before and after has no row for any of them.
func TestWhereARuleAppliesGivesItItsHeading(t *testing.T) {
	t.Parallel()
	const id = model.RuleID("ts.a")
	at := func(taken string, strength model.Strength) model.RuleStanding {
		return model.RuleStanding{Taken: taken, Strength: strength, Status: model.Active}
	}
	must, should, left := at(model.TakenYes, model.Must), at(model.TakenYes, model.Should), at(model.TakenLeftOut, model.Must)
	this, scoped := []model.RuleID{id}, []project.PlanScope{{Rule: id, Before: "everywhere", After: "kinds app"}}
	other := []project.PlanScope{{Rule: "ts.b", Before: "everywhere", After: "kinds app"}}
	for _, c := range []struct {
		name           string
		was, now       model.RuleStanding
		begins, ceases []model.RuleID
		scopes         []project.PlanScope
		want           string
	}{
		{"ceases", must, must, nil, this, nil, "Loosen: no longer applies here"},
		{"begins", must, must, this, nil, nil, "Tighten: now applies here"},
		{"stricter and ceases", should, must, nil, this, nil, "Loosen: should, now must; no longer applies here"},
		{"another scope", must, must, nil, nil, scoped, "Changed: where it applies has changed"},
		{"another scope, out of which the project falls", must, must, nil, this, scoped, "Loosen: no longer applies here; where it applies has changed"},
		{"another scope of another rule", must, must, nil, nil, other, ""},
		{"taken up and ceases", left, must, nil, this, nil, "Loosen: left out, now taken; no longer applies here"},
		{"left out before and after", left, left, nil, this, scoped, ""},
	} {
		delta, sections := project.RulePlan(project.PlanInput{
			Was: map[model.RuleID]model.RuleStanding{id: c.was}, Now: map[model.RuleID]model.RuleStanding{id: c.now},
			Begins: c.begins, Ceases: c.ceases, Scopes: c.scopes, Say: func(s string) string { return s },
		})
		got := ""
		for _, s := range sections[:5] {
			if len(s.Lines) > 0 {
				title, _, _ := strings.Cut(s.Title, " ")
				_, said, _ := strings.Cut(s.Lines[len(s.Lines)-1], "): ")
				got += title + ": " + said
			}
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if want := strings.Count(c.want, ";") + min(1, len(c.want)); len(delta.Changes) != want {
			t.Errorf("%s: the document holds %+v, want %d changes", c.name, delta.Changes, want)
		}
	}
}
