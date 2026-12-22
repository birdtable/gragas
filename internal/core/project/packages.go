package project

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// A Package is the project's own folder, or a folder below it that holds a
// package manifest, with the tags it declares.
type Package struct {
	// ID numbers the package in the project's tables, from 1.
	ID int64
	// Path is the package's folder, from the project's root; . for the root.
	Path string
	// Tags are the tags it declares, each dimension:name: the pin's, as its
	// manifest narrows them.
	Tags []string
}

// Packages are the packages of the project, by path: its own folder, and every
// folder below it that holds a manifest among paths, the project's files from
// its root. Each declares what ScopeOf says applies to its folder.
func Packages(tree port.Tree, l Loaded, names Names, paths []string) ([]Package, error) {
	folders := []string{"."}
	for _, p := range paths {
		if d, ok := strings.CutSuffix(p, "/"+names.Manifest); ok {
			folders = append(folders, d)
		}
	}
	slices.Sort(folders)
	out := make([]Package, 0, len(folders))
	for i, f := range folders {
		at := path.Join(l.Folder, f)
		if at == "." {
			at = ""
		}
		scope, err := ScopeOf(tree, l, names, at)
		if err != nil {
			return nil, err
		}
		out = append(out, Package{ID: int64(i + 1), Path: f, Tags: model.DeclaredTags(scope.Parts, scope.Kinds)})
	}
	return out, nil
}

// packageOf is the package the file at p is in: the nearest one at or above
// it. pkgs holds the root.
func packageOf(pkgs []Package, p string) int64 {
	for d := path.Dir(p); ; d = path.Dir(d) {
		for _, pkg := range pkgs {
			if pkg.Path == d {
				return pkg.ID
			}
		}
		if d == "." {
			return 0
		}
	}
}

// A Dimension is a row of the rulebook's dimensions: its name, and what
// happens when a package declares no tag of it.
type Dimension struct {
	ID          string
	WhenMissing string
}

// A Missing is a refusal row: a package that declares no tag of a dimension
// that refuses that.
type Missing struct {
	Package   string
	Dimension string
}

// Undeclared are the refusal rows of pkgs over dims: for each dimension whose
// when_missing is refuse, each package that declares no tag of it, by
// dimension and then package.
func Undeclared(dims []Dimension, pkgs []Package) []Missing {
	var out []Missing
	for _, d := range dims {
		if d.WhenMissing != "refuse" {
			continue
		}
		for _, p := range pkgs {
			if !slices.ContainsFunc(p.Tags, func(t string) bool { return strings.HasPrefix(t, d.ID+":") }) {
				out = append(out, Missing{Package: p.Path, Dimension: d.ID})
			}
		}
	}
	return out
}
