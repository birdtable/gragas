package coreapi

import (
	"fmt"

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
