package coreapi

import (
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// proofFindings judges the proof grid of the rulebook rep read, at the
// working folder (proof.Classify), and places each finding at its rule's
// line. A rulebook with findings is partial, so its grid is not judged, and
// the proof findings are said to be unavailable with why (cli.output.9).
func proofFindings(p port.Ports, ask CheckAsk, rep BookReport, out *model.RulebookCheck) error {
	if len(rep.Findings) > 0 {
		out.Unavailable = append(out.Unavailable, model.Unavailable{Name: "proof findings", Reason: "the rulebook has findings, so its proof grid is not judged"})
		return nil
	}
	g, err := proof.Read(p.Tree, ask.Root, rep.Dir, gridDecoder(p, ask.Contracts))
	if err != nil {
		return err
	}
	for _, f := range proof.Classify(rep.Book, g.Cells) {
		if at, ok := rep.sites[f.Entity]; ok {
			f.File, f.Line = at.File, at.Line
		}
		out.Proof = append(out.Proof, f)
	}
	return nil
}
