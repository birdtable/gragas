package root

import (
	"strings"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// proposalBlocks is the tested set an apply's cells propose (S7), for the
// person who says yes at release: each tool version a cell ran, the adapter
// version beside it and the oldest engine that reads the grid, then what the
// set says against the identity's, a note each (a tested-set version with no
// proof column among them), and why part of it is not proposed. It refuses
// nothing, so it never changes the closing word. A proposal never made, as on
// a dry run, is nothing.
func proposalBlocks(pr coreapi.TestedProposal) []model.Block {
	if pr.Unknown == "" && len(pr.Set.Tools) == 0 && len(pr.Findings) == 0 {
		return nil
	}
	var items []string
	for _, v := range pr.Set.Tools {
		items = append(items, v.Name+" "+v.Version)
	}
	for _, v := range pr.Set.Adapters {
		items = append(items, v.Name+" adapter "+v.Version)
	}
	if pr.Set.MinEngine != "" {
		items = append(items, "gragas "+pr.Set.MinEngine+" or later")
	}
	out := []model.Block{model.Heading{Text: "the tested set these cells propose"}}
	if len(items) > 0 {
		out = append(out, model.List{Items: items})
	}
	for _, f := range pr.Findings {
		which := strings.Join(strings.Fields(f.Of+" "+f.Name+" "+f.Version), " ")
		out = append(out, model.Note{Text: f.Says + ": " + which})
	}
	if pr.Unknown != "" {
		out = append(out, model.Note{Text: "not proposed: " + pr.Unknown})
	}
	return out
}

// proposalOf is the proposal as the --json report holds it: nil where none
// was made.
func proposalOf(pr coreapi.TestedProposal) *coreapi.TestedProposal {
	if proposalBlocks(pr) == nil {
		return nil
	}
	return &pr
}
