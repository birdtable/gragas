package model_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAProjectKindKeepsTheSARIFIdAReleaseGaveIt: a reader of reports keeps an
// id, so a kind taken out leaves its number unused.
// Risk: an alert dismissed under one check hides another.
func TestAProjectKindKeepsTheSARIFIdAReleaseGaveIt(t *testing.T) {
	t.Parallel()
	for kind, want := range map[model.GateKind]string{
		model.GateUntestedVersion:  "gragas.project.14",
		model.GateNoBuildInstalled: "gragas.project.17",
		model.GateReleaseNotHeld:   "gragas.project.35",
		model.GateRenderingLeftOut: "gragas.project.36",
		model.GateRequiredField:    "gragas.project.37",
		model.GateHooksNotRun:      "gragas.project.38",
		model.GateLockedRule:       "gragas.project.39",
	} {
		if got := model.ProjectCheckID(kind); got != want {
			t.Errorf("%s has the id %q, want %q", kind, got, want)
		}
	}
}
