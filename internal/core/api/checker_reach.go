package coreapi

// Whether Node, from a built file, takes the release's package from the place
// the lock names.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// reachedFrom is notReached of the folder of each built file of tool, for each
// of sites, the code an entry of the build named: a file in a folder below the
// tool's may have a nearer package above it.
func (o ownSettings) reachedFrom(sites []checkerSite, tool string, built []plugin.BuiltFile) error {
	root := path.Join(o.folder, project.PlaceFile{Tool: tool}.Path())
	for _, f := range built {
		if path.Dir(f.Path) == "." {
			continue
		}
		for _, s := range sites {
			why, nearer, err := o.notReached(s, path.Join(root, path.Dir(f.Path)))
			if err != nil {
				return err
			}
			if why == "" {
				continue
			}
			refused := &apply.NotReadyError{Hint: "gragas upgrade", Reason: saidSentence("the files of "+tool+" are not placed: "+why, o.say)}
			if nearer.at != "" {
				return &nearerPackageError{NotReadyError: refused, nearer: nearer, place: s.place}
			}
			return refused
		}
	}
	return nil
}

// notInstalled is why the package the lock names is not the whole release, ""
// where it is.
func (o ownSettings) notInstalled(ctx context.Context, in projectBooked) (string, error) {
	at := in.checkers.place
	if at == "" {
		return "the lock names no installed package of the release: install release " + in.checkers.version + " with the project's package manager, then run gragas upgrade", nil
	}
	why := installedPackage{tree: o.tree, root: o.root, at: at}.differs(ctx, digestsOf(in.release))
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if why != nil {
		return packageReason(at, why), nil
	}
	return "", nil
}

// notReached is why Node, from the folder dir of a built file, relative to the
// project's root, does not take the package from the place the lock names, ""
// where it does, and what it takes in its place.
func (o ownSettings) notReached(s checkerSite, dir string) (why string, nearer nearerCode, _ error) {
	for at := dir; ; at = path.Dir(at) {
		// what Yarn writes where Node finds packages without node_modules
		for _, name := range []string{".pnp.cjs", ".pnp.js", ".pnp.loader.mjs"} {
			_, err := o.tree.Read(o.root, path.Join(at, name))
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				return "", nearer, fmt.Errorf("look for %s: %w", path.Join(at, name), err)
			default:
				return "the project installs with Yarn PnP (" + copyPath(path.Join(at, name)) + "), which gives a built file no node_modules to import from", nearer, nil
			}
		}
		if at == "." {
			break
		}
	}
	// Node asks the built file's own package before any node_modules
	if at, why := o.answering(s.rulebook, dir); at != "" {
		return why, nearerCode{at: at, why: why}, nil
	}
	found, err := findPackage(o.tree, o.root, dir, s.rulebook)
	switch {
	case err != nil:
		return "the package Node finds from " + copyPath(dir) + " could not be read: " + err.Error(), nearer, nil
	case found == "":
		return "no node_modules above " + copyPath(dir) + " holds " + s.rulebook + ", which the built file imports: install it at the project's root", nearer, nil
	case found != s.place:
		return "Node takes " + s.rulebook + " from " + copyPath(found) + " for a file in " + copyPath(dir) + ", and the lock names " + copyPath(s.place), nearerCode{at: found}, nil
	}
	return "", nearer, nil
}

// answering is the package.json above the folder dir that decides what an
// import of the package name loads, "" where none does, and why. Node reads the
// first one up from the importing file alone, and takes its exports where it
// has that name.
func (o ownSettings) answering(name, dir string) (at, why string) {
	for folder := dir; ; folder = path.Dir(folder) {
		file := path.Join(folder, rootPackageFile)
		data, err := o.tree.ReadWithin(o.root, file, maxPackageFile, port.SoleName)
		switch {
		case errors.Is(err, fs.ErrNotExist) && folder != ".":
			continue
		case errors.Is(err, fs.ErrNotExist):
			return "", ""
		case err != nil:
			return file, copyPath(file) + ", which Node reads before it looks for " + name + ", could not be read: " + err.Error()
		}
		if why := answersImport(data, func(n string) bool { return n == name }); why != "" {
			return file, copyPath(file) + ", which Node reads before it looks for " + name + ", " + why
		}
		return "", ""
	}
}

// answersImport is why the package.json of data may answer an import of a name
// that named takes, "" where it cannot.
func answersImport(data []byte, named func(string) bool) string {
	v, err := canon.Decode(data)
	o, ok := v.(canon.Object)
	if err != nil || !ok {
		return "could not be read as JSON"
	}
	n, ok := o["name"].(canon.String)
	if _, exports := o["exports"]; ok && exports && named(string(n)) {
		return "has that name and has exports, which decide what the import loads"
	}
	return ""
}

// nearerPackage adds the finding of a package a built file would load in the
// place of the release's.
func (c *placedCheck) nearerPackage(n *nearerPackageError) {
	at := copyPath(n.nearer.at)
	msg := "Node takes the package at " + at + " before the one the lock names at " + copyPath(n.place) + ", so a built file would load its code"
	mend := "remove the package at " + at
	if n.nearer.why != "" {
		msg = n.nearer.why + ": a built file would not be held to load the release's code"
		mend = "take the exports out of " + at + ", give it another name, or remove it"
	}
	c.out.Findings = append(c.out.Findings, gateFinding(model.GatePackageNotTaken, c.say("package "+at),
		path.Join(c.l.Folder, project.LockPath), 0, msg, mend))
}
