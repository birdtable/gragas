package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// namesMinEngine refuses a release that would name no oldest engine, which its
// bundle must. The column is optional, as a book is written before it is
// released; prove's proposal in the grid names one where the book does not.
// Nothing is filled in. A book with findings is left to the draft, which
// refuses it for those.
func namesMinEngine(p port.Ports, ask ReleaseAsk, rep BookReport) error {
	if len(rep.Findings) > 0 {
		return nil
	}
	g, err := proof.Read(p.Tree, ask.Root, rep.Dir, gridDecoder(p, ask.Releases.Contracts))
	if err != nil {
		return fmt.Errorf("read the proof grid: %w", err)
	}
	if t := release.FixedTested(rep.Book.Identity.Tested, g.TestedSet); t != nil && t.MinEngine != "" {
		return nil
	}
	file := bookAt{dir: rep.Dir, tables: rep.tables}.identity()
	set := `add "min_engine":"X.Y.Z" to the row of ` + file
	if !rep.tables {
		set = "add min_engine: X.Y.Z under tested_set in " + file
	}
	return &release.Refusal{
		Word: model.NotReady,
		Msg:  "the rulebook names no min_engine, the oldest gragas that reads it",
		Hint: set + ", with that gragas's version, then run this again",
	}
}
