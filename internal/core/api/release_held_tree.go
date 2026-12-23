package coreapi

// A release's folder read as it was walked, for every reader of it.

import (
	"errors"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldTree is a tree that holds what is read of the release at root to sum,
// the digest each of its files had: a file that changed, one that is gone and
// one that was put there are each refused before their bytes are answered. A
// .git, which no fingerprint covers, is left out of a listing's comparison.
// Another root is read as it is.
type heldTree struct {
	port.Tree
	root model.Root
	sum  map[string]string
	// refused is the first refusal, kept because a reader may answer a failed
	// read with a finding of its own.
	refused *release.Refused
}

func (h *heldTree) refuse(cause release.Cause, msg string) error {
	r := &release.Refused{Cause: cause, Msg: msg}
	if h.refused == nil {
		h.refused = r
	}
	return r
}

func (h *heldTree) gone(at string) error {
	r := goneSince(at)
	return h.refuse(r.Cause, r.Msg)
}

func (h *heldTree) added(at string) error {
	r := putIn(at)
	return h.refuse(r.Cause, r.Msg)
}

// goneSince refuses the file at of a held release that is there no longer.
func goneSince(at string) *release.Refused {
	return &release.Refused{Cause: release.FileMissing, Msg: at + " is gone since the release was held to its fingerprint, and the release is not read"}
}

// putIn refuses the file at, which the held release did not have.
func putIn(at string) *release.Refused {
	return &release.Refused{Cause: release.FileChanged, Msg: at + " was put in the release after it was held to its fingerprint, and it is not read"}
}

func (h *heldTree) judge(at string, data []byte, err error) ([]byte, error) {
	want, walked := h.sum[at]
	switch {
	case errors.Is(err, fs.ErrNotExist) && (walked || h.walkedBelow(at)):
		return nil, h.gone(at)
	case err != nil && !walked && !errors.Is(err, fs.ErrNotExist):
		// the read found something all the same: whether a file is there is
		// asked by a read of no bytes, which fails on any that holds some
		if _, refused := h.Stat(h.root, at); refused != nil {
			return nil, refused
		}
		return nil, err
	case err != nil:
		return nil, err
	case !walked:
		return nil, h.added(at)
	case digest.Hex(data) != want:
		return nil, h.refuse(release.FileChanged, at+" changed after the release was held to its fingerprint, and it is not read")
	}
	return data, nil
}

func (h *heldTree) Read(root model.Root, p string) ([]byte, error) {
	data, err := h.Tree.Read(root, p)
	if root != h.root {
		return data, err
	}
	return h.judge(p, data, err)
}

func (h *heldTree) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	data, err := h.Tree.ReadWithin(root, p, limit, names)
	if root != h.root {
		return data, err
	}
	return h.judge(p, data, err)
}

func (h *heldTree) Stat(root model.Root, p string) (model.Entry, error) {
	e, err := h.Tree.Stat(root, p)
	if root != h.root {
		return e, err
	}
	_, walked := h.sum[p]
	switch {
	case walked && errors.Is(err, fs.ErrNotExist):
		return model.Entry{}, h.gone(p)
	case !walked && err == nil && !e.Dir:
		return model.Entry{}, h.added(p)
	case errors.Is(err, fs.ErrNotExist) && h.walkedBelow(p):
		return model.Entry{}, h.gone(p)
	}
	return e, err
}

// walkedBelow is whether the walk had a file below the folder dir: the sum
// names files alone, so a folder is known by them.
func (h *heldTree) walkedBelow(dir string) bool {
	for at := range h.sum {
		if strings.HasPrefix(at, dir+"/") {
			return true
		}
	}
	return false
}

// List refuses a listing of the release that is not the walk's: the store
// takes a table with no file as an empty one, so a file that is gone is looked
// for too.
func (h *heldTree) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	entries, err := h.Tree.List(root, dir, scope)
	if root != h.root || scope != model.Every || err != nil && !errors.Is(err, fs.ErrNotExist) {
		return entries, err
	}
	out := func(at string) bool { return at == ".git" || strings.HasPrefix(at, ".git/") }
	listed := map[string]bool{}
	for _, e := range entries {
		if e.Dir || out(e.Path) {
			continue
		}
		if _, walked := h.sum[e.Path]; !walked {
			return nil, h.added(e.Path)
		}
		listed[e.Path] = true
	}
	var gone []string
	for at := range h.sum {
		if (dir == "" || strings.HasPrefix(at, dir+"/")) && !listed[at] && !out(at) {
			gone = append(gone, at)
		}
	}
	if len(gone) > 0 {
		return nil, h.gone(slices.Min(gone))
	}
	return entries, err
}

// heldRulebook is p with the rulebook of l read as Load walked it, for a pin
// with a version; a folder of the repository is read as before. refused is the
// run's answer once a read was refused, nil before, to be asked when the reads
// are made: a reader may have answered the failed read with words of its own.
func heldRulebook(p port.Ports, l project.Loaded) (port.Ports, func() error) {
	if l.Pin.Version == "" {
		return p, func() error { return nil }
	}
	h := &heldTree{Tree: p.Tree, root: l.Rulebook, sum: l.Sum.Files}
	p.Tree = h
	return p, func() error {
		if h.refused == nil {
			return nil
		}
		return pinned{role: "project", rulebook: l.Pin.Rulebook, version: l.Pin.Version}.unread(h.refused, "")
	}
}

// heldUncontained is heldRulebook where got holds no content of the release,
// and p itself where the release's files are read from that content.
func heldUncontained(p port.Ports, l project.Loaded, got *pinnedRelease) (port.Ports, func() error) {
	if got != nil {
		return p, func() error { return nil }
	}
	return heldRulebook(p, l)
}
