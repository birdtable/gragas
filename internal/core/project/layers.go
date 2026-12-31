package project

// The order between the layers that say what holds in a folder (spec S39). It
// stands here alone. A package's line beats the project's, whatever each names;
// inside a layer the nearer line holds (nearer). One line stands apart: the
// lock's, for a rule that waits, which a package moves only by a line for that
// rule or for new.

import (
	"cmp"
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// PackagePin is the pin of a package of the project.
type PackagePin struct {
	// Folder is the package's, from the project's folder, and Path the pin's,
	// from the repository's root.
	Folder, Path string
	Pin          model.Pin
}

// Levels are the lines of level of the project's pin and of each package's,
// each package line's folders below its package: the whole of it where the
// line names none.
func (l Loaded) Levels() []model.PinLevel {
	out := slices.Clone(l.Pin.Levels)
	for _, p := range l.Packages {
		for _, k := range p.Pin.Levels {
			in := under(p.Folder, k.In)
			if len(in) == 0 {
				in = []string{p.Folder}
			}
			k.In, k.Package, k.File = in, p.Folder, p.Path
			out = append(out, k)
		}
	}
	return out
}

// compareLayers is above 0 where a is of a layer over b's, below 0 where it is
// of one under it, and 0 for two of one layer.
func compareLayers(a, b model.PinLevel) int {
	layer := func(k model.PinLevel) int {
		if k.Package != "" {
			return 1
		}
		return 0
	}
	return cmp.Compare(layer(a), layer(b))
}

// movesWaiting says whether k, which names a rule as narrowly as names, moves it
// where it waits: a package's line for all or for a subject does not.
func movesWaiting(k model.PinLevel, names int) bool {
	return k.Package == "" || names == namesRule
}
