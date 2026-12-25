package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// packagesFolder is where npm and pnpm keep the packages of a folder's project.
const packagesFolder = "node_modules"

// findPackage is the place a lock is to name for the installed package name: the
// path, relative to the project's root, of the nearest one at or above the
// folder unit, the root the last that is asked. It is the path the package was
// found by, not the one a link of it ends at, since an install changes that
// one. It is empty where none is installed. A name that is no package's is
// refused before a path is made of it, and so is a package that a link leads
// out of the project to.
func findPackage(tree port.Tree, root model.Root, unit, name string) (string, error) {
	if !plugins.IsPackageName(name) {
		return "", fmt.Errorf("%s is not a package's name, so no installed package is looked for", copyPath(model.Shown(name)))
	}
	if unit != "" && unit != "." && !release.PlainPath(unit) {
		return "", errUnitFolder
	}
	c, err := nearestBuild(tree, root, dirOrDot(unit), installLocate{name: name, resolveFrom: packagesFolder})
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", nil
	case err != nil:
		return "", packageNotTaken(c.at, err)
	}
	return c.at, nil
}

// errUnitFolder is a unit's folder that is no path inside the project.
var errUnitFolder = errors.New("the unit's folder is not a plain path inside the project, so no installed package is looked for from it")

// installedPackage is the package of a release at the place a lock names, and
// what fills the releases cache from it.
type installedPackage struct {
	tree port.Tree
	// root is the project's, which no package is taken from outside of.
	root model.Root
	// at is the package's folder, relative to root.
	at string
	// fill makes the filled copy from the package at pkg (release.Fill).
	fill func(ctx context.Context, pkg model.Root, want release.Want) (model.Placed, error)
}

// errNoInstalledAt is a lock that names no place of an installed package.
var errNoInstalledAt = errors.New("the lock names no installed package to fill the releases cache from")

// errInstalledAt is a lock that names a place no package is taken from.
var errInstalledAt = errors.New("the place the lock names for the installed package is not a plain path inside the project")

// errInstalledIn is a place whose folder is git's or gragas's own.
var errInstalledIn = errors.New("its folder is inside .git or .gragas, where no package is installed")

// release fills the releases cache with the release want names from the package
// at p.at. No other folder is asked. The place and the form of want are judged
// before one is opened, want needs its content hash, and nothing in the package
// is started. The folder opened is judged by where it is once every link and
// every short name of it is followed, since the text of p.at hides both. A
// package that is not there matches fs.ErrNotExist.
func (p installedPackage) release(ctx context.Context, want release.Want) (model.Placed, error) {
	switch {
	case p.at == "":
		return model.Placed{}, errNoInstalledAt
	case !release.PlainPath(p.at):
		return model.Placed{}, errInstalledAt
	}
	want.NeedHash = true
	if err := release.WantForm(want); err != nil {
		return model.Placed{}, packageNotTaken(p.at, err)
	}
	dir, err := plugins.OpenBuild(p.tree, p.root, path.Dir(p.at), path.Base(p.at))
	if err != nil {
		return model.Placed{}, packageNotTaken(p.at, err)
	}
	in, err := p.tree.Within(p.root, string(dir))
	if err == nil && project.OfGragasOrGit(in) {
		err = errInstalledIn
	}
	if err != nil {
		return model.Placed{}, packageNotTaken(p.at, err)
	}
	got, err := p.fill(ctx, dir, want)
	if err != nil {
		return model.Placed{}, packageNotTaken(p.at, err)
	}
	return got, nil
}

// packageNotTaken is err, why the installed package at at is not taken. Its
// words may quote the path again, so they are left out where the path is not
// shown, and errors.Is still sees err.
func packageNotTaken(at string, err error) error {
	if said := copyPath(at); said != at {
		return &maskedError{err: err, text: "the installed package at " + said + " is not taken: the reason is not shown, since it would repeat the path"}
	}
	return fmt.Errorf("the installed package at %s is not taken: %w", at, err)
}
