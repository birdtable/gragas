package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releasePin is the pin in data, and whether it is one of a release: a pin
// that is refused, which status explains, and one of a folder are not.
func releasePin(names port.FileNames, data []byte) (model.Pin, bool) {
	pin, err := project.ParsePin(names, projectPinPath, data)
	return pin, err == nil && pin.Version != ""
}

// PinRefused is the pin reader's refusal of the pin at root, nil where the pin
// is read or there is no file to read.
func PinRefused(p port.Ports, root model.Root) error {
	data, err := p.Tree.Read(root, projectPinPath)
	if err != nil {
		return nil
	}
	_, err = project.ParsePin(p.FileNames, projectPinPath, data)
	if err != nil {
		return fmt.Errorf("%w", err)
	}
	return nil
}

// PlacedChanged is whether a file the lock at root holds as placed is there
// with other bytes: the one `gragas preset --fresh` replaces. A file that is
// gone, and one that cannot be read, is not one. Where the pin does not read as
// one of a release, preset stops on the pin, and no file is one.
func PlacedChanged(p port.Ports, root model.Root) bool {
	pin, err := p.Tree.Read(root, projectPinPath)
	if err != nil {
		return false
	}
	if _, release := releasePin(p.FileNames, pin); !release {
		return false
	}
	for _, held := range heldLock(p.Tree, root).Tools {
		if !project.PlacedEntry(held.Path) {
			continue
		}
		if data, err := p.Tree.Read(root, held.Path); err == nil && !project.AsPlaced(data, held.Digest) {
			return true
		}
	}
	return false
}

// writablePin is the text of the project's pin, refused where a writer would
// lose some of it.
func writablePin(tree port.Tree, root model.Root, say func(string) string) ([]byte, error) {
	was := pinBytes(tree, root, projectPinPath)
	if err := project.PinWritable(projectPinPath, was); err != nil {
		return nil, &apply.RefusedError{Reason: say(err.Error())}
	}
	return was, nil
}
