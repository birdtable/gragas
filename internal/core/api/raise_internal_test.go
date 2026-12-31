package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARaiseTakesWhatSharesItsEntry: raising one rule of an entry takes the
// value another holds there, and the plan says it by the rule's id; a rule that
// did not bind the key, and another entry, stay.
func TestARaiseTakesWhatSharesItsEntry(t *testing.T) {
	t.Parallel()
	row := func(rule model.RuleID, key string, held model.Severity) model.LockWait {
		return model.LockWait{Rule: rule, Tool: "lint", Target: "source", Key: key,
			Waiting: model.LockSetting{Severity: model.SeverityError}, Held: &model.LockSetting{Severity: held}}
	}
	lock := &model.LockRecord{Waits: []model.LockWait{row("go/a", "max", model.SeverityWarning), row("go/b", "max", model.SeverityWarning),
		row("go/c", "max", model.SeverityOff), row("go/d", "other", model.SeverityWarning)}}
	raised, err := raise(lock, model.Book{Rules: []model.Rule{{ID: "go/b", Aliases: []model.RuleID{"go/old"}}}}, "go/old")
	if err != nil {
		t.Fatal(err)
	}
	ids := func(rows []model.LockWait) (out []model.RuleID) {
		for _, w := range rows {
			out = append(out, w.Rule)
		}
		return out
	}
	if !slices.Equal(ids(raised), []model.RuleID{"go/b", "go/a"}) || !slices.Equal(ids(lock.Waits), []model.RuleID{"go/c", "go/d"}) {
		t.Errorf("raised %v, left %v", ids(raised), ids(lock.Waits))
	}
	said := raisedSections(raised, func(s string) string { return s })[0].Lines
	if len(said) != 2 || strings.Contains(said[0], "shares") || !strings.Contains(said[1], "go/a") || !strings.Contains(said[1], "shares that entry with go/b") {
		t.Errorf("the plan says %q", said)
	}
}

// TestARaiseTakesARowUnderTheRulesOldID: a row of the lock under an id the rule
// had before is raised by either id.
func TestARaiseTakesARowUnderTheRulesOldID(t *testing.T) {
	t.Parallel()
	for _, asked := range []string{"go/b", "go/old"} {
		lock := &model.LockRecord{Waits: []model.LockWait{{Rule: "go/old", Tool: "lint", Target: "source", Key: "max"}}}
		raised, err := raise(lock, model.Book{Rules: []model.Rule{{ID: "go/b", Aliases: []model.RuleID{"go/old"}}}}, asked)
		if err != nil || len(raised) != 1 || len(lock.Waits) != 0 {
			t.Errorf("%s: raised %v, left %v, %v", asked, raised, lock.Waits, err)
		}
	}
}
