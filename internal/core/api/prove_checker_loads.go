package coreapi

// Whether a proof's run would load the rulebook's own build of a checker, and
// no other code in its place.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// loads is why a run would not load the code the digest of name is of, "" where
// it would. It is asked before a run and again after it.
func (c proveCheckers) loads(name string) (string, error) {
	folder := path.Join(model.CheckersDir, name)
	at := copyPath(folder)
	entries, err := c.tree.List(c.home, folder, model.Every)
	if err != nil {
		return "", fmt.Errorf("list %s: %w", folder, err)
	}
	// an install there holds links, and every file there would key the cell
	installed := path.Join(folder, packagesFolder)
	if slices.ContainsFunc(entries, func(e model.Entry) bool { return e.Path == installed || strings.HasPrefix(e.Path, installed+"/") }) {
		return copyPath(installed) + " is there, and a cell is keyed by every file of " + at + ": build the checker, then remove that folder", nil
	}
	if i := slices.IndexFunc(entries, func(e model.Entry) bool { return e.Special }); i >= 0 {
		return copyPath(entries[i].Path) + " is a link or no file, so its bytes are not the ones the cell would be keyed by", nil
	}
	built := path.Join(folder, checkerEntry)
	if !slices.ContainsFunc(entries, func(e model.Entry) bool { return !e.Dir && e.Path == built }) {
		return "there is no " + copyPath(built) + ", so the checker is not built", nil
	}
	// Node reads the nearest one for the kind of module a file is, and this one
	// is in no cell's key
	above := path.Join(model.CheckersDir, rootPackageFile)
	if !slices.ContainsFunc(entries, func(e model.Entry) bool { return e.Path == path.Join(folder, rootPackageFile) }) {
		_, err := c.tree.ReadWithin(c.home, above, maxPackageFile, port.SoleName)
		if !errors.Is(err, fs.ErrNotExist) {
			return copyPath(above) + " is there, which Node reads for " + at + ", and no cell is keyed by it: give the checker a " + rootPackageFile + " of its own, or remove that file", nil
		}
	}
	real, err := c.tree.OpenIn(c.home, folder)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", folder, err)
	}
	if string(real) != path.Join(string(c.home), folder) {
		return at + " is reached through a link", nil
	}
	if why, err := c.ownPackage(); err != nil || why != "" {
		return why, err
	}
	link := path.Join(packagesFolder, c.rulebook)
	linked, err := c.tree.OpenIn(c.root, link)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "there is no " + copyPath(link) + ": link the rulebook's repository to itself, as a dev dependency \"file:.\" does", nil
	case err != nil:
		return copyPath(link) + " could not be followed: " + err.Error(), nil
	case linked != c.home:
		return copyPath(link) + " is not a link to the folder that holds " + at + ", so a run would load other code", nil
	}
	return "", nil
}

// ownPackage is why the package.json of the folder a run loads from could send
// the built file's import elsewhere, "" where it cannot.
func (c proveCheckers) ownPackage() (string, error) {
	data, err := c.tree.ReadWithin(c.home, rootPackageFile, maxPackageFile, port.SoleName)
	if errors.Is(err, fs.ErrNotExist) {
		return "the rulebook has no " + rootPackageFile + " that names it " + c.rulebook, nil
	}
	if err != nil {
		return "the rulebook's " + rootPackageFile + " could not be read: " + err.Error(), nil
	}
	v, err := canon.Decode(data)
	o, ok := v.(canon.Object)
	if err != nil || !ok {
		return "the rulebook's " + rootPackageFile + " could not be read as JSON", nil
	}
	if n, ok := o["name"].(canon.String); !ok || string(n) != c.rulebook {
		return "the rulebook's " + rootPackageFile + " does not name it " + c.rulebook, nil
	}
	if _, ok := o["exports"]; ok {
		return "the rulebook's " + rootPackageFile + " has exports, which decide which file an import loads", nil
	}
	return "", nil
}

// nearer is why an example of a binding could put other code before the
// linked package: it places a file below a node_modules, or a package.json that
// may answer the import.
func (c proveCheckers) nearer(name string, rules []model.Rule, pairs []proof.Pair) (string, error) {
	for _, r := range rules {
		for _, b := range r.Bindings {
			i := slices.IndexFunc(pairs, func(p proof.Pair) bool { return p.Rule == r.ID && p.Number == b.Pair })
			if _, takes := c.takes[b.Tool]; !takes || i < 0 {
				continue
			}
			if at, why := c.below(pairs[i], b); at != "" {
				folder := copyPath(path.Join(model.CheckersDir, name))
				tail := ", which a run would load in the place of " + folder
				if why != "" {
					tail = why + ", so a run would not be held to load " + folder
				}
				return "an example of " + string(r.ID) + " places " + copyPath(at) + tail, nil
			}
		}
	}
	return "", nil
}

// below is a path at which a run of b places such a file, "" with none, and
// what is said of it after the path. Names are compared without regard to case,
// as a file system may.
func (c proveCheckers) below(pair proof.Pair, b model.Binding) (at, why string) {
	placed, err := proof.Place(c.say, pair, b, nil)
	if err != nil {
		// the run places nothing of this binding, and says so of its case
		return "", ""
	}
	own := func(n string) bool { return strings.EqualFold(n, c.rulebook) }
	for _, files := range append([][]model.File{placed.Good, placed.Bad}, placed.MoreBad...) {
		for _, f := range files {
			if strings.Contains("/"+strings.ToLower(f.Path), "/"+packagesFolder+"/"+c.rulebook+"/") {
				return f.Path, ""
			}
			if strings.EqualFold(path.Base(f.Path), rootPackageFile) {
				if why := answersImport(f.Data, own); why != "" {
					return f.Path, ", which " + why
				}
			}
		}
	}
	return "", ""
}

// importedBy is whether the plugin of m loads the code of the checker name: it
// needs the feature, or the rulebook holds the file a built one imports.
func (c proveCheckers) importedBy(m plugin.Tool, name string) (bool, error) {
	if slices.Contains(m.Needs, plugin.FeatureEntryChecker) {
		return true, nil
	}
	folder := path.Join(model.CheckersDir, name)
	entries, err := c.tree.List(c.home, folder, model.Every)
	if err != nil {
		return false, fmt.Errorf("list %s: %w", folder, err)
	}
	built := path.Join(folder, checkerEntry)
	return slices.ContainsFunc(entries, func(e model.Entry) bool { return !e.Dir && e.Path == built }), nil
}
