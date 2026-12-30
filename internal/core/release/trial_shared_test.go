package release

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// A trial rule that did not change fails from the release in which a rule in
// force first holds its entry at error. Risk: a project fails by a rule no line
// of the release names.
func TestATrialRuleIsToldWhenItsEntryComesIntoForce(t *testing.T) {
	t.Parallel()
	bound := func(id model.RuleID, status model.Status, severity model.Severity) model.Rule {
		return model.Rule{ID: id, Status: status, Bindings: []model.Binding{{Tool: "golangci-lint", Target: "config", Key: "depguard", Severity: severity}}}
	}
	book := func(status model.Status, severity model.Severity) model.Book {
		return model.Book{Rules: []model.Rule{bound("r1", model.Trial, model.SeverityError), bound("r2", status, severity)}}
	}
	for name, c := range map[string]struct {
		was, now model.Book
		lines    int
	}{
		"the other is promoted at error":   {book(model.Trial, model.SeverityError), book(model.Active, model.SeverityError), 1},
		"the entry was held at error":      {book(model.Active, model.SeverityError), book(model.Active, model.SeverityError), 0},
		"the other is promoted at warning": {book(model.Trial, model.SeverityError), book(model.Active, model.SeverityWarning), 0},
	} {
		got := sharedError(Delta{}, c.was, c.now)
		if len(got.Rules) != c.lines {
			t.Errorf("%s: %d rules in the delta, want %d", name, len(got.Rules), c.lines)
			continue
		}
		if c.lines == 1 && (got.Rules[0].ID != "r1" || len(got.Rules[0].Bindings) != 1 || !got.Rules[0].Bindings[0].Shared) {
			t.Errorf("%s: %+v", name, got.Rules[0])
		}
	}
}
