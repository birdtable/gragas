package lifecycle_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

// TestABindingOffCarriesItsReasonAndABareOffIsRefused: a bind at severity off
// with a reason writes the reason under the severity; one with no reason, and
// one that gives a reason at another severity, are refused naming --off-reason.
// Planted failure: a bare off let through writes an off with no why.
// Risk: an entry switched off in the rulebook that no reader can account for.
func TestABindingOffCarriesItsReasonAndABareOffIsRefused(t *testing.T) {
	t.Parallel()
	off := lintBinding(model.SeverityOff)
	off.Reason = "the formatter owns it"
	p, err := lifecycle.PlanBind(ready(model.Must, model.Proposed), model.BindRule{ID: "go.errors.9", Binding: off, Files: files()}, moment())
	if err != nil || len(p.Delta.Changes) != 1 {
		t.Fatalf("plan = %+v, err = %v", p, err)
	}
	if want := "severity: \"off\"\nreason: the formatter owns it\nrung: 1\n"; !strings.Contains(p.Delta.Changes[0].After, want) {
		t.Errorf("record:\n%s\nwant it to hold:\n%s", p.Delta.Changes[0].After, want)
	}
	bare := lintBinding(model.SeverityOff)
	_, err = lifecycle.PlanBind(ready(model.Must, model.Proposed), model.BindRule{ID: "go.errors.9", Binding: bare, Files: files()}, moment())
	if r := refusalOf(t, err); !strings.Contains(r.Msg, "no reason") || !strings.Contains(r.Hint, "--off-reason") {
		t.Errorf("a bare off: refusal %+v, want one naming the reason", r)
	}
	loud := lintBinding(model.SeverityError)
	loud.Reason = "why"
	_, err = lifecycle.PlanBind(ready(model.Must, model.Proposed), model.BindRule{ID: "go.errors.9", Binding: loud, Files: files()}, moment())
	if r := refusalOf(t, err); !strings.Contains(r.Msg, "reason") || !strings.Contains(r.Hint, "--off-reason") {
		t.Errorf("a reason at error: refusal %+v, want one naming the reason", r)
	}
}

// TestARebindToOffLoosensAndAReasonComesAndGoesWithIt: a move from info to
// off is a loosening refused until a decision is cited, and needs a reason;
// a move back from off to error drops the reason and needs no decision.
// Risk: an entry switched off with no decision (S70), or a reason left on an
// entry that is on.
func TestARebindToOffLoosensAndAReasonComesAndGoesWithIt(t *testing.T) {
	t.Parallel()
	off, errSev := model.SeverityOff, model.SeverityError
	why := "the formatter owns it"
	re := func(sev *model.Severity, reason *string, w *model.Why) model.RebindRule {
		return model.RebindRule{ID: "go.errors.9", Tool: "lint-a", Target: "config", Key: "wrap-errors", Severity: sev, Reason: reason, Why: w, Files: files()}
	}
	_, err := lifecycle.PlanRebind(bound(model.SeverityInfo), re(&off, &why, nil), moment())
	if r := refusalOf(t, err); !strings.Contains(r.Msg, "decision") {
		t.Errorf("info to off with no decision ends %q, want the decision", r.Msg)
	}
	if _, err := lifecycle.PlanRebind(bound(model.SeverityInfo), re(&off, nil, &model.Why{Cite: "taken"}), moment()); refusalOf(t, err).Hint == "" {
		t.Error("a move to off with no reason is not refused")
	}
	p, err := lifecycle.PlanRebind(bound(model.SeverityInfo), re(&off, &why, &model.Why{Cite: "taken"}), moment())
	if err != nil || len(p.Delta.Changes) != 2 || !strings.Contains(p.Delta.Changes[1].After, "reason: "+why) {
		t.Fatalf("info to off on a decision plans %+v (%v)", p.Delta, err)
	}
	offBook := ready(model.Must, model.Proposed, func(r *model.Rule) {
		b := lintBinding(model.SeverityOff)
		b.Reason = why
		r.Bindings = []model.Binding{b}
	})
	p, err = lifecycle.PlanRebind(offBook, re(&errSev, nil, nil), moment())
	if err != nil || len(p.Delta.Changes) != 2 || strings.Contains(p.Delta.Changes[1].After, "reason") {
		t.Errorf("off to error plans %+v (%v), want a record with no reason and no decision", p.Delta, err)
	}
}
