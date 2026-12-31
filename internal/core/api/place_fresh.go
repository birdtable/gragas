package coreapi

import (
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// freshCopy places the release's copy over each file of inWay where every one
// of them is a placed file someone changed, and says each with every line that
// goes. ok is false, and nothing is made, where there is none or another file
// is in the way: nothing is replaced beside a file that is refused. Each line of
// replaced is made from true words, so a screen that hides one of them shows a
// plan that isn't the plan's own, and nothing is asked of it.
func freshCopy(folder string, from toPlace, held []model.LockFile, have map[string][]byte, inWay []project.PlaceRefusal) (out project.Placing, replaced []project.Said, ok bool, err error) {
	if len(inWay) == 0 || slices.ContainsFunc(inWay, func(f project.PlaceRefusal) bool { return !f.Changed() }) {
		return project.Placing{}, nil, false, nil
	}
	out, err = project.PlaceRooted(folder, from.all(), project.Replacing(folder, held, inWay), have, project.Leaving{Roots: from.roots, Off: from.off, Unused: slices.Sorted(maps.Keys(from.unused))})
	if err != nil {
		return project.Placing{}, nil, false, fmt.Errorf("the files the release places: %w", err)
	}
	for _, f := range inWay {
		replaced = append(replaced, func(say func(string) string) string {
			return saidBy("/", f.Path, say) + " is replaced by the release's" + wouldGo(f, say, 0)
		})
	}
	return out, replaced, true, nil
}
