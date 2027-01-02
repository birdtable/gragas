package coreapi

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestAFaultOfOneTargetsAskIsNoOtherTargets: a tool-wide fault verify is told of
// one target's cases is not the reason said of another target's.
func TestAFaultOfOneTargetsAskIsNoOtherTargets(t *testing.T) {
	t.Parallel()
	f := verifyFaults{byBinding: map[string]string{}, byTool: map[string]string{}}
	f.add(proof.Job{Tool: "lint", Cases: []proof.Case{{Binding: model.Binding{Target: model.TargetSource}}}}, errors.New("broke"))
	if f.of("lint", model.TargetSource, "b") != "broke" || f.of("lint", model.TargetConfig, "b") != "" {
		t.Errorf("faults = %+v", f)
	}
}
