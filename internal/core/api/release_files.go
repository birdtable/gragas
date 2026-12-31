package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// errNotListed is a file the release does not ship.
var errNotListed = errors.New("the release does not list it")

// releaseAt is a release's folder as a run reads a file of it: held is the
// copy the run verified, nil where it verified none with a list of digests (a
// folder pin, a release with no bundle).
type releaseAt struct {
	tree port.Tree
	root model.Root
	held *release.Fetched
	// named is the release whose package is the one installed, where held is a
	// join of several, which lists no manifest: the first's, which the tools
	// read and run. nil where held says it.
	named *release.Fetched
}

// atRelease is the folder root, read as got holds it when the run read got.
func atRelease(tree port.Tree, root model.Root, got *pinnedRelease) releaseAt {
	r := releaseAt{tree: tree, root: root}
	if got != nil {
		r.held = &got.held
		if got.entries != nil {
			r.named = &got.entries[0].held
		}
	}
	return r
}

// read is the bytes of the file at. A verified copy gives it only with the
// digest its list gives (listedFile); without one it is read by its path, and
// a file that cannot be read is none of the release's, errNotListed.
func (r releaseAt) read(at string) ([]byte, error) {
	if r.held == nil {
		b, err := r.tree.Read(r.root, at)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errNotListed, err)
		}
		return b, nil
	}
	if listedDigest(*r.held, at) == "" {
		return nil, fmt.Errorf("%s: %w", at, errNotListed)
	}
	return listedFile(r.tree, *r.held, at, "")
}

// packageName is plugins.PackageName of the release, its manifest read as read
// reads a file.
func (r releaseAt) packageName(l plugin.LocateNpm) (string, error) {
	if r.named != nil {
		r.held = r.named
	}
	var name string
	var err error
	if r.held == nil {
		name, err = plugins.PackageName(r.tree, r.root, l)
	} else {
		var b []byte
		if b, err = r.read(l.Manifest); err == nil {
			name, err = plugins.PackageNameIn(b, l)
		}
	}
	if err != nil {
		return "", fmt.Errorf("the package the release is published as: %w", err)
	}
	return name, nil
}

// licenseOf is the LICENSE at the root of the rulebook in dir, as it is, or
// no file where there is none. A link or a folder of that name is the read's
// error.
func licenseOf(p port.Ports, root model.Root, dir string) ([]model.File, error) {
	at := below(dir, folderLicense)
	data, err := p.Tree.Read(root, at)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", at, err)
	}
	return []model.File{{Path: folderLicense, Data: data}}, nil
}

// filesBelow is every file below dir in root, each at its path below dir
// placed under at, as the files they are.
func filesBelow(p port.Ports, root model.Root, dir, at string) ([]model.File, error) {
	entries, err := p.Tree.List(root, dir, model.Every)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", dir, err)
	}
	var out []model.File
	for _, e := range entries {
		if e.Dir {
			continue
		}
		rel := e.Path
		if dir != "" && dir != "." {
			rel = strings.TrimPrefix(e.Path, dir+"/")
		}
		data, err := p.Tree.Read(root, e.Path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Path, err)
		}
		out = append(out, model.File{Path: path.Join(at, rel), Data: data})
	}
	return out, nil
}
