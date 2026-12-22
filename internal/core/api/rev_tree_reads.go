package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// errNotAtRev is a call on a rev tree's root that the rev cannot answer:
// where a host path lies in it, a root opened below it, or a walk of it as an
// fs.FS. It is refused there, and never answered from the working tree.
// maxBound is the largest int64, no bound: a max of it is refused, as the disk
// refuses it, so max+1 never overflows.
const maxBound = 1<<63 - 1

var errNotAtRev = errors.New("the root is read as its commit holds it, which has no answer to this call, and the working tree is not read in its place")

// at is p as the tree keys it, refused as the disk's Tree refuses it: a path
// that leaves the root matches port.ErrOutside, and so, when link is set, does
// a path with a link of the rev at any of its parts, which is never followed.
func (t *revTree) at(op, p string, link bool) (string, error) {
	p = revPath(p)
	if p == ".." || strings.HasPrefix(p, "../") || path.IsAbs(p) {
		return "", &fs.PathError{Op: op, Path: p, Err: port.ErrOutside}
	}
	for d := p; link && d != "" && d != "."; d = path.Dir(d) {
		if e, ok := t.files[d]; ok && e.Link {
			return "", &fs.PathError{Op: op, Path: p, Err: fmt.Errorf("%s is a link, and no link is followed on a path read at a rev: %w", d, port.ErrOutside)}
		}
	}
	return p, nil
}

// ReadWithin is Read of the rev, with the disk's bound: a max outside
// [0, MaxInt64), or a names that is no rule, is refused before anything is
// read, and a file of more than max bytes matches pluginbundle.ErrOverBound and
// answers no bytes. A blob of a rev has the one name its tree gives it, so no
// file here has many names, and SoleName and AnyName read alike. LinkedName is
// refused: no link of a rev is followed. A file only
// the working tree holds is not there, however the disk holds it.
func (t *revTree) ReadWithin(root model.Root, p string, max int64, names port.Names) ([]byte, error) {
	if root != t.root {
		return t.Tree.ReadWithin(root, p, max, names)
	}
	switch names {
	case port.SoleName, port.AnyName:
		return t.within(root, p, max)
	case port.LinkedName:
		return nil, &fs.PathError{Op: "read", Path: p, Err: errNotAtRev}
	}
	return nil, fmt.Errorf("read %s: names %d is not SoleName, AnyName or LinkedName", p, names)
}

// within is Read of the rev root, with the disk's bound.
func (t *revTree) within(root model.Root, p string, max int64) ([]byte, error) {
	if max < 0 || max == maxBound {
		return nil, fmt.Errorf("read %s: the bound %d is outside [0, %d)", p, max, int64(maxBound))
	}
	q, err := t.at("read", p, true)
	if err != nil {
		return nil, err
	}
	if e, ok := t.files[q]; ok && e.Size > max {
		return nil, fmt.Errorf("read %s: it is over the %d bytes allowed: %w", q, max, pluginbundle.ErrOverBound)
	}
	b, err := t.Read(root, q)
	if errors.Is(err, fs.ErrNotExist) {
		t.absent = append(t.absent, q)
	}
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("read %s: it is over the %d bytes allowed: %w", q, max, pluginbundle.ErrOverBound)
	}
	return b, nil
}

// Within places a host path, following the disk's links, so it has no
// answer at a rev: it is refused for the tree's root.
func (t *revTree) Within(root model.Root, abs string) (string, error) {
	if root != t.root {
		return t.Tree.Within(root, abs)
	}
	return "", &fs.PathError{Op: "within", Path: abs, Err: errNotAtRev}
}

// Written places a host path as the disk spells its root, so it has no
// answer at a rev: it is refused for the tree's root.
func (t *revTree) Written(root model.Root, abs string) (string, error) {
	if root != t.root {
		return t.Tree.Written(root, abs)
	}
	return "", &fs.PathError{Op: "written", Path: abs, Err: errNotAtRev}
}

// OpenIn answers the tree's own root for "" or ".", read at the rev as every
// other read of it is. A folder below it would be a root the disk opens, so it
// is refused, and a dir that leaves the root matches port.ErrOutside.
func (t *revTree) OpenIn(root model.Root, dir string) (model.Root, error) {
	if root != t.root {
		return t.Tree.OpenIn(root, dir)
	}
	d, err := t.at("open", dir, true)
	if err != nil {
		return "", err
	}
	if d == "" {
		return t.root, nil
	}
	return "", &fs.PathError{Op: "open", Path: d, Err: errNotAtRev}
}

// FS is the disk's walk of a root, so it has no answer at a rev: it is
// refused for the tree's root.
func (t *revTree) FS(root model.Root) (fs.FS, error) {
	if root != t.root {
		return t.Tree.FS(root)
	}
	return nil, &fs.PathError{Op: "fs", Path: ".", Err: errNotAtRev}
}

// Open opens a folder by its host path, which names no root yet: it is the
// wrapped Tree's. A folder that is the tree's root answers that root, whose
// reads are then the rev's.
func (t *revTree) Open(dir string) (model.Root, error) { return t.Tree.Open(dir) }

// Locate is Open of the folder that holds marker, the wrapped Tree's.
func (t *revTree) Locate(start, marker string) (model.Root, error) {
	return t.Tree.Locate(start, marker)
}

var _ port.Tree = (*revTree)(nil)
