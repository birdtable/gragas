package project

// A fresh copy (--fresh): a file the release places that was changed since is
// replaced by the release's, after a yes.

import (
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

const changedWhy = "was changed after it was placed"

// Changed says whether the refusal is of a file gragas placed that was changed
// since, and that the release still places: the one a fresh copy may replace. A
// file gragas did not place, or would take away, is none.
func (r PlaceRefusal) Changed() bool { return r.Why == changedWhy && r.Want != nil }

// Replacing is held with each changed file of folder held as it is now, so that
// PlaceFiles writes the release's over it.
func Replacing(folder string, held []model.LockFile, changed []PlaceRefusal) []model.LockFile {
	out := slices.Clone(held)
	for i, h := range out {
		at := path.Join(folder, h.Path)
		if j := slices.IndexFunc(changed, func(r PlaceRefusal) bool { return r.Path == at }); j >= 0 {
			out[i].Digest = digest.Prefixed(changed[j].Have)
		}
	}
	return out
}
