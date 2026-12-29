package release_test

import (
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
