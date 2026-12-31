package coreapi

// The check of a project's presets: what a release would drop.

import (
	"bytes"
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// ProjectPresetCheck compares each file the release of the lock places with
// the one the project has, and writes nothing. The version is that release's.
// What is no plain file differs, and the report says why. A file the lock
// holds that the release places no more is named too. A names list that cannot
// be read ends it not ready before the project is read.
func ProjectPresetCheck(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (PresetReport, string, error) {
	mask, err := planWords(p.Owned, ask.NamesFile)
	if err != nil {
		return PresetReport{}, "", err
	}
	r, err := readProjectPlaces(ctx, p, PlacesAsk{Start: start, PinFile: pinFile, Project: ask}, mask)
	if err != nil {
		return PresetReport{}, "", presetStop(err)
	}
	version := r.l.Pin.Version
	rep := PresetReport{Files: []PresetFileState{}}
	for _, f := range slices.Concat(r.files.files, r.files.shown) {
		shown := path.Join(r.l.Folder, f.Path())
		one, first := PresetFileState{Path: shown, Tool: f.Tool, State: PresetSame}, project.Said(nil)
		have, there, why, err := readPlaced(p.Tree, r.l.Root, shown)
		switch {
		case err != nil:
			return PresetReport{}, "", err
		case why != "":
			one.State, first = PresetDiffers, inWords("it "+why)
		case !there:
			one.State, first = PresetDiffers, inWords("it is not there")
		case !bytes.Equal(project.OneLineEnd(have), project.OneLineEnd(f.Data)):
			one.State, first = PresetDiffers, firstDifference(project.OneLineEnd(have), project.OneLineEnd(f.Data), ofRelease(version, " has"))
		}
		rep.add(one, first)
	}
	gone, err := r.dropped(p.Tree)
	if err != nil {
		return PresetReport{}, "", err
	}
	rep.join(gone)
	return rep, version, nil
}

// ofRelease is the release at version, then what is said of it.
func ofRelease(version, after string) project.Said {
	return func(say func(string) string) string { return "release " + say(version) + after }
}

// dropped is each placed file the lock holds and its release places no more,
// with what preset --apply does to it.
func (r projectPlaces) dropped(tree port.Tree) (PresetReport, error) {
	var out PresetReport
	for _, h := range r.l.Records.Lock.Tools {
		if !project.Placed(h.Path) && r.files.roots[h.Path] == "" || slices.ContainsFunc(r.files.all(), func(f project.PlaceFile) bool { return f.Path() == h.Path }) {
			continue
		}
		shown := path.Join(r.l.Folder, h.Path)
		have, there, why, err := readPlaced(tree, r.l.Root, shown)
		if err != nil {
			return PresetReport{}, err
		}
		says, tool := " places it no more", project.PlacedTool(h.Path)
		if tool == "" {
			tool = r.files.roots[h.Path]
		}
		switch {
		case r.files.unused[tool]:
			says = " places it only for parts this project has none of"
		case r.files.off[tool]:
			says = " places none here, since nothing of its tool is on"
		}
		switch {
		case why != "":
			says += ", and it " + why + ", so gragas preset --apply refuses it"
		case !there:
			says += " and it is not there, so gragas preset --apply takes it out of the lock"
		case !project.AsPlaced(have, h.Digest):
			says += ", and it was changed after it was placed, so gragas preset --apply refuses it"
		default:
			says += ", so gragas preset --apply takes it away"
		}
		out.add(PresetFileState{Path: shown, Tool: tool, State: PresetDropped}, ofRelease(r.l.Pin.Version, says))
	}
	return out, nil
}
