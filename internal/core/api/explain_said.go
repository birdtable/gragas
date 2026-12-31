package coreapi

import "github.com/birdtable/gragas/internal/model"

// explainedSaid is e, an answer of its own, with each login hidden in what a
// file of the rulebook, its grid or its history gives as free text, the reason
// of a demote, the links, what the base says of it, and each binding's key, value, preset and versions,
// and in what was typed: the words asked, the tool and the entry.
// It is laid last, so nothing is looked up by a hidden word, and the book, the
// grid and the history stay as they were read. A cell's reason is a word of the
// grid's contract, or was hidden where it was made (shownCells).
func explainedSaid(e model.Explained) model.Explained {
	e.Asked, e.Tool, e.Entry = sayNoLogin(e.Asked), sayNoLogin(e.Tool), sayNoLogin(e.Entry)
	for i := range e.Rules {
		r := &e.Rules[i]
		r.Asked, r.Demoted, r.Page, r.Explorer = sayNoLogin(r.Asked), sayNoLogin(r.Demoted), sayNoLogin(r.Page), sayNoLogin(r.Explorer)
		r.NoTool = model.Shown(sayNoLogin(r.NoTool))
		r.Rulebooks, r.Base = maskedEach(r.Rulebooks, sayNoLogin), maskedEach(r.Base, sayNoLogin)
		for j := range r.Bindings {
			b := &r.Bindings[j]
			b.Key, b.Preset, b.Value = sayNoLogin(b.Key), sayNoLogin(b.Preset), wholeSaid(b.Value, sayNoLogin)
			b.Untested = maskedEach(b.Untested, sayNoLogin)
			for k := range b.Cells {
				b.Cells[k].ToolVersion = sayNoLogin(b.Cells[k].ToolVersion)
			}
		}
	}
	e.LeftOut = maskedEach(e.LeftOut, sayNoLogin)
	return e
}
