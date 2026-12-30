package coreapi

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// proofFindings judges the proof grid of the rulebook rep read, at the
// working folder (proof.Classify), and places each finding at its rule's
// line. A cell proven on other inputs than today's is not run (agedCells). A
// rulebook with findings is partial, so its grid is not judged, and
// the proof findings are said to be unavailable with why (cli.output.9).
func proofFindings(ctx context.Context, p port.Ports, ask CheckAsk, rep BookReport, out *model.RulebookCheck) error {
	if len(rep.Findings) > 0 {
		out.Unavailable = append(out.Unavailable, model.Unavailable{Name: "proof findings", Reason: "the rulebook has findings, so its proof grid is not judged"})
		return nil
	}
	g, err := proof.Read(p.Tree, ask.Root, rep.Dir, gridDecoder(p, ask.Contracts))
	if err != nil {
		return fmt.Errorf("read the proof grid: %w", err)
	}
	aged, err := agedCells(ctx, p, ask.Root, rep, g.Cells)
	if err != nil {
		return err
	}
	out.Unavailable = append(out.Unavailable, aged.unavailable()...)
	noPreset, err := toolsWithNoPreset(ctx, p, ask.Root, rep.Book.Identity.Tested)
	if err != nil {
		return err
	}
	out.Proof = append(out.Proof, proofJudged(rep, g.Cells, aged.stale, aged.noFile, noPreset)...)
	return nil
}
