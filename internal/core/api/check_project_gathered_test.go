package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAMustRuleNoRecordedRunIsAskedForIsAFinding checks a rule that only a recorded run would show, in a project whose
// rows ask for none. Risk: a must rule goes unjudged and the check ends done.
func TestAMustRuleNoRecordedRunIsAskedForIsAFinding(t *testing.T) {
	t.Parallel()
	second := recordedRow("go.errors.2", "active", "value: compare-write, ")
	for name, c := range map[string]struct {
		in    recordedCase
		count int
		rule  model.RuleID
		said  string
	}{
		"one must rule":       {recordedCase{at: model.RunPush}, 1, "go.errors.1", "1 must rule is not judged: go.errors.1: no run recorded"},
		"two, in one":         {recordedCase{at: model.RunPush, rules: []model.Rule{second}}, 2, "", "2 must rules are not judged: go.errors.1, go.errors.2: no run recorded"},
		"should":              {recordedCase{at: model.RunPush, strength: "should"}, 0, "", ""},
		"on trial":            {recordedCase{at: model.RunPush, status: "trial"}, 0, "", ""},
		"before its point":    {recordedCase{at: model.RunCommit}, 0, "", ""},
		"a waiver":            {recordedCase{at: model.RunPush, ask: waiveBut(func(w *model.Skip, _ *waived) { w.Until = "2027-01-01" })}, 0, "", ""},
		"a run that shows it": {recordedCase{at: model.RunPush}, 0, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if name != "a run that shows it" {
				c.in.silent, c.in.none = true, true
			}
			got := c.in.check(t)
			f := ofKind(got, model.GateNotJudged)
			if c.count == 0 {
				if len(f) != 0 {
					t.Errorf("findings %+v, want none", f)
				}
				return
			}
			if len(f) != 1 || !f[0].Fails() || f[0].Rule != c.rule || f[0].Counts != c.count || !strings.Contains(f[0].Msg, c.said) {
				t.Errorf("findings %+v, want one of %d rules that fails: %q", f, c.count, c.said)
			}
			if way := "recorded on the rule's row of " + checksPath + " (add the row where there is none), or a waiver for the rule whose path is " + checksPath; f[0].Fix != way {
				t.Errorf("fix %q, want %q", f[0].Fix, way)
			}
			if got.NotJudged() < c.count {
				t.Errorf("not judged %d, want %d at least", got.NotJudged(), c.count)
			}
		})
	}
}
