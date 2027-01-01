package coreapi

// The preset files the book makes, as the plugins write them.

import (
	"bytes"
	"context"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A PresetFile is one preset file of the rulebook as the book makes it: where
// it goes below the root, its bytes, whether a project's copy is its own after
// the first write, and the mark the file opens with when the plugin's manifest
// asks for one.
type PresetFile struct {
	Tool     string
	Path     string
	Data     []byte
	CopyOnce bool
	Mark     string
	// from is the digest of the file an upstream list took its sets from, ""
	// for a list that was not there.
	from model.Digest
	// kept is an upstream list that differs and is not written: an entry gone
	// from it is bound.
	kept bool
}

// owned is whether have, the copy of f in the tree, is a project's own: a
// copy-once file the plugin asks a mark for, whose first line does not hold
// it. While a copy carries the mark it is the plugin's and is held to the
// book's bytes, whatever the manifest's extends says; the project takes it by
// removing the mark. A file whose plugin asks for no mark cannot be taken
// over: it is compared and written like any other. The mark counts on the
// first line alone, where the plugin writes it, so a later line that quotes it
// does not hold the file.
func (f PresetFile) owned(have []byte) bool {
	first, _, _ := bytes.Cut(have, []byte("\n"))
	return f.CopyOnce && f.Mark != "" && !bytes.Contains(first, []byte(f.Mark))
}

// presetsMade is what presetFiles answers: the rulebook's folder, every
// preset file the book makes, and the tools the identity lists as
// hand-written, whose presets no plugin writes and nothing judges.
type presetsMade struct {
	dir         string
	files       []PresetFile
	handWritten []string
	// inputs is the files the manifests name for a build to read, a person's
	// whatever they hold
	inputs []string
	// noneKept: the rulebook keeps no generated preset in its tree
	noneKept bool
	notes    []project.Said // the generation's, for a person to read
}

// presetFiles is every tool's preset file as the book at root generates it,
// each written by the Preset of the plugin that serves the tool. A tool the
// identity lists in hand_written_presets is not written and not judged, and is
// answered by name; a book that binds a tool no plugin serves and the list
// leaves out is refused, naming the tool and how to install a plugin of it.
func presetFiles(ctx context.Context, p port.Ports, root model.Root) (made presetsMade, err error) {
	in, err := readBook(ctx, p, root, nil)
	if err != nil {
		return presetsMade{}, err
	}
	if !in.hasBook {
		return presetsMade{}, ErrNoBook
	}
	if n := len(in.rep.Findings); n > 0 {
		return presetsMade{}, &FindingsError{Count: n}
	}
	served, err := presetPlugins(ctx, p, root, in.rep.Book.Identity.Tested)
	if err != nil {
		return presetsMade{}, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			made, err = presetsMade{}, cerr
		}
	}()
	listed := in.rep.Book.Identity.HandWrittenPresets
	var missing []string
	for _, tool := range link.Unserved(in.rep.Book, func(tool string) bool { _, ok := served[tool]; return ok }, answeredByGragas) {
		if !slices.Contains(listed, tool) {
			missing = append(missing, tool)
		}
	}
	if len(missing) > 0 {
		return presetsMade{}, noPresetPlugin(missing)
	}
	book, chain, err := presetChain(ctx, p, root, in.rep.Book)
	if err != nil {
		return presetsMade{}, err
	}
	in.rep.Book = book
	gen, err := generatePresets(ctx, p, root, in.rep.Book, chain, toldOwn(served, in.rep.Book, in.rep.Checkers))
	if err != nil {
		return presetsMade{}, err
	}
	made.dir, made.noneKept = in.rep.Dir, in.rep.Book.Identity.NoGeneratedPresets()
	made.inputs = inputFiles(served)
	for _, note := range gen.Said {
		made.notes = append(made.notes, note)
	}
	for _, tool := range listed {
		// a listed tool a plugin serves is a finding of the load, so the
		// run ended above; this keeps the answer to the tools nothing writes
		if _, ok := served[tool]; !ok {
			made.handWritten = append(made.handWritten, tool)
		}
	}
	slices.Sort(made.handWritten)
	for _, f := range gen.Files {
		made.files = append(made.files, PresetFile{Tool: f.Tool, Path: path.Join(presetsDir, f.Tool, f.File.Path), Data: f.File.Data, CopyOnce: f.CopyOnce, Mark: f.Mark})
	}
	return made, nil
}
