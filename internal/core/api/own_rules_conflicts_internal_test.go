package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAnOwnSettingThatDiffersIsRefused: an own rule that sets a key of the
// rulebook another way is refused; the same setting, a stricter one that
// tightens, and a conflict between two rules of the rulebook are not.
//
// Risk: a project's rule takes a check of the rulebook away without saying so.
func TestAnOwnSettingThatDiffersIsRefused(t *testing.T) {
	t.Parallel()
	rule := func(id string, own bool, severity, tightens string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Own: own, Status: model.Active, Bindings: []model.Binding{
			{Tool: "task", Target: "config", Key: "gate", Severity: model.Severity(severity), Tightens: model.RuleID(tightens)},
		}}
	}
	theirs := rule("go.errors.1", false, "error", "")
	for _, c := range []struct {
		name    string
		rules   []model.Rule
		refused bool
	}{
		{"another severity", []model.Rule{theirs, rule("acme.errors.1", true, "warning", "")}, true},
		{"the same", []model.Rule{theirs, rule("acme.errors.1", true, "error", "")}, false},
		{"stricter, tightening", []model.Rule{rule("go.errors.1", false, "warning", ""), rule("acme.errors.1", true, "error", "go.errors.1")}, false},
		{"the rulebook's own", []model.Rule{theirs, rule("go.errors.2", false, "warning", "")}, false},
	} {
		err := ownConflicts(t.Context(), port.Ports{}, "", []string{"part:go"}, model.Book{Rules: c.rules})
		if (err != nil) != c.refused {
			t.Errorf("%s: %v", c.name, err)
		}
		if c.refused && err != nil && (!strings.Contains(err.Error(), "go.errors.1") || !strings.Contains(err.Error(), "acme.errors.1") || !strings.Contains(err.Error(), "gate")) {
			t.Errorf("%s: the refusal does not name both rules and the key: %v", c.name, err)
		}
	}
}

// TestBansThatJoinAreNoOwnConflict: an own list ban and one of the rulebook on
// one key, members of different names, are no conflict where the tool's plugin
// says the option's members add.
//
// Risk: a project can add no ban of its own beside the rulebook's.
func TestBansThatJoinAreNoOwnConflict(t *testing.T) {
	t.Parallel()
	ban := func(id string, own bool, list string) model.Rule {
		return model.Rule{ID: model.RuleID(id), Own: own, Status: model.Active, Bindings: []model.Binding{
			{Tool: "lint", Target: "source", Key: "depguard", Severity: model.SeverityError, Options: map[string]any{"rules": map[string]any{list: "banned"}}},
		}}
	}
	shared := keysShared(model.Book{Rules: []model.Rule{ban("go.imports.1", false, "theirs"), ban("acme.imports.1", true, "ours")}})
	adds := func(string, string) []string { return []string{"rules"} }
	if got := link.Conflicts(link.Told(shared, adds), nil); len(got) != 0 {
		t.Errorf("two lists that add up are %v", got)
	}
	if got := link.Conflicts(shared, nil); len(got) != 1 {
		t.Errorf("without the plugin's word they are %v, want one conflict", got)
	}
}

// TestAnOwnSettingMeetsOnlyRulesTheProjectFollows: a rule of a part the pin
// does not name is not compared with an own rule, and one of a part it names,
// by itself or by a tag that implies it, is.
//
// Risk: a project is refused for a rule that never holds in it.
func TestAnOwnSettingMeetsOnlyRulesTheProjectFollows(t *testing.T) {
	t.Parallel()
	rule := func(id string, own bool, severity model.Severity) model.Rule {
		return model.Rule{ID: model.RuleID(id), Own: own, Status: model.Active, Bindings: []model.Binding{
			{Tool: "task", Target: "config", Key: "gate", Severity: severity},
		}}
	}
	book := model.Book{Rules: []model.Rule{rule("ts.errors.1", false, model.SeverityError), rule("acme.errors.1", true, model.SeverityWarning)}}
	for tag, refused := range map[string]bool{"part:ts": true, "part:go": false} {
		if err := ownConflicts(t.Context(), port.Ports{}, "", []string{tag}, book); (err != nil) != refused {
			t.Errorf("with %s: %v", tag, err)
		}
	}
}

// TestARulebooksTrialRuleGivesWayToAnOwnRule: a rule of the rulebook on trial
// that sets a key another way than an active own rule is not refused, as the
// build lets the trial rule give way.
//
// Risk: a rule the rulebook only tries out stops a project's own.
func TestARulebooksTrialRuleGivesWayToAnOwnRule(t *testing.T) {
	t.Parallel()
	rule := func(id string, own bool, status model.Status, severity model.Severity) model.Rule {
		return model.Rule{ID: model.RuleID(id), Own: own, Status: status, Bindings: []model.Binding{
			{Tool: "task", Target: "config", Key: "gate", Severity: severity},
		}}
	}
	book := model.Book{Rules: []model.Rule{rule("go.errors.1", false, model.Trial, model.SeverityError), rule("acme.errors.1", true, model.Active, model.SeverityWarning)}}
	if err := ownConflicts(t.Context(), port.Ports{}, "", []string{"part:go"}, book); err != nil {
		t.Errorf("refused: %v", err)
	}
}
