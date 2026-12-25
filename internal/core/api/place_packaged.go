package coreapi

// A tool that extends an installed build and places files too reads its rules
// from the release's package where the project installed it, and from the
// placed files where it did not: a project of another language installs no
// package, and the release's rules still reach it. init, upgrade and preset
// choose the way by what is installed; check goes by the lock, so that its
// answer does not change with an install.

import (
	"errors"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// placedProject is the project files are placed in: folder, the one that holds
// .gragas/, from root. byLock takes each tool's way from the files lock holds,
// and not from what is installed.
type placedProject struct {
	root   model.Root
	folder string
	byLock bool
	lock   []model.LockFile
}

// holdsPlaced says whether the lock holds a placed file of m.
func (in placedProject) holdsPlaced(m plugin.Tool) bool {
	return slices.ContainsFunc(m.Place, func(file string) bool {
		at := project.PlaceFile{Tool: m.Tool, Name: file}.Path()
		return slices.ContainsFunc(in.lock, func(h model.LockFile) bool { return h.Path == at })
	})
}

// lockedPackaged is takePackaged where the lock decides. A lock that holds a
// placed file of m is the placed way, and the package beside it is no fault.
// One that holds none is the package's way: a file that is not installed is
// noted in absent, and one that differs is held to the lock's digest with the
// other installed files (installedChecks).
func lockedPackaged(tree port.Tree, in placedProject, from pinnedRelease, m plugin.Tool, out *toPlace) bool {
	if in.holdsPlaced(m) {
		return false
	}
	name, err := atRelease(tree, in.root, &from).packageName(*m.Locate.Npm)
	if err != nil {
		out.absent = append(out.absent, m.Tool+": the release's package has no name to be looked for by, so what it installs was not held to the release")
		return false
	}
	dir := path.Join(*m.ResolveFrom, name, presetsDir, m.Tool)
	for _, file := range m.Place {
		_, err := tree.ReadWithin(in.root, path.Join(in.folder, dir, file), release.MaxFile, port.LinkedName)
		if errors.Is(err, fs.ErrNotExist) {
			out.absent = append(out.absent, m.Tool+": "+path.Join(in.folder, dir, file)+" is not installed, so it was not held to the release: install the release")
		}
	}
	out.packaged[m.Tool] = dir
	return true
}

// mayPackage says m's rules can be read from the release's package or from
// placed files, whichever the project has.
func mayPackage(m plugin.Tool) bool {
	return m.ResolveFrom != nil && m.Locate != nil && m.Locate.Npm != nil && len(m.Place) > 0
}

// takePackaged says where the project reads the files of m: it notes the
// folder of the release's package in packaged when the package holds each of
// them as the release ships it, and is not there to be placed then. A project
// that keeps settings of its own for the tool has the files placed, since a
// file in a package cannot take them in. Either way a line says which it was.
func takePackaged(tree port.Tree, in placedProject, from pinnedRelease, m plugin.Tool, out *toPlace) (packaged bool) {
	if in.byLock {
		return lockedPackaged(tree, in, from, m, out)
	}
	note := func(line string) {
		said := func(say func(string) string) string { return say(m.Tool) + ": " + say(line) }
		out.notes, out.said = append(out.notes, said(asIs)), append(out.said, said)
	}
	placed := "its rules are placed in " + path.Join(".gragas", presetsDir, m.Tool)
	name, err := atRelease(tree, in.root, &from).packageName(*m.Locate.Npm)
	if err != nil {
		note("the release's package has no name to be looked for by, so " + placed)
		return false
	}
	dir := path.Join(*m.ResolveFrom, name, presetsDir, m.Tool)
	for _, file := range m.Place {
		data, err := tree.ReadWithin(in.root, path.Join(in.folder, dir, file), release.MaxFile, port.LinkedName)
		want := digest.Prefix + listedDigest(from.held, path.Join(presetsDir, m.Tool, file))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			note(dir + " does not hold " + file + ", so " + placed)
		case errors.Is(err, port.ErrOutside):
			note(dir + " is reached by a link that leads out of the project, so " + placed)
		case err != nil:
			note(path.Join(dir, file) + " could not be read, so " + placed)
		case digest.Prefixed(data) != want:
			note(path.Join(dir, file) + " is not the release's file, so " + placed)
		default:
			continue
		}
		return false
	}
	if m.Build != nil && m.Build.Own != nil {
		own := path.Join(in.folder, ".gragas", presetsDir, m.Tool, *m.Build.Own)
		if _, err := tree.Stat(in.root, own); !errors.Is(err, fs.ErrNotExist) {
			note("the project keeps its own " + *m.Build.Own + ", which a file in a package cannot take in, so " + placed)
			return false
		}
	}
	note("its rules are read from " + dir + ", as installed, and none is placed")
	out.packaged[m.Tool] = dir
	return true
}

// wiredFile is the path the setting of tool names file by: in the package's
// folder where the project reads it there, else where it is placed.
func wiredFile(packaged map[string]string, tool, file string) string {
	if dir, ok := packaged[tool]; ok {
		return path.Join(dir, file)
	}
	return project.PlaceFile{Tool: tool, Name: file}.Path()
}
