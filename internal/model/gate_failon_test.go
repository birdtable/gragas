package model_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestEveryProjectKindFailsOrIsPrinted holds S40's two lists: the kinds that
// end a project's check on findings and the kinds it lists and ends done on.
// The lists are closed, so a kind nobody has placed fails here. A run that
// names a kind ends on it whichever list it is in, softened or not.
// Risk: a new kind of finding that passes in silence, or a loss of
// enforcement that a project's CI no longer stops on.
func TestEveryProjectKindFailsOrIsPrinted(t *testing.T) {
	t.Parallel()
	fails := map[model.GateKind]bool{
		model.GateToolConfig: true, model.GateTierContract: true, model.GateExemption: true, model.GateNames: true,
		model.GateTrackedFiles: true, model.GateWithdrawn: true, model.GateExpiredWaiver: true,
		model.GateOrphanedWaiver: true, model.GateWaiverSuppression: true, model.GateUpgradeOwed: true,
		model.GateInstalledFileDiffers: true, model.GateBaselinePastZeroBy: true, model.GateBaselineGrown: true,
		model.GateBaselineNoTicket:    true,
		model.GateProjectCheckMissing: true, model.GateRenderingEdited: true, model.GateRenderingMissing: true,
		model.GateWiringMissing: true, model.GatePlacedOutOfDate: true, model.GateNotJudged: true,
		model.GateRecordedRunRefused: true, model.GateRecordedRunFault: true, model.GateRecordedRunMissing: true,
		model.GateRecordedAskWeakened: true, model.GateCheckPublisher: true, model.GatePackageNotTaken: true,
		model.GateLockChanged: true, model.GateNoBuildInstalled: true, model.GatePackageNotThere: true,
		model.GateReleaseNotHeld: true, model.GateRenderingLeftOut: true,

		model.GateCounts: false, model.GateArchived: false, model.GateUntestedVersion: false,
		model.GateUnreadRecord: false, model.GateRenderingStale: false,
		model.GateCitedRuleMissing: false,
	}
	for _, k := range model.ProjectKinds() {
		want, placed := fails[k]
		if !placed {
			t.Errorf("%s is in neither list", k)
			continue
		}
		f := model.GateFinding{Kind: k}
		if got := f.Fails(); got != want {
			t.Errorf("a finding of %s fails: %t, want %t", k, got, want)
		}
		word := model.Done
		if want {
			word = model.Findings
		}
		p := model.ProjectCheck{Findings: []model.GateFinding{f}}
		if got := p.Word(); got != word {
			t.Errorf("a check with a finding of %s ends %q, want %q", k, got, word)
		}
		f.Advisory = true
		if f.Fails() {
			t.Errorf("an advisory finding of %s fails", k)
		}
		f.Asked = true
		if p := (model.ProjectCheck{Findings: []model.GateFinding{f}}); !f.Fails() || p.Word() != model.Findings {
			t.Errorf("a finding of %s whose kind the run named fails: %t, and the check ends %q; want findings", k, f.Fails(), p.Word())
		}
	}
}

// TestEveryKindEndsARulebooksCheckButAStaleExport holds S40's rulebook half.
// Risk: a rulebook's check that passes on less than it did when a flag chose.
func TestEveryKindEndsARulebooksCheckButAStaleExport(t *testing.T) {
	t.Parallel()
	for _, k := range slices.Concat(model.GateKinds(), model.ProjectKinds()) {
		word := model.Findings
		if k == model.GateRenderingStale {
			word = model.Done
		}
		c := model.RulebookCheck{Gate: []model.GateFinding{{Kind: k}}}
		if got := c.Word(); got != word {
			t.Errorf("a rulebook's check with a finding of %s ends %q, want %q", k, got, word)
		}
	}
}

// TestWhatWasNotJudgedHasItsOwnNumber counts the settings that differ in no
// known direction and the must rules a missing build left unread, and nothing
// else. Risk: what was not judged read as green.
func TestWhatWasNotJudgedHasItsOwnNumber(t *testing.T) {
	t.Parallel()
	p := model.ProjectCheck{
		Findings: []model.GateFinding{{Kind: model.GateNotJudged}, {Kind: model.GateCounts}},
		Unread:   []model.RuleID{"a.b.1", "a.b.2"},
	}
	if got := p.NotJudged(); got != 3 {
		t.Errorf("not judged: %d, want 3", got)
	}
}
