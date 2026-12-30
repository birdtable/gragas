package contract_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheListedRulesSayWasOnlySinceARef: without --since no row has the field
// was and since is null; with it since names the ref and its commit, and every
// row has was, null for a new rule. Risk: a reader takes a whole list's rules
// for new ones, or can't say what a saved list was compared with.
func TestTheListedRulesSayWasOnlySinceARef(t *testing.T) {
	t.Parallel()
	row := model.ListedRule{Rule: "a.b.1", From: "made-up", Strength: model.Must, Status: model.Active, State: model.StateTextOnly}
	whole, err := contract.EncodeRules("made-up", "1.0.0", nil, []model.ListedRule{row})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(whole), `"was"`) || !strings.Contains(string(whole), `"since": null`) {
		t.Errorf("the whole list says was, or since is not null:\n%s", whole)
	}
	commit := strings.Repeat("a", 40)
	old := row
	old.Rule, old.Was = "a.b.2", &model.RuleStanding{Taken: model.TakenNot, Strength: model.Must, Status: model.Active}
	since, err := contract.EncodeRules("made-up", "1.0.0", &model.ListedSince{Ref: "old", Commit: commit}, []model.ListedRule{row, old})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"ref": "old"`, `"commit": "` + commit + `"`, `"was": null`, `"taken": "not_taken"`} {
		if !strings.Contains(string(since), want) {
			t.Errorf("no %q in:\n%s", want, since)
		}
	}
}

// TestTheListedRulesDifferencesKeepEachMember: a line stands under a rule and
// under its was with each member in its own place. Risk: the list names the
// person who approved a skip as its owner.
func TestTheListedRulesDifferencesKeepEachMember(t *testing.T) {
	t.Parallel()
	line := model.RuleDifference{Kind: model.DiffWaived, Path: "web", Reason: "the why", Owner: "the owner", ApprovedBy: "the approver", Until: "2027-01-31"}
	row := model.ListedRule{Rule: "a.b.1", From: "made-up", Strength: model.Must, Status: model.Active, State: model.StateTextOnly, Differences: []model.RuleDifference{line}}
	row.Was = &model.RuleStanding{Taken: model.TakenYes, Strength: model.Must, Status: model.Active, Differences: []model.RuleDifference{line}}
	doc, err := contract.EncodeRules("made-up", "1.0.0", &model.ListedSince{Ref: "old", Commit: strings.Repeat("a", 40)}, []model.ListedRule{row})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"kind": "waived"`, `"path": "web"`, `"reason": "the why"`, `"owner": "the owner"`, `"approved_by": "the approver"`, `"until": "2027-01-31"`} {
		if n := strings.Count(string(doc), want); n != 2 {
			t.Errorf("%s stands %d times, want once under the rule and once under was:\n%s", want, n, doc)
		}
	}
}
