package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// isEntryOf is whether bd is an entry of tool's preset.
func isEntryOf(bd model.Binding, tool string) bool {
	return bd.Tool == tool && bd.Rung < model.MaxRung && bd.Key != ""
}

// servedAt is whether bd is at one of targets, those its plugin's manifest
// lists. An entry at another is left out, as a release leaves it out.
func servedAt(targets []plugin.Target, bd model.Binding) bool {
	return slices.Contains(targets, plugin.Target(bd.Target))
}

// heldPlaces reports whether lock, read from file, holds a placed file, and
// stops where the project has no lock.
func heldPlaces(lock *model.LockRecord, file string) (bool, error) {
	if lock == nil {
		return false, &model.PresetStop{Word: model.NotReady, Why: "the project has no " + file + ", which holds each placed file by its digest", Next: "gragas init"}
	}
	return slices.ContainsFunc(lock.Tools, func(f model.LockFile) bool { return project.Placed(f.Path) }), nil
}

// inputOf is the file at name as a plan's input, with no digest for one that
// is not there.
func inputOf(tree port.Tree, root model.Root, name string) (model.Input, error) {
	data, err := tree.Read(root, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return model.Input{Path: name}, nil
	case err != nil:
		return model.Input{}, fmt.Errorf("%s could not be read: %w", name, err)
	}
	return model.Input{Path: name, Digest: apply.DigestBytes(data)}, nil
}

// name gives e the rules behind it, each once, and puts it on trial where all
// of them are: a build is given no entry that names no rule.
func (f *placeFill) name(e *link.Entry) {
	e.Rules, e.Trial = nil, true
	for _, b := range e.Bound {
		e.Rules = append(e.Rules, b.Rule)
		e.Trial = e.Trial && f.onTrial(b.Rule)
	}
	slices.Sort(e.Rules)
	e.Rules = slices.Compact(e.Rules)
}
