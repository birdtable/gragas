package coreapi

// What a proof proposes for the tested set of the book.

import (
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestedProposal is the tested set a grid's cells propose (S7): the set,
// what it says against the identity's set, each for the person who says yes
// at release, and why part of it is not proposed. None refuses.
type TestedProposal struct {
	Set      model.Tested `json:"set"`
	Findings []TestedNote `json:"findings"`
	Unknown  string       `json:"unknown,omitempty"`
}

// TestedNote is one finding of a proposal: what it says, whether it is of a
// tool or an adapter, and which.
type TestedNote struct {
	Says    string `json:"says"`
	Of      string `json:"of"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version"`
}

// testedProposal is proof's proposal as Prove answers it.
func testedProposal(pr proof.Proposal) TestedProposal {
	out := TestedProposal{Set: pr.Set, Unknown: pr.Unknown}
	for _, f := range pr.Findings {
		out.Findings = append(out.Findings, TestedNote{Says: string(f.Kind), Of: f.Of, Name: f.Name, Version: f.Version})
	}
	return out
}

// proveGridAt is the grid at file below root, proof.Path in a rulebook's
// folder, as proof.Read reads it for explain too, and the bytes it was decoded
// from: nil when there is no file. The bytes are taken as the read hands them
// to the decoder, not read a second time, so the write keeps and compares the
// very bytes whose cells it planned against. It is read by the root and the
// path the write replaces, so the bytes a second run compares are the bytes
// the first one wrote.
