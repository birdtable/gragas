package coreapi

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// inputFiles is each file a manifest of served names as an input, by its path
// from the rulebook's root.
func inputFiles(served map[string]port.Plugin) []string {
	var out []string
	for tool, pl := range served {
		if b := pl.Manifest().Build; b != nil {
			for _, in := range b.Inputs {
				out = append(out, path.Join(presetsDir, tool, in))
			}
		}
	}
	return out
}

// planUnbuilt adds to out the removal of each file below presets/<tool>/ that
// gragas wrote and the book no longer makes. A rulebook has no lock of its
// presets, so what says gragas wrote a file is the mark on its first line: a
// file without it is a person's, and is left, as is a marked file whose mark
// its owner removed. A file a manifest names as an input is left too, and a
// tool of hand_written_presets is not looked at.
func (m presetsMade) planUnbuilt(p port.Ports, root model.Root, out *presetPlanned) ([]project.Said, error) {
	if m.noneKept {
		return nil, nil
	}
	repo, err := p.Tree.FS(root)
	if err != nil {
		return nil, fmt.Errorf("%s could not be listed: %w", presetsDir, err)
	}
	var lines []project.Said
	err = fs.WalkDir(repo, presetsDir, func(at string, e fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return fmt.Errorf("%s could not be listed: %w", at, err)
		case e.IsDir():
			if path.Dir(at) == presetsDir && slices.Contains(m.handWritten, e.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		// a file of the presets folder itself is no tool's, and a link is not
		// gragas's to remove; a name that differs in case alone is the same
		// file on some systems, so it counts as made
		if path.Dir(at) == presetsDir || !e.Type().IsRegular() ||
			slices.ContainsFunc(m.files, func(f PresetFile) bool { return strings.EqualFold(f.Path, at) }) {
			return nil
		}
		if slices.ContainsFunc(m.inputs, func(in string) bool { return strings.EqualFold(in, at) }) {
			return nil
		}
		have, err := p.Tree.Read(root, at)
		if err != nil {
			return fmt.Errorf("%s could not be read: %w", at, err)
		}
		if first, _, _ := bytes.Cut(have, []byte("\n")); !bytes.Contains(first, []byte(model.PresetMark)) {
			return nil
		}
		digest := apply.DigestBytes(have)
		out.inputs = append(out.inputs, model.Input{Path: at, Digest: digest})
		out.paths = append(out.paths, at)
		out.targets = append(out.targets, model.Target{Path: at, Before: digest, Delete: true})
		out.delta.Changes = append(out.delta.Changes, model.Change{Entity: "file:" + at, Field: "content", After: "removed: no longer built"})
		lines = append(lines, ofFile("", at, ": no longer built, to be removed"))
		out.wrote = append(out.wrote, ofFile("removed ", at, ", which is no longer built"))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", presetsDir, err)
	}
	return lines, nil
}
