package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAnUpgradeTakesAPairsSkipToTheNewRule: the next release has another rule
// where a skipped one was, under a new number and with no old id. The pin pairs
// the two, so the upgrade moves the line to the new one.
// Planted failure: the plan reads the releases without the pairs, names the
// line as left out of nothing and lets the new rule in.
func TestAnUpgradeTakesAPairsSkipToTheNewRule(t *testing.T) {
	t.Parallel()
	const old, now = "second:std.errors.2", "second:std.errors.22"
	s := setUpSeveral(t)
	s.skips(t, old)
	s.holds(t, "same", []map[string]string{{"old": old, "new": now}}, nil)
	next := secondBook(t)
	next.Rules = slices.Clone(next.Rules)
	next.Rules[1].ID = model.RuleID(strings.TrimPrefix(now, "second:"))
	s.releases(t, secondFrom, "1.1.0", next)
	s.moved(t, "second")
	if pin := s.files(t)[0]; !strings.Contains(pin, `"rule": "`+now+`"`) {
		t.Errorf("the pin holds %s", pin)
	}
}
