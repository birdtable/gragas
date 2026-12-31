package coreapi

import (
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// saysPrivate refuses the release of a rulebook over a private base that does
// not say it is private itself: its release holds the base's texts, and a
// project reads the key from the release it pins. A book with findings is left
// to the draft, which refuses it for those.
func saysPrivate(taken takenCode, rep BookReport) error {
	if len(rep.Findings) > 0 || !taken.privateBase || rep.Book.Identity.Private {
		return nil
	}
	file := bookAt{dir: rep.Dir, tables: rep.tables}.identity()
	return &release.Refusal{
		Word:   model.NotReady,
		Msg:    "the base is a private rulebook, and " + format.RulebookFile + " does not say this one is private",
		Hint:   `add "private": true to ` + file + ", then run this again",
		Advice: true,
	}
}
