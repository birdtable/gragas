package link_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

func explainBook() model.Book {
	return model.Book{
		Identity: model.RulebookIdentity{DocsURL: "https://docs.example/rules/", ExplorerURL: ""},
		Rules: []model.Rule{
			{ID: "go.errors.2", Status: model.Active, Aliases: []model.RuleID{"go.errors.7"}, Bindings: []model.Binding{
				{Tool: "lint-a", Target: model.TargetSource, Key: "wrap", Severity: model.SeverityError, Rung: 1, RunPoint: "edit"},
				{Tool: "lint-a", Target: model.TargetSource, Key: "review", Severity: model.SeverityError, Rung: model.MaxRung, RunPoint: "review", Pair: 1},
			}},
			{ID: "go.errors.3", Status: model.Active},
		},
	}
}

// TestExplainRuleReadsAnAliasAsItsRuleAndLinksOnlyWhereTheIdentityGivesABase:
// the alias answers the rule's current id and says so, a rung-6 binding with a
// pair reads reviewed and a lower one not run, the page is the base and the id
// with no doubled slash, and no explorer link is made from no base (S72).
func TestExplainRuleReadsAnAliasAsItsRuleAndLinksOnlyWhereTheIdentityGivesABase(t *testing.T) {
	t.Parallel()
	b := explainBook()
	e, ok := link.ExplainRule(b, nil, nil, nil, "go.errors.7")
	if !ok || e.Alias != "go.errors.2" || len(e.Rules) != 1 || e.Rules[0].Rule != "go.errors.2" {
		t.Fatalf("explained %+v, %v", e, ok)
	}
	r := e.Rules[0]
	if r.Page != "https://docs.example/rules/go.errors.2" || r.Explorer != "" {
		t.Errorf("links %q, %q", r.Page, r.Explorer)
	}
	if len(r.Bindings) != 2 || r.Bindings[0].Proof != model.TruthNotRun || r.Bindings[1].Proof != model.TruthReviewed {
		t.Errorf("bindings %+v", r.Bindings)
	}
	if _, ok := link.ExplainRule(b, nil, nil, nil, "go.errors.99"); ok {
		t.Error("an id no rule holds was explained")
	}
}

// TestExplainEntryNamesTheRulesAndNoRuleIsUnmapped.
func TestExplainEntryNamesTheRulesAndNoRuleIsUnmapped(t *testing.T) {
	t.Parallel()
	b := explainBook()
	if e := link.ExplainEntry(b, nil, nil, nil, "lint-a", "wrap"); e.Unmapped || len(e.Rules) != 1 {
		t.Errorf("held entry: %+v", e)
	}
	e := link.ExplainEntry(b, nil, nil, nil, "lint-a", "other")
	if !e.Unmapped || e.Tool != "lint-a" || e.Rules == nil || len(e.Rules) != 0 {
		t.Errorf("unmapped entry: %+v", e)
	}
}

// TestExplainRuleTellsTheProofTheGridGives: a binding the grid holds reads its
// truth there, a pass or a fail as much as a not run, and one the grid holds
// nothing of reads as before: not run below rung 6, reviewed at it.
func TestExplainRuleTellsTheProofTheGridGives(t *testing.T) {
	t.Parallel()
	b := explainBook()
	r := b.Rules[0]
	for name, truth := range map[string]model.Truth{"pass": model.TruthPass, "fail": model.TruthFail, "not run": model.TruthNotRun} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			grid := model.Grid{r.Bindings[0].Ref(r.ID): truth}
			e, ok := link.ExplainRule(b, grid, nil, nil, "go.errors.2")
			if !ok || len(e.Rules[0].Bindings) != 2 {
				t.Fatalf("explained %+v, %v", e, ok)
			}
			if got := e.Rules[0].Bindings[0].Proof; got != truth {
				t.Errorf("held binding: proof %s, want %s", got, truth)
			}
			if got := e.Rules[0].Bindings[1].Proof; got != model.TruthReviewed {
				t.Errorf("binding the grid holds nothing of: proof %s, want reviewed", got)
			}
		})
	}
}

// On an entry that a rule in force and a trial rule share, the explanation
// marks the trial rule as on trial, and that one alone.
// Risk: nothing a person can ask says that the rule that ends their build is
// on trial.
func TestExplainMarksTheTrialRuleOfASharedEntry(t *testing.T) {
	t.Parallel()
	bound := func(id model.RuleID, status model.Status) model.Rule {
		return model.Rule{ID: id, Strength: model.Must, Status: status, Bindings: []model.Binding{
			{Tool: "lint-a", Target: model.TargetSource, Key: "bans", Severity: model.SeverityError, Rung: 1, RunPoint: "edit"},
		}}
	}
	b := model.Book{Rules: []model.Rule{bound("go.a.1", model.Active), bound("go.a.2", model.Trial)}}
	held, err := link.Derive(b, nil, model.Chain{})
	if err != nil {
		t.Fatal(err)
	}
	e := link.ExplainEntry(b, nil, held, nil, "lint-a", "bans")
	marked := map[model.RuleID]bool{}
	for _, r := range e.Rules {
		marked[r.Rule] = slices.Contains(r.Marks, model.MarkTrial)
	}
	if len(marked) != 2 || marked["go.a.1"] || !marked["go.a.2"] {
		t.Errorf("trial marks %v, want go.a.2 alone: %+v", marked, e.Rules)
	}
}
