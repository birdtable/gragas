package coreapi

// A move of the parts of a set up project, and what a form says otherwise than
// a pin.

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// PartsToMove is the pin of the set up project at root, one with a pin of a
// release and a lock, when parts names other parts than it follows.
func PartsToMove(p port.Ports, root model.Root, parts []string) (model.Pin, bool) {
	if _, err := p.Tree.Stat(root, projectLockPath); err != nil {
		return model.Pin{}, false
	}
	data, err := p.Tree.Read(root, projectPinPath)
	if err != nil {
		return model.Pin{}, false
	}
	pin, ok := releasePin(p.FileNames, data)
	return pin, ok && !sameWords(parts, pin.Parts())
}

// movingParts is the form f over the set up project at root whose parts it
// moves: the release stays the pin's, the pin is written with the new parts,
// and the lock and the placed files are made again. The lock has to hold the
// release the pin names, as an upgrade that is owed goes first. A form whose
// parts are the pin's moves nothing.
func (f ProjectInit) movingParts(p port.Ports, root model.Root) (ProjectInit, error) {
	pin, ok := PartsToMove(p, root, f.Parts)
	if !ok {
		return f, nil
	}
	lock := heldLock(p.Tree, root)
	if f.ContentHash == "" {
		f.ContentHash = lock.Fingerprint
	}
	asPinned := f
	asPinned.Parts = pin.Parts()
	other := asPinned.otherThan(pin)
	if f.ContentHash != lock.Fingerprint {
		other = append(other, contentHashFlag)
	}
	if f.Installed.named() != "" {
		other = append(other, installedFlag)
	}
	if len(other) > 0 {
		flags := strings.Join(other, ", ")
		return f, &release.Refusal{
			Msg:  fmt.Sprintf("init moves only the parts of a set up project, and the command says something else than %s with %s", projectPinPath, flags),
			Hint: "leave " + flags + " out", Advice: true,
		}
	}
	if lock.Release != pin.Rulebook || lock.Version != pin.Version {
		return f, &apply.NotReadyError{
			Reason: fmt.Sprintf("%s does not hold the release %s names, so the parts are not moved", projectLockPath, projectPinPath),
			Hint:   "gragas upgrade",
		}
	}
	f.moved = &pin
	return f, nil
}

// otherThan names the flags by which f says something else than pin does.
func (f ProjectInit) otherThan(pin model.Pin) []string {
	var other []string
	for _, a := range []struct {
		flag string
		same bool
	}{
		{"--rulebook", f.Rulebook == pin.Rulebook},
		{"--from", f.Source == pin.Source},
		{"--version", f.Version == pin.Version},
		{"--parts", sameWords(f.Parts, pin.Parts())},
		{"--kinds", sameWords(f.Kinds, pin.Kinds())},
		{"--places", f.Places == nil || samePlaces(f, pin)},
	} {
		if !a.same {
			other = append(other, a.flag)
		}
	}
	return other
}

// samePlaces reports whether the places f names are those pin holds: the two
// render as one pin.
func samePlaces(f ProjectInit, pin model.Pin) bool {
	named := pin
	named.Places = f.Places
	a, errA := project.RenderPin(named)
	b, errB := project.RenderPin(pin)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

// sameWords reports whether a and b hold the same words, in any order.
func sameWords(a, b []string) bool {
	set := func(words []string) []string { return slices.Compact(slices.Sorted(slices.Values(words))) }
	return slices.Equal(set(a), set(b))
}
