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
// its root. Each declares what ScopeOf says applies to its folder. A manifest
// that names what the pin does not is a *Widened, with the first such finding.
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
		if len(scope.Widened) > 0 {
			return nil, &Widened{FileError{scope.Widened[0]}}
		}
		out = append(out, Package{ID: int64(i + 1), Path: f, Tags: append(model.DeclaredTags(scope.Parts, scope.Kinds), scope.Tags...)})
	}
	return out, nil
}

// Widened is a manifest that names a part or a kind the pin does not, so which
// rules apply below it is not said. It is the manifest's FileError too.
type Widened struct{ FileError }

func (e *Widened) Unwrap() error { return &e.FileError }

// packageIDs are the numbers of pkgs by their folders.
func packageIDs(pkgs []Package) map[string]int64 {
	out := make(map[string]int64, len(pkgs))
	for _, pkg := range pkgs {
		out[pkg.Path] = pkg.ID
	}
	return out
}

// packageOf is the package the file at p is in: the nearest one at or above
// it. ids holds the root.
func packageOf(ids map[string]int64, p string) int64 {
	for d := path.Dir(p); ; d = path.Dir(d) {
		if id, ok := ids[d]; ok || d == "." {
			return id
		}
	}
}

// A Dimension is a row of the rulebook's dimensions: its name, and what
// happens when a package declares no tag of it.
type Dimension struct {
	ID          string
	WhenMissing string
}

// Holding are the folders of the packages of pkgs that hold paths, in the order
// of pkgs, each once: of a file the package it is in, and of a package's own
// folder that package. pkgs holds the root.
func Holding(pkgs []Package, paths []string) []string {
	ids, held := packageIDs(pkgs), map[int64]bool{}
	for _, p := range paths {
		held[packageOf(ids, path.Join(p, "x"))] = true
	}
	var out []string
	for _, pkg := range pkgs {
		if held[pkg.ID] {
			out = append(out, pkg.Path)
		}
	}
	return out
}

// Undeclared are the rows of pkgs over dims: for each dimension whose
// when_missing is refuse or warn, each package that declares no tag of it, by
// dimension and then package.
func Undeclared(dims []Dimension, pkgs []Package) []model.MissingTag {
	var out []model.MissingTag
	for _, d := range dims {
		if d.WhenMissing != "refuse" && d.WhenMissing != "warn" {
			continue
		}
		for _, p := range pkgs {
			if !slices.ContainsFunc(p.Tags, func(t string) bool { return strings.HasPrefix(t, d.ID+":") }) {
				out = append(out, model.MissingTag{Package: p.Path, Dimension: d.ID, Warns: d.WhenMissing == "warn"})
			}
		}
	}
	return out
}
