package proof_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// daySaid is the day that is said beside an answer, empty where none is.
func daySaid(v proof.RecordVerdict) string {
	at := slices.IndexFunc(v.Uncompared, func(p proof.RecordPart) bool { return p.Why == "the run began" })
	if at < 0 || len(v.Uncompared[at].Labels) != 1 || v.Uncompared[at].Labels[0].Key != "on" {
		return ""
	}
	return v.Uncompared[at].Labels[0].Text
}

// TestARunIsHeldToTheDayOfItsCheck holds a good run that began on the last of March 2030, in UTC, to checks of other
// days. A run whose judge counts an age is no older than 30 days and no younger than its check; one that says how far
// a module lies behind has no such limit. Each says the day the run began.
//
// Risk: an old run, or one whose clock is wrong, shows for good that what it fetched is new enough.
func TestARunIsHeldToTheDayOfItsCheck(t *testing.T) {
	t.Parallel()
	const old, ahead, noDay = "the run is older than 30 days, run it again", "the run began after the day of this check",
		"this check was given no day, so nobody can say how old the run is"
	for name, c := range map[string]struct {
		today  string
		answer proof.RecordAnswer
		why    string
	}{
		"the day itself":     {"2030-03-31", proof.RecordNothingFound, ""},
		"30 days after":      {"2030-04-30", proof.RecordNothingFound, ""},
		"31 days after":      {"2030-05-01", proof.RecordNotChecked, old},
		"the day before":     {"2030-03-30", proof.RecordRefused, ahead},
		"no day":             {"", proof.RecordNotChecked, noDay},
		"a day that is none": {"soon", proof.RecordNotChecked, noDay},
	} {
		for _, j := range goodSupply() {
			t.Run(j.judge+", "+name, func(t *testing.T) {
				t.Parallel()
				run, ask := heldRun(t, j)
				run.Record.Began, ask.Today = supplyBegan, c.today
				answer, why := c.answer, c.why
				if j.judge == "module-lag" {
					answer, why = proof.RecordNothingFound, ""
				}
				v := proof.HoldRecorded(run, ask)
				if v.Answer != answer || why != "" && !said(v, answer, why) {
					t.Errorf("got %+v, want %d: %s", v, answer, why)
				}
				if day := daySaid(v); day != "2030-03-31" {
					t.Errorf("the day said is %q, want the day the run began in UTC: %+v", day, v.Uncompared)
				}
			})
		}
	}
}

// TestADayIsAskedOfNoOtherRun: a run whose judge reads no day is held with no day given, and none is said. An example
// has no check whose day it could be held to. A began that is no time stays the judge's to refuse.
//
// Risk: a run that shows its rule is not checked for a day nobody reads, or a run with no day passes.
func TestADayIsAskedOfNoOtherRun(t *testing.T) {
	t.Parallel()
	other, ask := heldRun(t, everyGood()[0])
	if v := proof.HoldRecorded(other, ask); v.Answer != proof.RecordNothingFound || daySaid(v) != "" {
		t.Errorf("another judge's run: %+v", v)
	}
	for _, j := range goodSupply() {
		run, ask := heldRun(t, j)
		run.Record.Began, run.Run.Tree, ask.Example = supplyBegan, "", true
		if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordNothingFound || daySaid(v) != "" {
			t.Errorf("an example of %s: %+v", j.judge, v)
		}
		run, ask = heldRun(t, j)
		ask.Today = "2030-03-31"
		if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordRefused || daySaid(v) != "" {
			t.Errorf("a began that is no time, %s: %+v", j.judge, v)
		}
	}
}

// TestManifestsLeftOutAreCounted: their number is said beside the answer of each judge that reads manifests, and it
// changes no answer.
//
// Risk: a package of the project in a folder called vendor is passed over in silence.
func TestManifestsLeftOutAreCounted(t *testing.T) {
	t.Parallel()
	const words = "passed over, for they lie under a folder named testdata, vendor or node_modules"
	for _, good := range []func() side{func() side { return dependenciesGood(nil) }, modulesGood} {
		for _, n := range []int64{0, 2} {
			j := good()
			j.facts.LeftOut = n
			v := judgeSupply(t, j, supplyBegan)
			if count, told := numbers(v)[words]; v.Answer != proof.RecordNothingFound || count != n || told != (n > 0) {
				t.Errorf("%s, %d left out: %+v", j.judge, n, v)
			}
		}
	}
}
