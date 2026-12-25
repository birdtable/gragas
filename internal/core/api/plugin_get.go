package coreapi

// How a folder comes by a plugin a run finds none of. A line that adds one is
// refused in a project, so no hint gives it there.

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pluginWay is how the folder asked for comes by a plugin.
type pluginWay int

const (
	// addedHere is a folder a plugin is added to: a rulebook's, or one of no
	// project.
	addedHere pluginWay = iota
	// withRelease is a project that pins a release: its plugins are the ones
	// that release ships.
	withRelease
	// addedThere is a project that pins a rulebook's folder: its plugins are the
	// ones that folder holds.
	addedThere
)

// pluginWayAt is the pluginWay of the folder root, as b knows it. A reader that
// knows no pins says addedHere; the program's own, which cmd/gragas hands in,
// always knows them.
func pluginWayAt(ctx context.Context, b port.Bundles, root model.Root) (pluginWay, error) {
	r, ok := b.(heldReader)
	if !ok {
		return addedHere, nil
	}
	at, err := r.at(ctx, string(root))
	switch {
	case err != nil:
		return addedHere, err
	case at.pinned:
		return withRelease, nil
	case at.of != "":
		return addedThere, nil
	}
	return addedHere, nil
}

// clause is the way in the words that end a sentence on the plugin missing.
func (w pluginWay) clause() string {
	switch w {
	case withRelease:
		return "a project's plugins come with the release it pins, and one that ships it comes by `gragas upgrade`"
	case addedThere:
		return "add one with `gragas plugin add <folder>`, run in the folder of the rulebook the project pins"
	case addedHere:
	}
	return "install one with `gragas plugin add <folder>`"
}
