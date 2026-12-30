package project_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleStandsUnderOneHeadingOfAPlan: each way a rule differs puts it under
// one heading, and what is known to be looser comes first.
func TestARuleStandsUnderOneHeadingOfAPlan(t *testing.T) {
	t.Parallel()
	stand := func(taken string, strength model.Strength, ds ...model.RuleDifference) *model.RuleStanding {
		return &model.RuleStanding{Taken: taken, Strength: strength, Status: model.Active, Differences: ds}
	}
	must, should := stand(model.TakenYes, model.Must), stand(model.TakenYes, model.Should)
	skip := model.RuleDifference{Kind: model.DiffLeftOut, Path: "web"}
	ending, reworded := skip, skip
	ending.Kind, ending.Until, reworded.Reason = model.DiffWaived, "2027-01-31", "another reason"
	whole, wholeEnding := skip, ending
	whole.Path, wholeEnding.Path = ".", "."
	later := ending
	later.Until = "2027-03-31"
	trial := stand(model.TakenYes, model.Must)
	trial.Status = model.Trial
	setting := []project.PlanSetting{{Rule: "ts.a", Tool: "eslint", Key: "max-len", Before: "100", After: "80"}}
	for _, c := range []struct {
		name     string
		was, now *model.RuleStanding
		settings []project.PlanSetting
		want     string
	}{
		{"new", nil, must, nil, "Add"},
		{"a part taken", stand(model.TakenNot, model.Must), must, nil, "Add"},
		{"gone", must, nil, nil, "Drop"},
		{"a part given up", must, stand(model.TakenNot, model.Must), nil, "Drop"},
		{"should to must", should, must, nil, "Tighten"},
		{"must to should", must, should, nil, "Loosen"},
		{"a skip put in", must, stand(model.TakenYes, model.Must, skip), nil, "Loosen"},
		{"a skip taken away", stand(model.TakenYes, model.Must, skip), must, nil, "Tighten"},
		{"tighter and skipped", should, stand(model.TakenYes, model.Must, skip), nil, "Loosen"},
		{"trial to active", trial, must, nil, "Tighten"},
		{"active to trial", must, trial, nil, "Loosen"},
		{"should to may", should, stand(model.TakenYes, model.May), nil, "Loosen"},
		{"a skip for good that gets a last day", stand(model.TakenLeftOut, model.Must, whole), stand(model.TakenYes, model.Must, wholeEnding), nil, "Tighten"},
		{"a skip with a last day that is for good", stand(model.TakenYes, model.Must, wholeEnding), stand(model.TakenLeftOut, model.Must, whole), nil, "Loosen"},
		{"left out and left out, of another strength", stand(model.TakenLeftOut, model.Should, whole), stand(model.TakenLeftOut, model.Must, whole), nil, "Changed"},
		{"a skip that ends later still", stand(model.TakenYes, model.Must, ending), stand(model.TakenYes, model.Must, later), nil, "Loosen"},
		{"a setting alone", must, must, setting, "Changed"},
		{"tighter with a setting", should, must, setting, "Tighten"},
		{"the same", must, must, nil, ""},
		{"new and left out", nil, stand(model.TakenLeftOut, model.Must, skip), nil, "Add"},
		{"a skip that ends sooner", stand(model.TakenYes, model.Must, skip), stand(model.TakenYes, model.Must, ending), nil, "Tighten"},
		{"a skip that ends later", stand(model.TakenYes, model.Must, ending), stand(model.TakenYes, model.Must, skip), nil, "Loosen"},
		{"a skip with other words", stand(model.TakenYes, model.Must, skip), stand(model.TakenYes, model.Must, reworded), nil, "Changed"},
		{"a setting of a rule that is left out", stand(model.TakenLeftOut, model.Must, whole), stand(model.TakenLeftOut, model.Must, whole), setting, ""},
		{"a subject not taken before or after", stand(model.TakenNot, model.Should), stand(model.TakenNot, model.Must), nil, ""},
		{"new in a subject not taken", nil, stand(model.TakenNot, model.Must), nil, ""},
	} {
		was, now := map[model.RuleID]model.RuleStanding{}, map[model.RuleID]model.RuleStanding{}
		if c.was != nil {
			was["ts.a"] = *c.was
		}
		if c.now != nil {
			now["ts.a"] = *c.now
		}
		delta, sections := project.RulePlan(project.PlanInput{Was: was, Now: now, Settings: c.settings, Say: func(s string) string { return s }})
		var under []string
		for _, s := range sections[:5] {
			if len(s.Lines) > 0 {
				title, _, _ := strings.Cut(s.Title, " ")
				under = append(under, title)
			}
		}
		if got := strings.Join(under, " "); got != c.want {
			t.Errorf("%s: under %q, want %q", c.name, got, c.want)
		}
		if (len(delta.Changes) > 0) != (c.want != "") {
			t.Errorf("%s: the document holds %d changes", c.name, len(delta.Changes))
		}
		if c.settings != nil && c.want != "" && !slices.ContainsFunc(delta.Changes, func(ch model.Change) bool { return ch.Field == "setting" }) {
			t.Errorf("%s: the document holds no setting", c.name)
		}
		if counted := sections[len(sections)-1].Title == "Not taken"; counted != (c.name == "new in a subject not taken") {
			t.Errorf("%s: a count of rules not taken: %t", c.name, counted)
		}
	}
}

// TestAPlanSaysWhatItTouchesInBothForms: a skip that stands through the change
// and the project's own lines are named with what became of their rule, only
// for a rule under a heading, and a listed word is hidden in the shown form
// alone.
func TestAPlanSaysWhatItTouchesInBothForms(t *testing.T) {
	t.Parallel()
	const touches = "Your decisions it touches"
	skip := model.RuleDifference{Kind: model.DiffLeftOut, Path: "acme/web"}
	at := func(s model.Strength, ds ...model.RuleDifference) model.RuleStanding {
		return model.RuleStanding{Taken: model.TakenYes, Strength: s, Status: model.Active, Differences: ds}
	}
	own := func(rule model.RuleID, line int, word model.OwnWord) project.PlanOwn {
		return project.PlanOwn{Rule: rule, File: "acme/lint.json", Line: line, Word: word}
	}
	_, sections := project.RulePlan(project.PlanInput{
		Was: map[model.RuleID]model.RuleStanding{"ts.a": at(model.Should, skip), "ts.b": at(model.Must, skip), "ts.gone": at(model.Must, skip)},
		Now: map[model.RuleID]model.RuleStanding{"ts.a": at(model.Must, skip), "ts.b": at(model.Must, skip), "ts.new": at(model.Must)},
		Own: []project.PlanOwn{own("ts.a", 3, model.OwnWeaker), own("ts.a", 0, model.OwnUnjudged), own("ts.b", 4, model.OwnWeaker), own("ts.gone", 5, model.OwnWeaker)},
		Say: func(s string) string { return strings.ReplaceAll(s, "acme", "[masked]") },
	})
	at5 := sections[5]
	want := []string{
		"skip of ts.a in acme/web, for good: the rule is tightened",
		"your own line acme/lint.json:3 on ts.a: the rule is tightened, and it is weaker than the release",
		"your own line acme/lint.json on ts.a: the rule is tightened, and gragas can't tell its effect",
		"skip of ts.gone in acme/web, for good: the rule is dropped",
	}
	if at5.Title != touches || !slices.Equal(at5.Lines, want) {
		t.Errorf("%s\n%s\nwant\n%s", at5.Title, strings.Join(at5.Lines, "\n"), strings.Join(want, "\n"))
	}
	for i, line := range want {
		if shown := strings.ReplaceAll(line, "acme", "[masked]"); at5.Shown.Lines[i] != shown {
			t.Errorf("shown as %q, want %q", at5.Shown.Lines[i], shown)
		}
	}
}
