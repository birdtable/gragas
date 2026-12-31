package project

// The order between the layers that say what holds in a folder (spec S39). It
// stands here alone. A package's line beats the project's, whatever each names;
// inside a layer the nearer line holds (nearer). One line stands apart: the
// lock's, for a rule that waits, which a package moves only by a line for that
// rule or for new.

import (
	"cmp"
	"slices"
	"strings"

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

// WithPackages is l with the pins of its packages, and with their lines of
// take and skip after the project's, each line's folders below its package: the
// whole of it where the line names none. The lines of level stay apart
// (Levels). Lines of packages l held before are dropped.
func (l Loaded) WithPackages(pins []PackagePin) Loaded {
	l.Packages = pins
	l.Pin.Take = slices.DeleteFunc(slices.Clone(l.Pin.Take), func(k model.Take) bool { return k.Package != "" })
	l.Pin.Skips = slices.DeleteFunc(slices.Clone(l.Pin.Skips), func(k model.Skip) bool { return k.Package != "" })
	for _, p := range pins {
		for _, k := range p.Pin.Take {
			k.In, k.Package, k.File = p.folders(k.In), p.Folder, p.Path
			l.Pin.Take = append(l.Pin.Take, k)
		}
		for _, k := range p.Pin.Skips {
			k.In, k.Package, k.File = p.folders(k.In), p.Folder, p.Path
			l.Pin.Skips = append(l.Pin.Skips, k)
		}
	}
	return l
}

// folders is the in of a line of p, from the project's folder.
func (p PackagePin) folders(in []string) []string {
	if len(in) == 0 {
		return []string{p.Folder}
	}
	return under(p.Folder, in)
}

// decides is the verdict of the lines at the path at, from the repository's
// root, "" for no path in particular, and the line that says so, nil where none
// does. It is where the layers stand in order:
//   - a package's skip that covers the path leaves the rule out;
//   - a package's lift takes back the project's skips there;
//   - then the project's lines: one that names the rule beats one that names a
//     subject, then the narrower folder wins, then a skip beats a take;
//   - a package's take adds to what the project's lines take, and no more.
func (l lines) decides(at string) (Verdict, *line) {
	lifted := l.first(at, func(k line) bool { return k.lift })
	if k := l.first(at, func(k line) bool { return k.pkg && k.skip }); k != nil {
		return LeftOut, k
	}
	best := l.first(at, func(k line) bool { return !k.pkg && (!k.skip || lifted == nil) })
	switch {
	case best != nil && best.skip:
		return LeftOut, best
	case best != nil && lifted == nil:
		return InScope, best
	case best != nil:
		return InScope, lifted
	}
	added := l.first(at, func(k line) bool { return k.pkg && !k.skip && !k.lift })
	switch {
	case added != nil:
		return InScope, added
	case l.taking:
		return NotTaken, nil
	}
	return InScope, lifted
}

// first is the line that wins of those of that cover at, nil where none does.
func (l lines) first(at string, of func(line) bool) *line {
	var best *line
	depth := 0
	for i, k := range l.all {
		if !of(k) {
			continue
		}
		d, covers := k.depth(at)
		if covers && (best == nil || beats(k, d, *best, depth)) {
			best, depth = &l.all[i], d
		}
	}
	return best
}

// Says is the line that decides a rule's verdict at a path: the pin that holds
// it, the package whose pin it is, "" for the project's, and its line there.
type Says struct {
	File, Package string
	Line          int
	Reason        string
	// Lift is a line that lifts a skip of the project's.
	Lift bool
}

// InForce is the verdict of the lines of take and skip on r at the path at,
// from the repository's root, and the line that says so. ok is false where no
// line says anything.
func (s Scope) InForce(r model.Rule, at string) (Verdict, Says, bool) {
	v, k := s.linesOf(r).decides(at)
	if k == nil {
		return v, Says{}, false
	}
	return v, Says{File: k.file, Package: k.from, Line: k.line, Reason: k.reason, Lift: k.lift}, true
}

// lifted gives each line of the project's skip that a package's lift names the
// folders of the lift in Except, anew. skips name rules by id.
func lifted(skips []model.Skip) []model.Skip {
	for i, s := range skips {
		if s.Lift || s.Package != "" || s.Rule == "" {
			continue
		}
		var except []string
		for _, k := range skips {
			if k.Lift && k.Rule == s.Rule {
				except = append(except, overlap(k.In, s.In)...)
			}
		}
		skips[i].Except = except
	}
	return skips
}

// LiftedIn says whether a lift of the line s lies in its folder in, or holds it.
func LiftedIn(s model.Skip, in string) bool {
	return slices.ContainsFunc(s.Except, func(f string) bool { return below(in, f) || below(f, in) })
}

// overlap are the folders of lifts that share a path with one of in; no in is
// the whole project.
func overlap(lifts, in []string) []string {
	var out []string
	for _, f := range lifts {
		if len(in) == 0 || slices.ContainsFunc(in, func(i string) bool { return below(i, f) || below(f, i) }) {
			out = append(out, f)
		}
	}
	return out
}

// below says whether the path at is dir or lies below it.
func below(dir, at string) bool { return at == dir || strings.HasPrefix(at, dir+"/") }

// Lifts says whether the lift k takes back a skip among skips, which name rules
// by id.
func Lifts(k model.Skip, skips []model.Skip) bool {
	return slices.ContainsFunc(skips, func(s model.Skip) bool {
		return !s.Lift && s.Package == "" && s.Rule == k.Rule && len(overlap(k.In, s.In)) > 0
	})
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
