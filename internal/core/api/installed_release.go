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

// errNotThere is a place with no package's folder at it. A package that is
// there and lacks a file is not that: it is not the release.
var errNotThere = errors.New("nothing is there")

// release fills the releases cache with the release want names from the package
// at p.at. No other folder is asked. The place and the form of want are judged
// before one is opened, want needs its content hash, and nothing in the package
// is started. The folder opened is judged by where it is once every link and
// every short name of it is followed, since the text of p.at hides both. A
// package that is not there matches fs.ErrNotExist.
func (p installedPackage) release(ctx context.Context, want release.Want) (model.Placed, error) {
	if err := p.placed(); err != nil {
		return model.Placed{}, err
	}
	want.NeedHash = true
	if err := release.WantForm(want); err != nil {
		return model.Placed{}, packageNotTaken(p.at, err)
	}
	dir, err := p.open()
	if err != nil {
		return model.Placed{}, packageNotTaken(p.at, err)
	}
	got, err := p.fill(ctx, dir, want)
	if err != nil {
		return model.Placed{}, packageNotTaken(p.at, err)
	}
	return got, nil
}

// placed is why p.at is no place a package is taken from, judged by its text.
func (p installedPackage) placed() error {
	switch {
	case p.at == "":
		return errNoInstalledAt
	case !release.PlainPath(p.at):
		return errInstalledAt
	}
	return nil
}

// gone says no package is there to take: the lock names no place for one, or
// nothing is at the place it names.
func (p installedPackage) gone() bool {
	if p.at == "" {
		return true
	}
	if p.placed() != nil {
		return false
	}
	_, err := p.open()
	return errors.Is(err, errNotThere)
}

// open is the package's folder, once every link of its place is followed:
// inside the project, and not git's or gragas's own.
func (p installedPackage) open() (model.Root, error) {
	dir, err := plugins.OpenBuild(p.tree, p.root, path.Dir(p.at), path.Base(p.at))
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: %w", errNotThere, err)
	} else if err != nil {
		return "", fmt.Errorf("open its folder: %w", err)
	}
	in, err := p.tree.Within(p.root, string(dir))
	if err != nil {
		return "", err
	}
	if project.OfGragasOrGit(in) {
		return "", errInstalledIn
	}
	return dir, nil
}

// errNotTheLocks is a project read at a release whose files are not those the
// lock's fingerprint is of, so nothing read can judge the package.
var errNotTheLocks = errors.New("the release that was read is not the one the lock records, so nothing holds the package")

// differs is why the package is not the release whose files held lists, and nil
// where it is. It is opened as release opens it, and fills nothing.
func (p installedPackage) differs(ctx context.Context, held map[string]string) error {
	if err := p.placed(); err != nil {
		return err
	}
	dir, err := p.open()
	if err != nil {
		return err
	}
	if err := release.PackageDiffers(ctx, p.tree, dir, held); err != nil {
		return fmt.Errorf("compare its files: %w", err)
	}
	return nil
}

// packageReason is why, for which the installed package at at is not taken, as
// a person is told it. It is said by its kind: the words of another error may
// name a folder of this machine, so they are not repeated. A path that holds a
// login is hidden, and what would repeat it.
func packageReason(at string, why error) string {
	if errors.Is(why, errInstalledAt) {
		return errInstalledAt.Error()
	}
	said := copyPath(at)
	if errors.Is(why, errNotThere) {
		return "the lock names an installed package at " + said + ", and " + errNotThere.Error()
	}
	reason := "it could not be read whole"
	_, refused := errors.AsType[*release.Refused](why)
	switch {
	case said != at:
		reason = "the reason is not shown, since it would repeat the path"
	case errors.Is(why, port.ErrOutside):
		reason = "a link leads out of the project"
	case errors.Is(why, errInstalledIn):
		reason = errInstalledIn.Error()
	case errors.Is(why, errNotTheLocks):
		reason = errNotTheLocks.Error()
	case errors.Is(why, port.ErrOtherFiles):
		reason = "its files are not those of the release the project has recorded"
	case refused:
		reason = "it holds what no release holds, or it changed while it was read"
	}
	return "the installed package at " + said + " is not taken: " + reason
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
