// Package gomod is the adapter of port.Dependencies for the Go ecosystem: it
// reads the requires of a go.mod, indirect ones included, as go reads a main
// module's, by golang.org/x/mod/modfile and no parser of its own. A row is
// Replaced when a replace line names its module.
package gomod

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// File is the name of the manifest Reader reads.
const File = "go.mod"

// maxManifest is the most bytes a go.mod is read to; a larger file is an
// error, not a read.
const maxManifest = 8 << 20

// Reader reads a go.mod through Tree.
type Reader struct{ Tree port.Tree }

var _ port.Dependencies = Reader{}

// Read answers one row for each require of the go.mod at p, in the file's
// order, as the port says. Tree.Read follows no link, and a file of more than
// one name is read: a package manager's store hard-links what it installs.
func (r Reader) Read(root model.Root, p string) ([]model.Dependency, error) {
	f, err := r.parsed(root, p)
	if f == nil {
		return nil, err
	}
	replaced := replacedIn(f)
	var rows []model.Dependency
	for _, req := range f.Require {
		rows = append(rows, model.Dependency{Name: req.Mod.Path, Version: req.Mod.Version, Ecosystem: model.EcosystemGo, Replaced: replaced[req.Mod.Path]})
	}
	return rows, nil
}

// Module answers the module line of the go.mod at p, as the port says.
func (r Reader) Module(root model.Root, p string) (string, error) {
	f, err := r.parsed(root, p)
	if f == nil {
		return "", err
	}
	if f.Module == nil {
		return "", fmt.Errorf("%s: names no module", p)
	}
	if err := module.CheckImportPath(f.Module.Mod.Path); err != nil {
		return "", fmt.Errorf("%s: names the module %s, which go refuses: %w", p, f.Module.Mod.Path, err)
	}
	return f.Module.Mod.Path, nil
}

// parsed is the go.mod at p as go's own parser reads it, nil with no error
// where p is not a go.mod or there is none.
func (r Reader) parsed(root model.Root, p string) (*modfile.File, error) {
	if path.Base(p) != File {
		return nil, nil
	}
	e, err := r.Tree.Stat(root, p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if e.Size > maxManifest {
		return nil, fmt.Errorf("%s: too large to read (%d bytes, over %d)", p, e.Size, maxManifest)
	}
	data, err := r.Tree.Read(root, p)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	return parse(p, data)
}

// errTooLarge is a go.mod over maxManifest.
var errTooLarge = errors.New("too large to read")

// replacedIn is every module path a replace line names, for any version.
func replacedIn(f *modfile.File) map[string]bool {
	replaced := map[string]bool{}
	for _, rep := range f.Replace {
		replaced[rep.Old.Path] = true
	}
	return replaced
}

// parse is the one reading of a go.mod's bytes, each require held to what go takes.
func parse(p string, data []byte) (*modfile.File, error) {
	if len(data) > maxManifest {
		return nil, fmt.Errorf("%s: %w (over %d bytes)", p, errTooLarge, maxManifest)
	}
	f, err := modfile.Parse(p, data, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: not a go.mod: %w", p, err)
	}
	replaced := replacedIn(f)
	for _, req := range f.Require {
		// a require a replace covers is built from where the replace points, so
		// go holds its path to no registry's form (mylib => ./mylib is a module),
		// but still to the characters an import path may hold
		check := func() error { return module.Check(req.Mod.Path, req.Mod.Version) }
		if replaced[req.Mod.Path] {
			check = func() error { return module.CheckImportPath(req.Mod.Path) }
		}
		if err := check(); err != nil {
			return nil, fmt.Errorf("%s: requires %s at %s, which go refuses: %w", p, req.Mod.Path, req.Mod.Version, err)
		}
	}
	return f, nil
}

// Requires answers what the go.mod of those bytes requires, as the port says. An error names the file and the line and
// no text of it.
func (Reader) Requires(p string, data []byte) (model.DependencyManifest, bool, error) {
	if path.Base(p) != File {
		return model.DependencyManifest{}, false, nil
	}
	f, err := parse(p, data)
	if err != nil {
		return model.DependencyManifest{}, false, unread(p, err)
	}
	out := model.DependencyManifest{Ecosystem: model.EcosystemGo}
	if f.Module != nil && module.CheckImportPath(f.Module.Mod.Path) == nil {
		out.Name = f.Module.Mod.Path
	}
	for _, req := range f.Require {
		row := model.Requirement{Name: req.Mod.Path, Version: req.Mod.Version, Indirect: req.Indirect, From: model.FromRegistry}
		in, ok := inPlace(f.Replace, req.Mod)
		row.Replaced = ok
		switch {
		case !ok:
		case in.Version == "":
			row.From = model.FromFolder
		case module.CheckPath(in.Path) != nil:
			return model.DependencyManifest{}, false, &model.ManifestNotRead{Path: p, Why: "a replace names a module go refuses"}
		case in.Path != req.Mod.Path:
			row.InPlace = in.Path
		}
		out.Requires = append(out.Requires, row)
	}
	slices.SortStableFunc(out.Requires, func(a, b model.Requirement) int { return cmp.Compare(a.Name, b.Name) })
	return out, true, nil
}

// inPlace is what a replace puts in the place of a required module, and false where none applies to its version. As go
// takes them, one that names the version goes before one that names none.
func inPlace(all []*modfile.Replace, of module.Version) (module.Version, bool) {
	for _, version := range []string{of.Version, ""} {
		for _, r := range all {
			if r.Old.Path == of.Path && r.Old.Version == version {
				return r.New, true
			}
		}
	}
	return module.Version{}, false
}

// unread is the refusal of a go.mod without the parser's own words, which quote the line.
func unread(p string, err error) error {
	why := "not a go.mod that go takes"
	var all modfile.ErrorList
	switch {
	case errors.Is(err, errTooLarge):
		why = fmt.Sprintf("%v (over %d bytes)", errTooLarge, maxManifest)
	case errors.As(err, &all) && len(all) > 0:
		why = fmt.Sprintf("line %d is not a go.mod's", all[0].Pos.Line)
	}
	return &model.ManifestNotRead{Path: p, Why: why}
}
