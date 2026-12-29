package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func TestASkipByAnAliasIsOfTheRuleThatCarriesIt(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.new", Aliases: []model.RuleID{"go.old"}}}
	written := []model.Skip{{Rule: "go.old"}, {Rule: "go.typo"}}
	got := project.SkipsByRuleID(written, rules)
	if got[0].Rule != "go.new" || got[1].Rule != "go.typo" {
		t.Errorf("rules are %s and %s, want go.new and go.typo", got[0].Rule, got[1].Rule)
	}
	if written[0].Rule != "go.old" {
		t.Errorf("the pin's own list was changed to %s", written[0].Rule)
	}
}
