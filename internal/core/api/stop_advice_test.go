package coreapi

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestAStopHandsOnWhetherItsHintIsAdvice: a stop of upgrade, of switch and of
// a ledger command says whether its hint is advice, and so does what each is
// made into: the refusal the command ends on before its plan, the error the
// plan under the lock ends on, and the way on that is read from that error. A
// refusal with no hint ends on status, which is a line to type.
//
// Risk: advice given up for the help where one word of it is hidden, or a line
// given with <name> in it, by whether the run held the lock.
func TestAStopHandsOnWhetherItsHintIsAdvice(t *testing.T) {
	t.Parallel()
	ended := func(end func(error) (*model.Refusal, bool, error)) func(*testing.T, error) (string, bool) {
		return func(t *testing.T, err error) (string, bool) {
			t.Helper()
			r, ok, err := end(err)
			if !ok || err != nil {
				t.Fatalf("control: ended %v, %v, want a refusal", ok, err)
			}
			return r.Hint(), r.Advice()
		}
	}
	next := func(_ *testing.T, err error) (string, bool) { return refusedNext(err) }
	planned := func(t *testing.T, err error) (string, bool) {
		t.Helper()
		nr, ok := errors.AsType[*apply.NotReadyError](upgradePlanError(err))
		if !ok {
			t.Fatalf("control: %v is not a plan that is not ready", err)
		}
		return nr.Hint, nr.Advice
	}
	for _, way := range []wayOn{advise("ask the maintainer"), toType("gragas explain a")} {
		stopped := &upgradeStop{word: model.Refused, msg: "no", wayOn: way}
		switched := &switchStop{word: model.Refused, msg: "no", wayOn: way}
		ledger := &ledgerStop{msg: "no", wayOn: way, cause: errors.New("refused")}
		waived := &project.WaiveRefused{}
		waived.Msg, waived.Hint, waived.Advice = "no", way.hint, way.advice
		for name, c := range map[string]struct {
			read func(*testing.T, error) (string, bool)
			err  error
		}{
			"upgrade, before the plan":       {ended(upgradeEnding), stopped},
			"upgrade, refused in the plan":   {ended(upgradeEnding), &apply.RefusedError{Reason: "no", Hint: way.hint, Advice: way.advice}},
			"upgrade, not ready in the plan": {ended(upgradeEnding), &apply.NotReadyError{Reason: "no", Hint: way.hint, Advice: way.advice}},
			"upgrade, under the lock":        {planned, &upgradeStop{word: model.NotReady, msg: "no", wayOn: way}},
			"upgrade's next":                 {next, stopped},
			"switch, before the plan":        {ended(switchEnding), switched},
			"switch's next":                  {next, switched},
			"a ledger's stop":                {ended(ledgerRefusal), ledger},
			"a waiver refused":               {ended(ledgerRefusal), waived},
			"a ledger's next":                {next, ledger},
			"a record not read":              {ended(ledgerRefusal), &unreadRecord{msg: "no", wayOn: way}},
		} {
			if hint, advice := c.read(t, c.err); hint != way.hint || advice != way.advice {
				t.Errorf("%s: %q, advice %v; want %q, %v", name, hint, advice, way.hint, way.advice)
			}
		}
	}
	if hint, advice := ended(upgradeEnding)(t, &apply.RefusedError{Reason: "no", Advice: true}); hint != statusLine || advice {
		t.Errorf("a refusal with no hint: %q, advice %v; want %q to type", hint, advice, statusLine)
	}
	rules := []model.Rule{{ID: "go.errors.1", Strength: model.Must}}
	for name, c := range map[string]struct {
		req    model.CountBaseline
		advice bool
	}{
		"a ledger's line":   {model.CountBaseline{ID: "a", Rule: "go.none.1", Tool: "linter", Count: 1, Counted: true, Owner: "o", ZeroBy: "2027-06-30", Ticket: "acme/api#12"}, false},
		"a ledger's advice": {model.CountBaseline{ID: "held", Count: 9, Counted: true}, true},
	} {
		have := model.Baselines{Format: project.BaselinesFormat, Baselines: []model.Baseline{{ID: "held", Rule: "go.errors.1", Tool: "linter", Count: 2, Owner: "o", ZeroBy: "2027-06-30"}}}
		_, err := project.CountBaseline(have, c.req, rules, "2026-12-09", "o")
		if hint, advice := ended(ledgerRefusal)(t, err); advice != c.advice {
			t.Errorf("%s: %q, advice %v, want %v", name, hint, advice, c.advice)
		}
	}
}
