package model_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestFailOnAnInstalledFileThatDiffersTakesInAPlacedFileOutOfDate: the kind a
// CI line already names still fails on a placed file that is out of date, the
// new kind names that alone, and it stands last, so no id already written moves.
// Risk: a pipeline that failed on a placed file and now passes.
func TestFailOnAnInstalledFileThatDiffersTakesInAPlacedFileOutOfDate(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		found, named model.GateKind
		want         bool
	}{
		{model.GatePlacedOutOfDate, model.GateInstalledFileDiffers, true},
		{model.GatePlacedOutOfDate, model.GatePlacedOutOfDate, true},
		{model.GateInstalledFileDiffers, model.GatePlacedOutOfDate, false},
		{model.GatePlacedOutOfDate, model.GateUpgradeOwed, false},
	} {
		p := model.ProjectCheck{Findings: []model.GateFinding{{Kind: c.found}}}
		if got := p.FailOn([]model.GateKind{c.named}); got != c.want {
			t.Errorf("--fail-on %s with a finding of %s: %t, want %t", c.named, c.found, got, c.want)
		}
	}
	kinds := model.ProjectKinds()
	if last := kinds[len(kinds)-1]; last != model.GatePlacedOutOfDate {
		t.Errorf("the last kind is %s, want %s", last, model.GatePlacedOutOfDate)
	}
}
