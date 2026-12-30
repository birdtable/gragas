package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// ends is whether a finding of the kind is listed, and whether one of it ends the check.
func ends(p model.ProjectCheck, kind model.GateKind) (listed, fails bool) {
	for _, f := range p.Findings {
		if f.Kind == kind {
			listed, fails = true, fails || f.Fails()
		}
	}
	return listed, fails
}

// TestOnlyAMustRulesRecordedFindingEndsTheCheck checks a fault, a refused run and a run of no rule against the rule's
// strength and the waivers. What a waiver clears is said in a line and is no finding, so --fail-on of its kind doesn't
// bring it back. Risk: a should rule ends a check, or a waiver of one rule clears another's fault.
func TestOnlyAMustRulesRecordedFindingEndsTheCheck(t *testing.T) {
	t.Parallel()
	fault := slices.Clone(goodItems())
	fault[2] = strings.Replace(fault[2], "conflict", "not-found", 1)
	waive := func(rule, expiry string) func(*porttest.World, *model.HeldCheck, *waived) {
		return waiveBut(func(w *model.Skip, _ *waived) { w.Rule, w.Until = rule, expiry })
	}
	noRow := func(_ *porttest.World, row *model.HeldCheck, _ *waived) { row.Command = "shelf show" }
	other := strings.Repeat("f", 40)
	// Both ask hooks: the change to the row, and a live waiver of the must rule.
	andWaived := func(change func(*porttest.World, *model.HeldCheck, *waived)) func(*porttest.World, *model.HeldCheck, *waived) {
		return func(w *porttest.World, row *model.HeldCheck, more *waived) {
			change(w, row, more)
			waive("go.errors.1", "2027-01-01")(w, row, more)
		}
	}
	unread := func(_ *porttest.World, row *model.HeldCheck, _ *waived) {
		row.Recorded = &model.HeldRecorded{Minimums: map[string]int64{"parcels": 3}}
	}
	later := goRules(changed(recordedRow("go.errors.2", "active", "compare-write"), func(r *model.Rule) { r.Bindings[0].RunPoint = "release" }))
	// An import that reads nothing, under a hook that did not see the planted entry start a child.
	blind := []string{
		`{"item":"entry-list","entries":["."],"loader_told":"by the url"}`,
		`{"item":"entry-import","entry":".","fresh":true,"loaded":true,"reads":0,"sockets":0,"env":0,"timers":0,"children":0}`,
		`{"item":"planted-import","reads":1,"sockets":1,"env":1,"timers":1,"children":0}`,
	}
	for name, c := range map[string]struct {
		in    recordedCase
		kind  model.GateKind
		fails bool
		said  string // a waiver's words, whose finding is then a line and no finding
	}{
		"must, fault":                        {recordedCase{items: fault}, model.GateRecordedRunFault, true, ""},
		"must, a plant the hook did not see": {recordedCase{judge: "quiet-import", items: blind}, model.GateRecordedRunMissing, true, ""},
		"should, fault": {
			recordedCase{items: fault, strength: "should"}, model.GateRecordedRunFault, false, "",
		},
		"should, refused run": {
			recordedCase{tree: other, strength: "should"}, model.GateRecordedRunRefused, false, "",
		},
		"must, fault, its waiver": {
			recordedCase{items: fault, ask: waive("go.errors.1", "2027-01-01")}, model.GateRecordedRunFault, false, "; a waiver stands for it",
		},
		"must, refused run, its waiver": {
			recordedCase{tree: other, ask: waive("go.errors.1", "2027-01-01")}, model.GateRecordedRunRefused, false, "; a waiver stands for it",
		},
		"must, fault, its waiver past its day": {
			recordedCase{items: fault, ask: waive("go.errors.1", "2026-01-01")}, model.GateRecordedRunFault, true, "",
		},
		"must, fault, a waiver of another rule": {
			recordedCase{items: fault, ask: waive("go.errors.2", "2027-01-01")}, model.GateRecordedRunFault, true, "",
		},
		"a run of no rule, a must among them": {recordedCase{ask: noRow}, model.GateRecordedRunRefused, true, ""},
		"a run of no rule, should alone":      {recordedCase{ask: noRow, strength: "should"}, model.GateRecordedRunRefused, false, ""},
		"a run of no rule, the must's waiver": {recordedCase{ask: andWaived(noRow)}, model.GateRecordedRunRefused, true, ""},
		"a run of no rule, the must not yet at its point": {
			recordedCase{ask: noRow, strength: "should", rules: later}, model.GateRecordedRunRefused, false, "",
		},
		"a refused row, the must's waiver": {recordedCase{ask: andWaived(unread)}, model.GateRecordedRunRefused, true, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c.in.at = model.RunPush
			got := c.in.check(t)
			if listed, fails := ends(got, c.kind); listed != (c.said == "") || fails != c.fails {
				t.Errorf("listed %v, fails %v, want %v, %v: %+v", listed, fails, c.said == "", c.fails, got.Findings)
			}
			if said := everyWord(t, got); !strings.Contains(said, c.said) {
				t.Errorf("%q is not said: %s", c.said, said)
			}
		})
	}
}

// TestAWeakerRowOfAShouldRuleEndsNoCheck drops the run of a must rule and of a should rule, in a release and in a
// rulebook that is a folder. Risk: a released should rule ends a check, or one change lowers a folder's rule, drops its
// run and passes.
func TestAWeakerRowOfAShouldRuleEndsNoCheck(t *testing.T) {
	t.Parallel()
	const was = `{"checks":[{"command":"shelf prove","recorded":{},"rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	held := goRules(rule("go.errors.1", "active", "gragas", "record-store-mutation-1"))
	now := []model.HeldCheck{{Rule: "go.errors.1", Command: "shelf prove", Wired: model.HeldWired{File: ".husky/pre-push"}}}
	should := goRules(changed(held[0], func(r *model.Rule) { r.Strength = model.Should }))
	waived := []model.Skip{skipAt("go.errors.1", checksPath, "2027-01-01")}
	for name, c := range map[string]struct {
		book          []model.Rule
		waivers       []model.Skip
		release       bool
		listed, fails bool
	}{
		"must, released":           {held, nil, true, true, true},
		"should, released":         {should, nil, true, true, false},
		"should, a folder":         {should, nil, false, true, true},
		"should, a folder, waived": {should, waived, false, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := checkedFromBase(t, c.book, was, now, c.waivers, c.release)
			if listed, fails := ends(got, model.GateRecordedAskWeakened); listed != c.listed || fails != c.fails {
				t.Errorf("listed %v, fails %v, want %v, %v: %+v", listed, fails, c.listed, c.fails, got.Findings)
			}
			if c.waivers != nil && !strings.Contains(everyWord(t, got), "a waiver stands for it") {
				t.Errorf("the waived row is not listed: %+v", got.NotChecked)
			}
		})
	}
}
