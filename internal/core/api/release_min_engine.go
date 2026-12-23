package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// namesMinEngine refuses a release that would name no oldest engine, which its
// bundle must, or one too old to read the bundle (model.DocumentsEngine). The
// column is optional, as a book is written before it is released; prove's
// proposal in the grid names one where the book does not, and is the one used
// where both do. Nothing is filled in. A book with findings is left to the draft,
// which refuses it for those.
func namesMinEngine(p port.Ports, ask ReleaseAsk, rep BookReport) error {
	if len(rep.Findings) > 0 {
		return nil
	}
	g, err := proof.Read(p.Tree, ask.Root, rep.Dir, gridDecoder(p, ask.Releases.Contracts))
	if err != nil {
		return fmt.Errorf("read the proof grid: %w", err)
	}
	t := release.FixedTested(rep.Book.Identity.Tested, g.TestedSet)
	if t != nil && t.MinEngine != "" {
		return readsDocuments(t.MinEngine, ask.Engine, g.TestedSet != nil, bookAt{dir: rep.Dir, tables: rep.tables}.identity())
	}
	file := bookAt{dir: rep.Dir, tables: rep.tables}.identity()
	set := `add "min_engine":"` + model.DocumentsEngine + `" or later to the row of ` + file
	if !rep.tables {
		set = "add min_engine: " + model.DocumentsEngine + " or later under tested_set in " + file
	}
	return &release.Refusal{
		Word: model.NotReady,
		Msg:  "the rulebook names no min_engine, the oldest gragas that reads it",
		Hint: set + ", then run this again", Advice: true,
	}
}

// readsDocuments refuses min, the oldest engine the release would name, where
// a gragas of that version can't read what the release writes. proven says the
// grid's proposal named it, which the book's own does not replace. engine is
// the build that releases: one that names no release is 0.0.0, and it alone
// lets through the 0.0.0 such a build proposes.
func readsDocuments(min, engine string, proven bool, file string) error {
	untagged := min == "0.0.0" && engine == "0.0.0"
	if !model.VersionWhole(min) || untagged || model.CompareVersions(min, model.DocumentsEngine) >= 0 {
		return nil
	}
	hint := "set min_engine to " + model.DocumentsEngine + " or later in " + file + ", then run this again"
	if proven {
		hint = "run gragas prove again with gragas " + model.DocumentsEngine + " or later, then run this again"
	}
	return &release.Refusal{
		Word: model.NotReady,
		Msg: "the rulebook would name min_engine " + min + ", and a gragas that old can't read this release's documents: " +
			"min_engine is at least " + model.DocumentsEngine,
		Hint: hint, Advice: true,
	}
}
