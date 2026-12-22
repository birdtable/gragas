package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// maskNested is in with each name of the list at file hidden in its paths, and
// with the command's help for a line a word of which would change under the
// mask: the line repeats what was typed, and one with a name hidden would not
// run (holdNext).
func maskNested(owned port.Owned, file string, in *project.InNested) (*project.InNested, error) {
	names, _, err := readBookNames(owned, file)
	if err != nil || names == nil {
		return in, err
	}
	out := *in
	out.Path, out.Folder = names.Mask(in.Path), names.Mask(in.Folder)
	if slices.ContainsFunc(in.Line, func(w string) bool { return names.Mask(w) != w }) {
		out.Line = []string{in.Line[0], in.Line[1], "--help"}
	}
	return &out, nil
}
