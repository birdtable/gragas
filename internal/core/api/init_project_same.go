package coreapi

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldAlready reports whether the files init would write are all there and say
// what this run would write: the pin and the state file byte for byte, and the
// lock for the release and the bundle it resolves. The yes a lock records is
// the first run's own and is not compared, so a second run changes nothing and
// says so. A file that is there and says anything else is an error naming it,
// as moving a pin is upgrade and switch. Files none of which are there answer
// false, and a plan goes on.
func heldAlready(tree port.Tree, root model.Root, inputs []model.Input, lock model.LockRecord, targets []model.Target) (bool, error) {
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
	b, err := tree.Read(root, lockPath())
	if err != nil {
		return false, fmt.Errorf("%s could not be read: %w", lockPath(), err)
	}
	held, err := project.ReadLockRecord(lockPath(), b)
	if err != nil {
		return false, fmt.Errorf("%s does not read: %w", lockPath(), err)
	}
	if held.Release != lock.Release || held.Version != lock.Version || held.Commit != lock.Commit || !slices.Equal(held.Files, lock.Files) {
		return false, moved(lockPath())
	}
	return true, nil
}
