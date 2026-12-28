package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReleaseCells is the cells a release of rep keeps (currentCells), and those
// agedCells calls stale.
func ReleaseCells(ctx context.Context, p port.Ports, root model.Root, rep BookReport, cells []model.Cell) (kept []model.Cell, stale map[model.CellKey]bool, err error) {
	var aged proofAge
	kept, err = currentCells(ctx, p, BundleAsk{Root: root, aged: &aged}, rep, append([]model.Cell(nil), cells...))
	return kept, aged.stale, err
}
