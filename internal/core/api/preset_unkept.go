package coreapi

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// compareMade holds the tree to the presets made: compared with it, or, in a
// rulebook that keeps no generated preset, held to have none of them. The
// upstream lists are no preset and go to comparePresets themselves.
func compareMade(p port.Ports, root model.Root, made presetsMade) (PresetReport, error) {
	if !made.noneKept {
		return comparePresets(p, root, made)
	}
	out := PresetReport{Files: []PresetFileState{}, HandWritten: made.handWritten, NoneKept: true}
	for _, f := range made.files {
		have, err := p.Tree.Read(root, f.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return PresetReport{}, fmt.Errorf("%s could not be read: %w", f.Path, err)
		case f.owned(have):
			out.Owned = append(out.Owned, f.Path)
		default:
			out.add(PresetFileState{Path: f.Path, Tool: f.Tool, State: PresetUnwanted}, inWords("the release makes it, take it out"))
		}
	}
	return out, nil
}

// toWrite is the files preset --apply holds the tree to, with what it says
// before any of them: none in a rulebook that keeps no generated preset.
func (m presetsMade) toWrite() ([]PresetFile, []project.Said) {
	if !m.noneKept {
		return m.files, nil
	}
	return nil, []project.Said{func(func(string) string) string {
		return "this rulebook keeps no generated preset (presets_in_tree is false), so none is written: the release makes them"
	}}
}
