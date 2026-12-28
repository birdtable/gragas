package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// sayOneFile says, before a case is run, each pair of several files whose
// tool's plugin takes none: the run's findings come when every case has run.
// A case Left is not run, and nothing is said of it.
func (w proveWriting) sayOneFile() {
	if w.ask.Hint == nil {
		return
	}
	for _, j := range w.planned.Jobs {
		for _, c := range j.Cases {
			if !c.Left && !j.Trees && c.Pair.Tree() && c.Binding.Rung != model.MaxRung && c.Binding.PairPath != "" {
				w.ask.Hint(fmt.Sprintf("rule %s, pair %d: the plugin of %s %v", c.Rule, c.Binding.Pair, j.Tool, proof.ErrNoTrees))
			}
		}
	}
}
