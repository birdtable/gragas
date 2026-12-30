package release_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// governedGate is a clean gate whose branch changes trial_releases from 2 to
// 9, with the entries of es after the branch's own two.
func governedGate(t testing.TB, es ...entry) release.GateIn {
	t.Helper()
	in := cleanGate(t)
	in.History, _ = historyOf(t, append(append(baseEntries(), branchEntries()...), es...)...)
	in.Book.Decisions = []model.Decision{{Slug: "longer"}}
	in.Book.Identity.Governance.TrialReleases = 9
	return in
}

func governEntry(to, decision string) entry {
	return entry{kind: "govern", entity: release.GovernanceEntity + "trial_releases", field: "trial_releases", to: to, decision: decision}
}

// TestAGovernanceChangeWithItsEntryIsNoFinding: the value the branch leaves
// is the one the last entry of the field records, on a decision the rulebook
// holds. Without such an entry the change is one made by hand.
// Risk: the gate takes a change with no record, or refuses the command's own.
func TestAGovernanceChangeWithItsEntryIsNoFinding(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		es    []entry
		found bool
	}{
		{"no entry", nil, true},
		{"its entry", []entry{governEntry("9", "longer")}, false},
		{"the last of two", []entry{governEntry("5", "longer"), governEntry("9", "longer")}, false},
		{"changed by hand after", []entry{governEntry("5", "longer")}, true},
		{"an earlier value put back", []entry{governEntry("9", "longer"), governEntry("5", "longer")}, true},
		{"a decision not held", []entry{governEntry("9", "other")}, true},
		{"no decision", []entry{governEntry("9", "")}, true},
	} {
		got := release.Gate(governedGate(t, tc.es...))
		var want []model.GateKind
		if tc.found {
			want = []model.GateKind{model.GateGovernance}
		}
		if !slices.Equal(kindsOf(got), want) {
			t.Errorf("%s: %v, want %v: %+v", tc.name, kindsOf(got), want, got)
		}
	}
}

// TestAnEntryDoesNotSetTheBranchsOwnTrialWindow: a new trial_releases with its
// entry is taken, and the branch's trials are still judged by the merge
// base's number.
// Risk: the command becomes the way to switch the trial finding off.
func TestAnEntryDoesNotSetTheBranchsOwnTrialWindow(t *testing.T) {
	t.Parallel()
	es := append(baseEntries(), entry{kind: "trial", entity: "rule:go.errors.1", status: model.Trial})
	base, ds := historyOf(t, es...)
	in := governedGate(t)
	in.BaseHistory = base
	in.History, _ = historyOf(t, append(es, governEntry("9", "longer"))...)
	in.Book.Rules = []model.Rule{{ID: "go.errors.1", Status: model.Trial}}
	in.Releases = []release.Release{{Name: "v1.1.0", Entries: ds}, {Name: "v1.2.0", Entries: ds}}
	got := release.Gate(in)
	if want := []model.GateKind{model.GateTrial}; !slices.Equal(kindsOf(got), want) {
		t.Fatalf("%v, want %v: %+v", kindsOf(got), want, got)
	}
}

// TestARuleTheBranchPromotedIsStillHeldToTheMergeBasesWindow: a rule that the
// merge base has on trial and the branch has active is judged by the merge
// base's trial_releases, unless the entry that made it
// active names a decision the rulebook holds: a late promotion stands on one.
// A window the branch raised, with its entry, changes nothing of this.
// Risk: the branch raises its own window, makes the rule active by hand or on
// no decision, and no finding is left.
func TestARuleTheBranchPromotedIsStillHeldToTheMergeBasesWindow(t *testing.T) {
	t.Parallel()
	es := append(baseEntries(), entry{kind: "trial", entity: "rule:go.errors.1", status: model.Trial})
	base, ds := historyOf(t, es...)
	promotion := func(decision string) entry {
		return entry{kind: "promote", entity: "rule:go.errors.1", before: model.Trial, decision: decision}
	}
	demotion := entry{kind: "demote", entity: "rule:go.errors.1", status: model.Proposed, before: model.Active}
	gate := func(shipped int, strength model.Strength, since ...entry) []model.GateFinding {
		in := governedGate(t)
		in.BaseHistory = base
		in.History, _ = historyOf(t, append(append(slices.Clone(es), governEntry("9", "longer")), since...)...)
		in.Base.Rules = []model.Rule{{ID: "go.errors.1", Status: model.Trial, Strength: strength}}
		in.Book.Rules = []model.Rule{{ID: "go.errors.1", Status: model.Active, Strength: strength}}
		for i := range shipped {
			in.Releases = append(in.Releases, release.Release{Name: fmt.Sprintf("v1.%d.0", i+1), Entries: ds})
		}
		return release.Gate(in)
	}
	for name, tc := range map[string]struct {
		shipped int
		since   []entry
		want    []model.GateKind
	}{
		"late on a held decision":                     {3, []entry{promotion("longer")}, nil},
		"one release past the window and no decision": {3, []entry{promotion("")}, []model.GateKind{model.GateTrial}},
		"late on a decision not held":                 {3, []entry{promotion("other")}, []model.GateKind{model.GateTrial}},
		"at the window and no decision":               {2, []entry{promotion("")}, []model.GateKind{model.GateTrial}},
		"at the window on a held decision":            {2, []entry{promotion("longer")}, nil},
		"demoted after its promotion on a decision":   {3, []entry{promotion("longer"), demotion}, []model.GateKind{model.GateTrial}},
	} {
		got := gate(tc.shipped, model.Must, tc.since...)
		var trials []model.GateKind
		for _, f := range got {
			if f.Kind == model.GateTrial {
				trials = append(trials, f.Kind)
			}
		}
		if !slices.Equal(trials, tc.want) {
			t.Errorf("%s: %v, want %v: %+v", name, trials, tc.want, got)
		}
	}
	got := gate(3, model.Must)
	want := "put go.errors.1 back as the merge base has it, then gragas rule promote go.errors.1 --decision <slug>, or gragas rule retire go.errors.1"
	i := slices.IndexFunc(got, func(f model.GateFinding) bool { return f.Kind == model.GateTrial })
	if i < 0 || got[i].Fix != want {
		t.Errorf("made active by hand: %+v, want the trial finding with the fix %q", got, want)
	}
	// a may rule is promoted with no window, so the gate counts none
	if got := gate(3, model.May, promotion("")); len(got) != 0 {
		t.Errorf("a may rule: %+v, want nothing", got)
	}
}

// TestAFieldPutBackByHandIsAFinding: a field an entry moved and a person wrote
// back to the merge base's value is a change with no entry.
// Risk: the history says one value and the rulebook holds another.
func TestAFieldPutBackByHandIsAFinding(t *testing.T) {
	t.Parallel()
	in := governedGate(t, governEntry("9", "longer"))
	in.Book.Identity.Governance.TrialReleases = 2
	got := release.Gate(in)
	if want := []model.GateKind{model.GateGovernance}; !slices.Equal(kindsOf(got), want) {
		t.Fatalf("%v, want %v: %+v", kindsOf(got), want, got)
	}
	// decision govern refuses the value the book has, so the fix takes two steps
	if want := "change governance.trial_releases to another value with gragas decision govern, then back with it"; got[0].Fix != want {
		t.Errorf("fix %q, want %q", got[0].Fix, want)
	}
}

// TestAFieldMovedTwoWaysOnTwoBranchesIsAFinding: two entries of one field,
// neither on the other's chain, that leave two values are a merge the history
// does not decide. Two that leave one value agree.
// Risk: the gate takes whichever value the merge of rulebook.json kept.
func TestAFieldMovedTwoWaysOnTwoBranchesIsAFinding(t *testing.T) {
	t.Parallel()
	_, ds := historyOf(t, append(baseEntries(), branchEntries()...)...)
	fork := string(ds[len(ds)-1])
	for name, c := range map[string]struct {
		other string
		want  []model.GateKind
	}{"another value diverges": {"5", []model.GateKind{model.GateDiverged}}, "one value agrees": {"9", nil}} {
		one, two := governEntry("9", "longer"), governEntry(c.other, "longer")
		two.number, two.previous = 6, fork
		if got := release.Gate(governedGate(t, one, two)); !slices.Equal(kindsOf(got), c.want) {
			t.Errorf("%s: %v, want %v: %+v", name, kindsOf(got), c.want, got)
		}
	}
}
