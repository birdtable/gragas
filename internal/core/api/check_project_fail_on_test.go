package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// checkFailingOn is what one check of a project ends on, run with the kinds given.
type checkFailingOn func(t *testing.T, failOn ...model.GateKind) model.ProjectCheck

// listedOnlyRuns are checks of projects that have a finding check only lists,
// by its kind, each alone or beside findings of kinds that end it.
func listedOnlyRuns() map[string]struct {
	kind model.GateKind
	run  checkFailingOn
} {
	const waivers = ".gragas/waivers.jsonl"
	of := func(rules []model.Rule, files map[string]string, edit func(*coreapi.ProjectAsk)) checkFailingOn {
		return func(t *testing.T, failOn ...model.GateKind) model.ProjectCheck {
			t.Helper()
			w, l := projectOf(t, rules, files, "go")
			a := tracked(t, w, l, files)
			a.FailOn = failOn
			if edit != nil {
				edit(&a)
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
	}
	should := changed(rule("go.errors.1", "active", "task", "gate"), func(r *model.Rule) { r.Strength = model.Should })
	return map[string]struct {
		kind model.GateKind
		run  checkFailingOn
	}{
		"a directive": {model.GateCounts, of(goRules(rule("go.errors.6", "active", "gragas", "directive")),
			map[string]string{"a.go": "package p\n\n//nolint:errcheck\nvar x = 1\n"}, nil)},
		"a file no longer read": {model.GateUnreadRecord, of(goRules(should), map[string]string{waivers: "{}\n"},
			func(a *coreapi.ProjectAsk) { a.Files = coreapi.ProjectNames{Waivers: waivers} })},
		"a should rule's config": {model.GateToolConfig, of(goRules(should), map[string]string{"Taskfile.yml": taskfileWith}, nil)},
		"a release that is not there": {model.GateNoBuildInstalled, func(t *testing.T, failOn ...model.GateKind) model.ProjectCheck {
			t.Helper()
			e := packageProjectOf(t)
			e.ask.Tiers, e.ask.FailOn = coreapi.LoadTiers(embedded(t).Ports().Assets), failOn
			got := e.run(t, "check")
			if got.err != nil {
				t.Fatal(got.err)
			}
			return got.check
		}},
	}
}

// TestFailOnEndsACheckOnAKindItOnlyLists: a finding of a kind that is only
// listed, of a should rule and of a release that is not on this machine among
// them, ends the check where the run names its kind, and only then. Naming
// another kind changes nothing.
//
// Risk: a run told to end on a kind ends done with a finding of it.
// Planted: checkProjectAt's answer returned without failOn.
func TestFailOnEndsACheckOnAKindItOnlyLists(t *testing.T) {
	t.Parallel()
	for name, c := range listedOnlyRuns() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, r := range []struct {
				failOn []model.GateKind
				fails  bool
			}{{nil, false}, {[]model.GateKind{model.GateCitedRuleMissing}, false}, {[]model.GateKind{c.kind}, true}, {model.ProjectKinds(), true}} {
				got := c.run(t, r.failOn...)
				found := ofKind(got, c.kind)
				if len(found) == 0 {
					t.Fatalf("no %s among %+v", c.kind, got.Findings)
				}
				for _, f := range found {
					if f.Fails() != r.fails {
						t.Errorf("with %q, %+v fails %t, want %t", r.failOn, f, f.Fails(), r.fails)
					}
				}
				if r.fails && got.Word() != model.Findings {
					t.Errorf("with %q the check ends %q, want findings", r.failOn, got.Word())
				}
			}
		})
	}
}

// TestFailOnFindsNothingOfItsOwn: a project with no finding ends done with
// every kind named.
//
// Risk: a stricter run that no project can pass.
func TestFailOnFindsNothingOfItsOwn(t *testing.T) {
	t.Parallel()
	files := map[string]string{"Taskfile.yml": "tasks:\n  gate:\n    cmds: [go test ./...]\n"}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), files, "go")
	a := tracked(t, w, l, files)
	a.FailOn = model.ProjectKinds()
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Findings) != 0 || got.Word() != model.Done {
		t.Errorf("ends %q with %+v, want done with nothing found", got.Word(), got.Findings)
	}
}

// TestFailOnBringsBackNothingAWaiverCleared: with every kind named, a recorded
// run's fault and a refused run whose rule has a live waiver end no check, and
// the same two without the waiver do.
//
// Risk: --fail-on turns a waived run red, or a waiver hides what it doesn't
// stand for.
func TestFailOnBringsBackNothingAWaiverCleared(t *testing.T) {
	t.Parallel()
	fault := slices.Clone(goodItems())
	fault[2] = strings.Replace(fault[2], "conflict", "not-found", 1)
	waiver := waiveBut(func(w *model.Skip, _ *waived) { w.Rule, w.Until = "go.errors.1", "2027-01-01" })
	for name, c := range map[string]struct {
		in   recordedCase
		kind model.GateKind
	}{
		"a fault":       {recordedCase{items: fault}, model.GateRecordedRunFault},
		"a refused run": {recordedCase{tree: strings.Repeat("f", 40)}, model.GateRecordedRunRefused},
	} {
		for _, waived := range []bool{false, true} {
			in := c.in
			in.at, in.failOn = model.RunPush, model.ProjectKinds()
			if waived {
				in.ask = waiver
			}
			got := in.check(t)
			if listed, fails := ends(got, c.kind); listed == waived || fails == waived {
				t.Errorf("%s, waived %v: listed %v, fails %v: %+v", name, waived, listed, fails, got.Findings)
			}
			if said := strings.Contains(everyWord(t, got), "; a waiver stands for it"); said != waived {
				t.Errorf("%s, waived %v: the waiver is said %v", name, waived, said)
			}
		}
	}
}
