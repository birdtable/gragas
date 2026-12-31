package coreapi

// A rulebook on a base as a release over it reads it: the folder holds the
// base's files under the rulebook's own.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// overlaid is a Tree where the folder dir at root holds files, by their path in
// it, in place of or beside what is there. A root opened on that folder holds
// them too.
type overlaid struct {
	port.Tree
	root  model.Root
	dir   string
	files map[string][]byte
	// opened are the roots opened on the folder.
	opened map[model.Root]bool
}

// OpenIn opens dir of root, and remembers a root opened on the laid folder.
func (t overlaid) OpenIn(root model.Root, dir string) (model.Root, error) {
	out, err := t.Tree.OpenIn(root, dir)
	if err == nil && root == t.root && t.opened != nil && path.Join(".", dir) == path.Join(".", t.dir) {
		t.opened[out] = true
	}
	return out, err
}

// as is t as root sees it, where root holds the laid files.
func (t overlaid) as(root model.Root) (overlaid, bool) {
	if root == t.root {
		return t, true
	}
	ok := t.opened[root]
	t.root, t.dir = root, ""
	return t, ok
}

func (t overlaid) file(root model.Root, p string) ([]byte, bool) {
	t, here := t.as(root)
	rel, ok := format.Below(t.dir, p)
	if !ok || !here {
		return nil, false
	}
	data, ok := t.files[rel]
	return data, ok
}

func (t overlaid) Read(root model.Root, p string) ([]byte, error) {
	if data, ok := t.file(root, p); ok {
		return slices.Clone(data), nil
	}
	return t.Tree.Read(root, p)
}

func (t overlaid) ReadWithin(root model.Root, p string, most int64, names port.Names) ([]byte, error) {
	if data, ok := t.file(root, p); ok {
		if int64(len(data)) > most {
			return nil, fmt.Errorf("read %s: with its base it is over the %d bytes allowed: %w", p, most, pluginbundle.ErrOverBound)
		}
		return slices.Clone(data), nil
	}
	return t.Tree.ReadWithin(root, p, most, names)
}

func (t overlaid) Stat(root model.Root, p string) (model.Entry, error) {
	if data, ok := t.file(root, p); ok {
		return model.Entry{Path: p, Size: int64(len(data))}, nil
	}
	return t.Tree.Stat(root, p)
}

// List is the listing of dir with each file laid over it, and the folders that
// hold them.
func (t overlaid) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	out, err := t.Tree.List(root, dir, scope)
	t, here := t.as(root)
	if !here || err != nil && !errors.Is(err, fs.ErrNotExist) {
		return out, err
	}
	at := map[string]model.Entry{}
	for _, e := range out {
		at[e.Path] = e
	}
	laid := false
	for rel, data := range t.files {
		p := path.Join(t.dir, rel)
		if dir != "" && !strings.HasPrefix(p, dir+"/") {
			continue
		}
		laid = true
		at[p] = model.Entry{Path: p, Size: int64(len(data))}
		for up := path.Dir(p); up != "." && up != dir; up = path.Dir(up) {
			at[up] = model.Entry{Path: up, Dir: true}
		}
	}
	if !laid {
		return out, err
	}
	out = out[:0:0]
	for _, p := range slices.Sorted(maps.Keys(at)) {
		out = append(out, at[p])
	}
	return out, nil
}

// onBase are p where the rulebook at root names a base: its folder then holds
// the base's files under its own, as a release over the base holds them. It is
// p for a rulebook on no base, and for one whose rulebook.json is no JSON
// object: the load says why. It also answers the checks taken from the base. A
// rulebook that goes round what its base locks or asks for is refused.
func onBase(ctx context.Context, p port.Ports, rs Releases, root model.Root) (port.Ports, takenCode, error) {
	over, taken, broke, err := overBase(ctx, p, rs, root)
	if refused := refusedBroken(broke); refused != nil {
		err = refused
	}
	if err != nil {
		return p, takenCode{}, err
	}
	return over, taken, nil
}

// overBase is onBase with what goes round the base said and not refused.
func overBase(ctx context.Context, p port.Ports, rs Releases, root model.Root) (port.Ports, takenCode, []model.Finding, error) {
	var none takenCode
	var broke []model.Finding
	at, err := findBook(p.Tree, root)
	if err != nil || !at.tables {
		return p, none, nil, nil
	}
	on, err := linesOnBase(ctx, p, rs, root, at.dir)
	if on == nil || err != nil {
		return p, none, broke, err
	}
	identity, base, kept, diffs := on.named, on.base, on.kept, on.diffs
	layer := project.LayerOf(*identity, base.whole.Unshown())
	compose := baseCompose{at: layer, below: base.whole.Unshown().Identity.Bases, kept: kept, diffs: diffs}
	paths, err := format.BookFiles(p.Tree, root, at.dir)
	if err != nil {
		return p, none, nil, fmt.Errorf("list the rulebook's files: %w", err)
	}
	own, err := bookData(p.Tree, root, at.dir, paths)
	if err != nil {
		return p, none, broke, err
	}
	if broke, err = linesHeldToBase(ctx, on.locked(p, root)); err != nil {
		return p, none, nil, err
	}
	if err := ownLinesHold(own, identity.Name, base.whole.Unshown()); err != nil {
		return p, none, broke, &ParentError{Msg: err.Error()}
	}
	held, err := releaseFiles(p, base)
	if err != nil {
		return p, none, broke, err
	}
	below, err := baseRows(p, base)
	if err != nil {
		return p, none, broke, err
	}
	checks, table, err := takenOfBase(*identity, own, held, kept, diffs)
	if err != nil {
		return p, none, broke, err
	}
	if checks, err = checks.withCode(p, root, base); err != nil {
		return p, none, broke, err
	}
	cells, err := holdOfBase(p, rs, base, kept, held, table)
	if err != nil {
		return p, none, broke, err
	}
	checks.cells, checks.tested, checks.at = cells, base.whole.Unshown().Identity.Tested, *identity
	checks.under = base.whole.Unshown()
	checks.privateBase = base.whole.Unshown().Identity.Private
	files, err := compose.files(own, held)
	if err != nil {
		return p, none, broke, err
	}
	checks.differ, checks.own = differenceRows(below, on.own, diffs), on.own
	if p.Tree, err = (baseLay{read: p.Tree, root: root, dir: at.dir, checks: checks, compose: compose, own: own, held: held}).tree(files, fallbacks(diffs, below, kept)); err != nil {
		return p, none, broke, err
	}
	return p, checks, broke, nil
}

// ownLinesHold is whether the rulebook's own lines can stand over the rules of
// the base called name, whose release holds book.
func ownLinesHold(own map[string][]byte, name string, book model.Book) error {
	lines, err := baseOwnLines(own)
	if err != nil {
		return err
	}
	return overLayers(lines, name, book)
}

// takenOfBase are the checks taken from the base's table with the rulebook's
// own, and the table they make.
func takenOfBase(at model.Base, own, held map[string][]byte, kept []model.Rule, diffs []project.BaseDifference) (takenCode, []byte, error) {
	checks, table, err := takenChecks(at.Name, own[release.CheckerTable], held[release.CheckerTable], boundChecks(kept, own))
	if err == nil {
		err = checks.unnamed(at)
	}
	if err == nil {
		err = checks.untouched(kept, diffs, boundChecks(nil, own))
	}
	if err != nil {
		return takenCode{}, nil, &ParentError{Msg: err.Error()}
	}
	return checks, table, nil
}

// holdOfBase puts into held the base's pairs and the checker table, and
// answers the cells of the base's grid.
func holdOfBase(p port.Ports, rs Releases, base *pinnedRelease, kept []model.Rule, held map[string][]byte, table []byte) ([]model.Cell, error) {
	grid, _, err := releaseGrid(p.Tree, base.held, gridDecoder(p, rs.Contracts))
	if err != nil {
		return nil, err
	}
	pairs, err := basePairs(p, base, kept)
	if err != nil {
		return nil, err
	}
	maps.Copy(held, pairs)
	delete(held, release.CheckerTable)
	if len(table) > 0 {
		held[release.CheckerTable] = table
	}
	return grid.Cells, nil
}

// baseLay is what the files of a rulebook on its base are laid over: the
// folder dir at root of read, with the taken checks beside it, and own over
// held, which compose combines.
type baseLay struct {
	read      port.Tree
	root      model.Root
	dir       string
	checks    takenCode
	compose   baseCompose
	own, held map[string][]byte
}
