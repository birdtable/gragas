package coreapi

// A rulebook on a base as a release over it reads it: the folder holds the
// base's files under the rulebook's own.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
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
// p for a rulebook on no base, and for one whose rulebook.json is not read: the
// load says why. It also answers the checks taken from the base.
func onBase(ctx context.Context, p port.Ports, rs Releases, root model.Root) (port.Ports, takenCode, error) {
	var none takenCode
	at, err := findBook(p.Tree, root)
	if err != nil || !at.tables {
		return p, none, nil
	}
	file := path.Join(at.dir, format.RulebookFile)
	data, err := p.Tree.ReadWithin(root, file, contract.MaxDocument, port.SoleName)
	if err != nil {
		return p, none, nil
	}
	var identity struct {
		Name string      `json:"name"`
		Base *model.Base `json:"base"`
	}
	if json.Unmarshal(data, &identity) != nil || identity.Base == nil {
		return p, none, nil
	}
	// An address that is not shown is read by nothing: the load of the rulebook
	// refuses its row, and says no part of it.
	if model.SecretFault(identity.Base.Name) != "" || model.SecretFault(identity.Base.Source) != "" {
		return p, none, nil
	}
	base, err := readBase(ctx, p, rs, model.Book{Identity: model.RulebookIdentity{Base: identity.Base}})
	if err != nil {
		return p, none, err
	}
	lines, err := project.ParseBaseLines(p.FileNames, file, data)
	if err != nil {
		return p, none, fmt.Errorf("read the lines on the base: %w", err)
	}
	kept, diffs, err := project.OverBase(file, lines, base.book.Rules)
	if err != nil {
		return p, none, fmt.Errorf("apply the lines on the base: %w", err)
	}
	compose := baseCompose{at: *identity.Base, below: base.book.Identity.Bases, kept: kept, diffs: diffs}
	paths, err := format.BookFiles(p.Tree, root, at.dir)
	if err != nil {
		return p, none, fmt.Errorf("list the rulebook's files: %w", err)
	}
	own, err := bookData(p.Tree, root, at.dir, paths)
	if err != nil {
		return p, none, err
	}
	if err := ownLinesHold(own, base.book.Rules); err != nil {
		return p, none, &ParentError{Msg: err.Error()}
	}
	held, err := releaseFiles(p, base)
	if err != nil {
		return p, none, err
	}
	below, err := baseRows(p, base)
	if err != nil {
		return p, none, err
	}
	checks, table, err := takenOfBase(*identity.Base, own, held, kept, diffs)
	if err != nil {
		return p, none, err
	}
	if checks, err = checks.withCode(p, root, base); err != nil {
		return p, none, err
	}
	cells, err := holdOfBase(p, rs, base, kept, held, table)
	if err != nil {
		return p, none, err
	}
	checks.cells, checks.tested, checks.at = cells, base.book.Identity.Tested, *identity.Base
	files, err := compose.files(own, held)
	if err != nil {
		return p, none, err
	}
	checks.differ, checks.own = differenceRows(below, identity.Name, diffs), identity.Name
	if p.Tree, err = (baseLay{read: p.Tree, root: root, dir: at.dir, checks: checks, compose: compose, own: own, held: held}).tree(files, fallbacks(diffs, below, kept)); err != nil {
		return p, none, err
	}
	return p, checks, nil
}

// ownLinesHold is whether the rulebook's own lines can stand over the base's
// rules.
func ownLinesHold(own map[string][]byte, rules []model.Rule) error {
	lines, err := baseOwnLines(own)
	if err != nil {
		return err
	}
	return ownOverBase(lines, rules)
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

// tree is read with files in the folder. Where back are values to fall back
// to, it is read with them too.
func (l baseLay) tree(files map[string][]byte, back []project.BaseDifference) (port.Tree, error) {
	lay := func(files map[string][]byte) port.Tree {
		book := overlaid{Tree: l.read, root: l.root, dir: l.dir, files: files, opened: map[model.Root]bool{}}
		return overlaid{Tree: book, root: l.root, files: l.checks.laid()}
	}
	if len(back) == 0 {
		return lay(files), nil
	}
	l.compose.diffs = back
	other, err := l.compose.files(l.own, l.held)
	if err != nil {
		return nil, err
	}
	values := map[baseSetting]any{}
	for _, d := range back {
		values[baseSetting{d.Rule, d.Tool, d.Key}] = d.Is
	}
	return baseValued{Tree: lay(files), at: lay(other), values: values}, nil
}

// bookData are the files at paths, by their path in the rulebook folder dir.
func bookData(tree port.Tree, root model.Root, dir string, paths []string) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, p := range paths {
		data, err := tree.Read(root, p)
		if err != nil {
			return nil, err
		}
		rel, _ := format.Below(dir, p)
		out[rel] = data
	}
	return out, nil
}

// baseOwnLines are the ids and aliases of the rule lines in files, the
// rulebook's own. One that claims what only a release over a base writes is
// refused. A line that is none is left to the load, which says why.
func baseOwnLines(files map[string][]byte) ([]model.Rule, error) {
	var out []model.Rule
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !format.RuleFile("", name) {
			continue
		}
		for _, line := range fileLines(files[name]) {
			var r struct {
				ID      model.RuleID    `json:"id"`
				Aliases []model.RuleID  `json:"aliases"`
				From    json.RawMessage `json:"from"`
				Level   json.RawMessage `json:"level"`
			}
			if json.Unmarshal(line, &r) != nil {
				continue
			}
			if r.From != nil || r.Level != nil {
				return nil, fmt.Errorf("%s: the rule %s holds from or level, which a release over a base writes: take them off its line", name, model.Shown(string(r.ID)))
			}
			out = append(out, model.Rule{ID: r.ID, Aliases: r.Aliases})
		}
	}
	return out, nil
}

// releaseFiles are the book files of the release got, each held to the digest
// its list gives.
func releaseFiles(p port.Ports, got *pinnedRelease) (map[string][]byte, error) {
	tree := got.tree(p)
	var out map[string][]byte
	paths, err := format.ReleaseBookFiles(tree, got.held.Root, standingTables())
	if err == nil {
		out, err = bookData(tree, got.held.Root, "", paths)
	}
	if tree.refused != nil {
		return nil, tree.refused
	}
	return out, err
}

// basePairs are the proof pairs the release got holds of the rules kept of it,
// which the release over it proves them with.
func basePairs(p port.Ports, got *pinnedRelease, kept []model.Rule) (map[string][]byte, error) {
	var paths []string
	for _, e := range got.held.List.Files {
		rest, under := format.Below(proof.PairsDir, e.Path)
		if rule, _, in := strings.Cut(rest, "/"); under && in && keptName(kept, model.RuleID(rule)) {
			paths = append(paths, e.Path)
		}
	}
	tree := got.tree(p)
	out, err := bookData(tree, got.held.Root, "", paths)
	if tree.refused != nil {
		return nil, tree.refused
	}
	return out, err
}

// tree reads the files of the release got, each held to the digest its list
// gives.
func (got *pinnedRelease) tree(p port.Ports) *heldTree {
	sum := map[string]string{}
	for _, e := range got.held.List.Files {
		sum[e.Path] = e.Digest
	}
	return &heldTree{Tree: p.Tree, root: got.held.Root, sum: sum}
}
