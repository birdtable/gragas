package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// installedCopies are the installed builds of the project: for each unit and
// each place of locates, the nearest one from the unit's folder up to root, as a
// package manager places a build in the package or above it. One folder is one
// copy, however many units or links lead to it. A place whose nearest one does
// not open, as a folder a link leads out of the project, is a finding, once, for
// its files cannot be held to the lock.
func installedCopies(tree port.Tree, root model.Root, units []unit, locates []installLocate) ([]installedCopy, []model.GateFinding) {
	var out []installedCopy
	var refused []model.GateFinding
	seen := map[string]bool{} // each copy by its root, each refused place by its path
	for _, u := range units {
		for _, l := range locates {
			c, err := nearestBuild(tree, root, dirOrDot(u.dir), l)
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				if seen[c.at] {
					continue
				}
				seen[c.at] = true
				why := "could not be opened as a folder"
				if errors.Is(err, port.ErrOutside) {
					why = "is reached by a link that leads out of the project"
				}
				refused = append(refused, gateFinding(model.GateInstalledFileDiffers, "package "+l.name, c.at, 0,
					"the installed build "+c.at+" "+why+", so its files were not held to the lock", installedFix))
			case !seen[string(c.dir)]:
				seen[string(c.dir)] = true
				out = append(out, c)
			}
		}
	}
	return out, refused
}

// nearestBuild is the build at the place l in the folder from, relative to root,
// or in the nearest folder above it that has one there, root itself the last.
// Its error matches fs.ErrNotExist where none has one; any other is of the place
// the copy it answers names, and nothing above that place is asked.
func nearestBuild(tree port.Tree, root model.Root, from string, l installLocate) (installedCopy, error) {
	for {
		below := path.Join(from, l.resolveFrom)
		dir, err := plugins.OpenBuild(tree, root, below, l.name)
		c := installedCopy{l, path.Join(below, l.name), dir}
		if err == nil {
			return c, nil
		}
		if !errors.Is(err, fs.ErrNotExist) || from == "." {
			return c, fmt.Errorf("open the installed build %s: %w", c.at, err)
		}
		from = path.Dir(from)
	}
}
