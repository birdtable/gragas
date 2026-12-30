package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// CheckProjectLoaded is checkProject for the tests, which hand it a loaded
// project whose book is a root of its own, as no pin on disk could name it.
func CheckProjectLoaded(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.ProjectCheck, error) {
	// the holds record is kept, and the kinds the ask names marked, as CheckProjectAt does
	ask.read = newHeldInputs(p, l, ask.Files)
	out, _, err := checkProject(ctx, p, l, ask)
	if err != nil {
		return out, err
	}
	if row := keepHolds(ctx, p, l, ask, out.Holds); row != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: row})
	}
	failOn(out.Findings, ask.FailOn)
	return out, nil
}

// ToolFix is toolFix for the tests.
func ToolFix(kind string, f audit.Finding) string { return toolFix(kind, f) }
