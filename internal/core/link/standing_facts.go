package link

import (
	"cmp"

	"github.com/birdtable/gragas/internal/model"
)

// StandingFacts are the bindings of rules the grid records a pass for and
// those in an open conflict of the chain, each by its place: the rows of the
// standing tables. A cell and a conflict name a binding by what decides it
// (model.Binding.Ref), so a cell of a binding since changed matches none.
func StandingFacts(rules []model.Rule, grid model.Grid, chain model.Chain) (proven, blocked []model.BindingPlace) {
	for _, r := range rules {
		for i, b := range r.Bindings {
			ref, at := b.Ref(r.ID), model.BindingPlace{Rule: r.ID, N: cmp.Or(b.Place, i+1)}
			if grid[ref] == model.TruthPass {
				proven = append(proven, at)
			}
			if chain.Blocks(ref) {
				blocked = append(blocked, at)
			}
		}
	}
	return proven, blocked
}
