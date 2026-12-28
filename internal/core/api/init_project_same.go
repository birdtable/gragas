package coreapi

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// heldAlready reports whether the files a project is made of, the pin and the
// lock, are both there and say byte for byte what this run would write. The lock
// holds no yes, so a second run changes nothing and says so. The history is left
// out, as the record of yeses, and so is the state file, as this machine's
// record, which says nothing of a rulebook followed. A file that is there and says anything else is an error naming it,
// as moving a pin is upgrade and switch. Files none of which are there answer
// false, and a plan goes on.
func heldAlready(inputs []model.Input, targets []model.Target) (bool, error) {
	inputs = slices.DeleteFunc(slices.Clone(inputs), func(in model.Input) bool { return in.Path == format.ProjectHistoryFile || in.Path == projectStatePath })
	var there []string
	for _, in := range inputs {
		if in.Digest != "" {
			there = append(there, in.Path)
		}
	}
	if len(there) == 0 {
		return false, nil
	}
	moved := func(path string) error {
		return fmt.Errorf("%s is already there and says something else: init sets up a folder that follows no rulebook, and moving a pin is upgrade and switch", path)
	}
	for _, in := range inputs {
		if in.Digest == "" {
			return false, moved(there[0])
		}
	}
	for _, t := range targets {
		for _, in := range inputs {
			if in.Path == t.Path && in.Digest != apply.DigestBytes(t.Data) {
				return false, moved(t.Path)
			}
		}
	}
	return true, nil
}
