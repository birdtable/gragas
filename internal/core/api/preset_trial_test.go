package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// mustAndShould is twoRulesOneKey with go.errors.2 a should, for a may is never
// on trial; go.errors.1 is the must.
func mustAndShould(sev model.Severity) []model.Rule {
	r := twoRulesOneKey(sev)
	r[1].Strength = model.Should
	return r
}

// trialOf is rules, of mustAndShould, with the rule of the strength on trial.
func trialOf(rules []model.Rule, strength model.Strength) []model.Rule {
	r := slices.Clone(rules)
	for i := range r {
		if r[i].Strength == strength && r[i].Status == model.Active {
			r[i].Status = model.Trial
		}
	}
	return r
}

// TestAPresetEntryAnActiveRuleHoldsIsNoTrial: a plugin is told an entry is a
// trial only where no active rule holds it, whether the trial rule is before
// or after the active one. Risk: a plugin that writes an active rule's check
// at warning because a trial rule names it too.
func TestAPresetEntryAnActiveRuleHoldsIsNoTrial(t *testing.T) {
	t.Parallel()
	both := mustAndShould("error")
	for _, c := range []struct {
		name  string
		rules []model.Rule
		trial bool
	}{
		{"the first rule on trial", trialOf(both, "must"), false},
		{"the second rule on trial", trialOf(both, "should"), false},
		{"both rules on trial", trialOf(trialOf(both, "must"), "should"), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := presetCaptured(t, c.rules, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(entriesOf(got)) != 1 || entriesOf(got)[0].Trial != c.trial || !slices.Equal(entriesOf(got)[0].Rules, []string{"go.errors.1", "go.errors.2"}) {
				t.Errorf("entries = %+v, want one of both rules, trial %t", entriesOf(got), c.trial)
			}
		})
	}
}

// TestATrialRuleThatStatesAnActiveKeyOtherwiseIsAFinding: check ends on
// findings, with one conflict that names both rules, whichever is first, and
// the preset made meanwhile holds the active rule's statement, not as a trial.
// Risk: an active check lost to a trial rule with a green check.
func TestATrialRuleThatStatesAnActiveKeyOtherwiseIsAFinding(t *testing.T) {
	t.Parallel()
	both := mustAndShould("warning")
	for _, c := range []struct {
		name     string
		rules    []model.Rule
		active   string
		severity plugin.Severity
	}{
		{"the first rule on trial", trialOf(both, "must"), "go.errors.2", plugin.SeverityWarning},
		{"the second rule on trial", trialOf(both, "should"), "go.errors.1", plugin.SeverityError},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, root := linkCheckWorld(t, c.rules, true)
			out, ref := check(t, w, root, "origin/main")
			if ref != nil || out.Word() != model.Findings {
				t.Fatalf("word %q, refused %v", out.Word(), ref)
			}
			if got := linkKinds(out.Gate); !slices.Equal(got, []model.GateKind{model.GateConflict}) {
				t.Fatalf("the link's kinds %v, want one conflict: %+v", got, out.Gate)
			}
			if m := out.Gate[0].Msg; !strings.Contains(m, "is set differently by go.errors.1 and go.errors.2 (severity)") {
				t.Errorf("the finding: %s", m)
			}
			got, err := presetCaptured(t, c.rules, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(entriesOf(got)) != 1 || entriesOf(got)[0].Trial || entriesOf(got)[0].Severity == nil || *entriesOf(got)[0].Severity != c.severity ||
				!slices.Equal(entriesOf(got)[0].Rules, []string{c.active}) {
				t.Errorf("entries = %+v, want %s's statement alone, at %s", entriesOf(got), c.active, c.severity)
			}
		})
	}
}
