package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: status counts as enforced a must rule whose setting, file or
// checker a private rulebook's pin holds back.
func TestStatusDoesNotCountAnUncheckedPrivateRuleAsEnforced(t *testing.T) {
	t.Parallel()
	held := []model.Held{{Rule: "a.b.1", Standing: model.StandingEnforced}, {Rule: "a.b.2", Standing: model.StandingEnforced}, {Rule: "a.b.3", Standing: model.StandingReviewed}}
	said := notEnforced(held, map[model.RuleID]bool{"a.b.1": true, "a.b.3": true})
	if held[0].Standing != model.StandingPlanned || held[1].Standing != model.StandingEnforced || held[2].Standing != model.StandingReviewed {
		t.Errorf("held = %v", held)
	}
	if len(said) != 1 || !strings.HasSuffix(said[0], ": a.b.1") {
		t.Errorf("said %q", said)
	}
}

// Planted failure: holds.json counts such a rule as held where the tool's own
// config happens to hold the key.
func TestTheHoldsRecordDoesNotHoldAnUncheckedPrivateRule(t *testing.T) {
	t.Parallel()
	b := model.Binding{Tool: "standin", Key: "k"}
	from := holdsFrom{judged: []audit.Judged{{Rule: "a.b.1", Tool: "standin", Key: "k"}}}
	if why := notHeldIn(from)("a.b.1", b); why != "" {
		t.Fatalf("the control is not held: %q", why)
	}
	from.unchecked = map[model.RuleID]bool{"a.b.1": true}
	if notHeldIn(from)("a.b.1", b) == "" {
		t.Error("an unchecked rule is held")
	}
}
