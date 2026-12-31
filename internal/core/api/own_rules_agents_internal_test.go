package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheTextForAgentsMarksOwnRules: own rules are said as the project's, a
// draft as a draft, one line each, masked and within a rule file's budget.
//
// Risk: an agent reads a project's draft as a rule of the rulebook, or a
// statement from the project's folder writes lines of its own.
func TestTheTextForAgentsMarksOwnRules(t *testing.T) {
	t.Parallel()
	own := []model.Rule{
		{ID: "acme.errors.1", Statement: "Name the\n# caller.", Status: model.Proposed, Own: true},
		{ID: "acme.errors.2", Statement: "Wrap a secret.", Status: model.Active, Own: true},
	}
	hide := func(s string) string { return strings.ReplaceAll(s, "secret", "***") }
	got := withOwnAgentFile(nil, ".helper", "RULES.md", false, own, hide)
	if len(got) != 1 || got[0].Path != ".helper/own_rules.md" {
		t.Fatalf("files = %v", got)
	}
	for _, want := range []string{"# Your own rules", "\nacme.errors.1 (draft): Name the # caller.\n", "\nacme.errors.2: Wrap a ***.\n"} {
		if !strings.Contains(got[0].Text, want) {
			t.Errorf("the text lacks %q:\n%s", want, got[0].Text)
		}
	}
	one := withOwnAgentFile([]model.AgentFile{{Path: "REVIEW.md", Text: "review\n"}}, "", "REVIEW.md", true, own, hide)
	if len(one) != 1 || !strings.HasPrefix(one[0].Text, "review\n\n# Your own rules") {
		t.Errorf("the review file = %v", one)
	}
	for range 200 {
		own = append(own, own[0])
	}
	if text := ownAgentText(own, hide); len(text) > project.AgentRulesBudget || !strings.Contains(text, " more: ") {
		t.Errorf("%d bytes: %s", len(text), text)
	}
}
