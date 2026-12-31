package coreapi

// The rulebook a docs export reads: a project's pinned release, or a
// rulebook's own files.

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// docsSource is the rulebook an export reads, open, with the folders a
// profile is looked for in.
type docsSource struct {
	rb                port.Rulebook
	pairs             map[string][]model.RulePair
	names             *format.Names
	project, rulebook model.Root
	unreleased        bool
	record            docsHistory
	// left are the folders the pin leaves out of the check of exports.
	left []leftFolder
}

// leftFolder is one of them: its name in the pin and the root it opens as.
type leftFolder struct {
	name string
	root model.Root
}

// docsHistory is where a yes to the export is recorded: the root its write is
// locked and journalled in, the history file below it, and its entries.
type docsHistory struct {
	root model.Root
	file string
	// rulebook is a rulebook's history, where every line holds a status.
	rulebook bool
	entries  []model.HistoryEntry
}

// openDocsSource reads the rulebook of ask. One that cannot be read, or has
// findings, is ErrNotReady.
func openDocsSource(ctx context.Context, p port.Ports, ask docsAsk) (docsSource, error) {
	var none docsSource
	if ask.Pinned {
		return pinnedSource(ctx, p, ask)
	}
	if err := refuseOpenRun(ctx, p, ask.Here); err != nil {
		return none, err
	}
	rep, err := LoadBookNamed(ctx, p, ask.Here, ask.NamesFile)
	if err != nil {
		return none, docsNotReady("%w", err)
	}
	if n := len(rep.Findings); n > 0 {
		return none, docsNotReady("the rulebook has %s; gragas validate lists them", model.Plural(n, "finding"))
	}
	grid, err := proof.Read(p.Tree, ask.Here, rep.Dir, gridDecoder(p, ask.contracts))
	if err != nil {
		return none, maskErr(rep.names, docsNotReady("read the proof grid: %w", err))
	}
	src := docsSource{names: rep.names, rulebook: ask.Here, unreleased: true,
		record: docsHistory{rulebook: true, root: ask.Here, file: path.Join(rep.Dir, format.HistoryFile), entries: rep.Book.History}}
	if src.pairs, err = docsPairs(p, project.Loaded{Rulebook: ask.Here}, rep.Dir, rep.Book.Rules, rep.names); err != nil {
		return none, maskErr(rep.names, err)
	}
	src.rb, err = docsRows(ctx, p, ask.Here, rep.Book, grid, nil)
	return src, maskErr(rep.names, err)
}

func pinnedSource(ctx context.Context, p port.Ports, ask docsAsk) (docsSource, error) {
	var none docsSource
	of := ProjectAsk{Releases: ask.releases, NamesFile: ask.NamesFile, through: ask.through}
	l, err := loadLocked(ctx, p, of.readers(p), ask.NamesFile, string(ask.Here), ask.PinFile)
	if err != nil {
		return none, projectNotReady(err)
	}
	if err := refuseOpenRun(ctx, p, l.Root); err != nil {
		return none, err
	}
	rep, got, err := projectBook(ctx, p, l, of)
	if err != nil {
		return none, err
	}
	// the pages are made from the tables, which hold the texts as written
	if textsHeld(l, rep.Book) {
		return none, docsNotReady("the rulebook %s is private and %s does not say private, so no pages are made of it", l.BookName(), l.PinPath)
	}
	var grid model.ProofGrid
	if got != nil {
		grid, _, err = gridOf(p.Tree, *got, gridDecoder(p, ask.contracts))
	} else {
		grid, err = proof.Read(p.Tree, l.Rulebook, rep.Dir, gridDecoder(p, ask.contracts))
	}
	if err != nil {
		return none, maskErr(rep.names, docsNotReady("read the proof grid: %w", err))
	}
	file := path.Join(l.Folder, format.ProjectHistoryFile)
	entries, bad, err := format.ReadHistory(p.Tree, p.Schema, l.Root, path.Dir(file))
	if err != nil {
		return none, maskErr(rep.names, docsNotReady("read the history: %w", err))
	}
	if len(bad) > 0 {
		return none, docsNotReady("%s has a line that cannot be read; gragas check names it", file)
	}
	src := docsSource{names: rep.names, project: l.Root, rulebook: l.Rulebook,
		record: docsHistory{root: l.Root, file: file, entries: entries}}
	if src.pairs, err = docsPairs(p, l, rep.Dir, rep.Book.Rules, rep.names); err != nil {
		return none, maskErr(rep.names, err)
	}
	for _, e := range l.Pin.NotOurRenderings {
		// one that is not there holds no export
		if root, err := p.Tree.OpenIn(l.Root, path.Join(l.Folder, e.Folder)); err == nil {
			src.left = append(src.left, leftFolder{e.Folder, root})
		}
	}
	src.rb, err = docsRows(ctx, p, l.Rulebook, rep.Book, grid, got)
	return src, maskErr(rep.names, err)
}

// docsRows loads the tables of the rulebook under root, with the standing its
// proof grid gives. The files of a release are held to its list.
func docsRows(ctx context.Context, p port.Ports, root model.Root, book model.Book, grid model.ProofGrid, got *pinnedRelease) (port.Rulebook, error) {
	at, err := findBook(p.Tree, root)
	if got != nil && errors.Is(err, ErrOldForm) {
		return nil, docsNotReady("the pinned release holds no tables, and the pages are made from them: pin a release that holds its tables")
	}
	if err != nil {
		return nil, docsNotReady("%w", err)
	}
	proven, blocked := link.StandingFacts(book.Rules, proof.Truths(book, grid.Cells), model.Chain{})
	// the files the loader reads are kept, to be loaded again with the standing
	var read []model.StoreFile
	load := ownLoad(p)
	if got != nil {
		load = storeLoad(p)
	}
	keep := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		read = files
		return load(ctx, files)
	}
	tree := p.Tree
	var held *heldTree
	if got != nil {
		sum := map[string]string{}
		for _, e := range got.held.List.Files {
			sum[e.Path] = e.Digest
		}
		held = &heldTree{Tree: p.Tree, root: root, sum: sum}
		tree = held
	}
	store := format.TableStore{Load: keep, Value: jsonValue}
	if got != nil {
		store.OfRelease = standingTables()
	}
	_, err = format.LoadTables(ctx, tree, root, at.dir, store, contract.MaxDocument)
	if err == nil && held != nil && held.refused != nil {
		// the load answered the refused read with a finding, which is not read here
		err = held.refused
	}
	if err != nil {
		return nil, docsNotReady("read the tables: %w", err)
	}
	rb, err := PageRulebook(ctx, p.Store, read, model.PageStanding{Cells: proof.Named(book, grid.Cells), Proven: proven, Blocked: blocked})
	if err != nil {
		return nil, docsNotReady("%w", err)
	}
	return rb, nil
}

// notReadyDocs is a not-ready ending of an export that says its sentence
// alone, without the closing word before it.
type notReadyDocs struct{ said error }

func (e *notReadyDocs) Error() string { return e.said.Error() }

func (e *notReadyDocs) Unwrap() []error { return []error{ErrNotReady, e.said} }

func docsNotReady(format string, args ...any) error {
	return &notReadyDocs{said: fmt.Errorf(format, args...)}
}
