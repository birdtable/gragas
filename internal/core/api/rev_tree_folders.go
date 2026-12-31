package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// revFolders is a revTree that also opens a folder below its root, as a root
// whose reads are the rev's too: what CI compares a claim with reads a
// project's own folder, and a folder source, as the commit holds them, never
// from the disk. A root it opens has a name no disk has, so a call revFolders
// does not answer fails where the Tree below is asked, and reads nothing.
type revFolders struct {
	*revTree
	// below are the folders opened, each with its path under the rev's root.
	below map[model.Root]string
}

func newRevFolders(t *revTree) revFolders {
	return revFolders{revTree: t, below: map[model.Root]string{}}
}

// in is root and p as the rev's own: the rev's root and the path under it for
// a folder opened here, else both as given. A p that leaves such a folder
// matches port.ErrOutside.
func (t revFolders) in(op string, root model.Root, p string) (model.Root, string, error) {
	dir, ok := t.below[root]
	if !ok {
		return root, p, nil
	}
	q := revPath(p)
	if q == ".." || strings.HasPrefix(q, "../") || strings.HasPrefix(q, "/") {
		return "", "", &fs.PathError{Op: op, Path: p, Err: port.ErrOutside}
	}
	return t.root, path.Join(dir, q), nil
}

// under is e with its path counted from the folder root names.
func (t revFolders) under(root model.Root, e model.Entry) model.Entry {
	if dir, ok := t.below[root]; ok {
		e.Path = strings.TrimPrefix(strings.TrimPrefix(e.Path, dir), "/")
	}
	return e
}

func (t revFolders) OpenIn(root model.Root, dir string) (model.Root, error) {
	at, p, err := t.in("open", root, dir)
	if err != nil {
		return "", err
	}
	if at != t.root {
		return t.Tree.OpenIn(at, p)
	}
	d, err := t.at("open", p, true)
	switch {
	case err != nil:
		return "", err
	case d == "":
		return t.root, nil
	}
	if _, file := t.files[d]; file {
		return "", &fs.PathError{Op: "open", Path: d, Err: errors.New("is not a folder")}
	}
	if !t.isDir(d) {
		return "", &fs.PathError{Op: "open", Path: d, Err: fs.ErrNotExist}
	}
	opened := model.Root(fmt.Sprintf("%s\x00%s", t.root, d))
	t.below[opened] = d
	return opened, nil
}

func (t revFolders) Read(root model.Root, p string) ([]byte, error) {
	at, p, err := t.in("read", root, p)
	if err != nil {
		return nil, err
	}
	return t.revTree.Read(at, p)
}

func (t revFolders) ReadWithin(root model.Root, p string, max int64, names port.Names) ([]byte, error) {
	at, p, err := t.in("read", root, p)
	if err != nil {
		return nil, err
	}
	return t.revTree.ReadWithin(at, p, max, names)
}

func (t revFolders) Stat(root model.Root, p string) (model.Entry, error) {
	at, q, err := t.in("stat", root, p)
	if err != nil {
		return model.Entry{}, err
	}
	e, err := t.revTree.Stat(at, q)
	return t.under(root, e), err
}

func (t revFolders) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	at, q, err := t.in("list", root, dir)
	if err != nil {
		return nil, err
	}
	out, err := t.revTree.List(at, q, scope)
	for i := range out {
		out[i] = t.under(root, out[i])
	}
	return out, err
}

var _ port.Tree = revFolders{}
