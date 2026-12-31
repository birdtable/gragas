package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// RulebookPageRows is the explorer page's rows.json for the rulebook at root
// as its working files are now, with the standing its proof grid and its chain
// give, marked unreleased. contracts reads the grid, namesFile is the list of
// names no page holds, and program is as PageRows'. It writes nothing.
func RulebookPageRows(ctx context.Context, p port.Ports, root model.Root, contracts port.Schema, namesFile, program string) ([]byte, error) {
	made, err := rulebookPage(ctx, p, root, contracts, namesFile, program)
	return made.rows, err
}

// pageMade is a page's rows.json and the files they were made from, each name
// of the list hidden. names is that list, nil for none. version says which
// release the pin names, and is empty where working files made the page.
type pageMade struct {
	rows    []byte
	files   []model.File
	names   *format.Names
	version string
	// releases are those of a pin of several, in its order; none for one.
	releases []model.PageBookRelease
}

// rulebookPage is RulebookPageRows with the rulebook's table files.
func rulebookPage(ctx context.Context, p port.Ports, root model.Root, contracts port.Schema, namesFile, program string) (pageMade, error) {
	if err := refuseOpenRun(ctx, p, root); err != nil {
		return pageMade{}, err
	}
	rep, err := LoadBookNamed(ctx, p, root, namesFile)
	if err != nil {
		return pageMade{}, err
	}
	if err := pageable(rep); err != nil {
		return pageMade{}, err
	}
	grid, err := proof.Read(p.Tree, root, rep.Dir, gridDecoder(p, contracts))
	if err != nil {
		return pageMade{}, maskErr(rep.names, fmt.Errorf("read the proof grid: %w", err))
	}
	rows, err := standingPageRows(ctx, p, pageFacts{root: root, dir: rep.Dir, names: rep.names, book: rep.Book, tables: rep.files,
		cells: grid.Cells, program: program})
	beside := make([]model.File, 0, len(rep.files))
	for _, t := range rep.files {
		beside = append(beside, model.File{Path: t.Name, Data: t.Data})
	}
	if err != nil {
		return pageMade{}, err
	}
	shown, err := shownFiles(beside, rep.names)
	return pageMade{rows: rows, files: shown, names: rep.names}, err
}

// ReleasePageRows is the page's rows.json for the held release at root, whose
// digest list is listed, each path's hex digest, and whose book is the one
// projectBook gave, as status and the docs export take it. Every part is held
// to the list as it is read: the grid as status reads it, each table, and each
// file the page's documents show. A file the list does not name refuses the
// page.
// ask gives the names list, whose every name is hidden in the rows and in an
// error, the contract's schemas and the program's version. A release with no
// proof grid has no rule proven. It writes nothing.
func ReleasePageRows(ctx context.Context, p port.Ports, root model.Root, listed map[string]string, book model.Book, ask ProjectAsk) ([]byte, error) {
	made, err := releasePage(ctx, p, root, listed, releasedBook{book: book}, ask)
	return made.rows, err
}

// releasedBook is a release's book, with the releases of its rules on trial as
// its bundle counted them; nil trials are counted by the tags at the root.
type releasedBook struct {
	book   model.Book
	trials *model.Trials
}

// releasePage is ReleasePageRows with the release's listed files.
func releasePage(ctx context.Context, p port.Ports, root model.Root, listed map[string]string, of releasedBook, ask ProjectAsk) (pageMade, error) {
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return pageMade{}, maskErr(names, err)
	}
	got := release.Fetched{Root: root}
	for _, at := range slices.Sorted(maps.Keys(listed)) {
		got.List.Files = append(got.List.Files, release.Entry{Path: at, Digest: listed[at]})
	}
	grid, _, err := releaseGrid(p.Tree, got, gridDecoder(p, ask.Releases.Contracts))
	if err != nil {
		return pageMade{}, maskErr(names, err)
	}
	var tables []model.StoreFile
	load := storeLoad(p)
	keep := func(ctx context.Context, files []model.StoreFile) (port.Rulebook, error) {
		tables = files
		return load(ctx, files)
	}
	// each table is held, as it is read, to the digest the list gives it
	held := &heldTree{Tree: p.Tree, root: got.Root, sum: listed}
	_, err = format.LoadTables(ctx, held, got.Root, "", format.TableStore{Load: keep, OfRelease: standingTables(), Value: jsonValue}, contract.MaxDocument)
	if err == nil && held.refused != nil {
		// the load answered the refused read with a finding, which is not read here
		err = held.refused
	}
	if err != nil {
		return pageMade{}, maskErr(names, fmt.Errorf("%w: read the release's tables: %w", ErrNotReady, err))
	}
	facts := pageFacts{root: root, names: names, book: of.book, tables: tables,
		cells: grid.Cells, program: ask.Engine, released: true, trials: of.trials}
	for _, e := range got.List.Files {
		data, err := listedFile(p.Tree, got, e.Path, "the page is not made")
		if err != nil {
			return pageMade{}, maskErr(names, fmt.Errorf("%w: %w", ErrNotReady, err))
		}
		facts.files = append(facts.files, model.File{Path: e.Path, Data: data})
	}
	rows, err := standingPageRows(ctx, p, facts)
	if err != nil {
		return pageMade{}, err
	}
	shown, err := shownFiles(facts.files, names)
	return pageMade{rows: rows, files: shown, names: names}, maskErr(names, err)
}

// pageable refuses a book the page cannot be made from.
func pageable(rep BookReport) error {
	if n := len(rep.Findings); n > 0 {
		return &FindingsError{Count: n}
	}
	if !rep.tables {
		return fmt.Errorf("%w: the rulebook is not kept as tables, and the explorer reads its tables", ErrNotReady)
	}
	return nil
}

// pageFacts is what the page's rows are made from: the rulebook at root and
// the folder dir it stands in, with its names list, its book and its tables, the grid's cells, the files the
// documents are taken from, the program's version and whether it is released.
type pageFacts struct {
	root     model.Root
	dir      string
	names    *format.Names
	book     model.Book
	tables   []model.StoreFile
	cells    []model.Cell
	files    []model.File
	program  string
	released bool
	// trials are a release's, counted when it was made; nil counts them by the
	// tags at root.
	trials *model.Trials
	// chain is that of a pin of several, whose book is told already; nil
	// works it out from book.
	chain *model.Chain
	// documents and several are set for a pin of several, whose documents are
	// not read from files here.
	documents *model.PageDocuments
	several   *model.PageSeveral
}

// standingPageRows answers the page's rows of facts' tables, with what its grid
// and the chain of its book prove and block, the chain's open conflicts and the
// releases that shipped its rules on trial, each name of its list hidden. The
// chain is the presets', and it is meant: a binding in an open conflict has its
// blocked mark on the page. A held release is no git repository, so its page
// holds the releases its bundle counted, and says they were not counted where
// it holds no bundle.
func standingPageRows(ctx context.Context, p port.Ports, facts pageFacts) (out []byte, err error) {
	defer func() { err = maskErr(facts.names, err) }()
	var chain model.Chain
	if facts.chain != nil {
		chain = *facts.chain
	} else if facts.book, chain, err = presetChain(ctx, p, facts.root, facts.book); err != nil {
		return nil, err
	}
	proven, blocked := link.StandingFacts(facts.book.Rules, proof.Truths(facts.book, facts.cells), chain)
	var trials model.Trials
	if facts.trials != nil {
		trials = *facts.trials
	} else if trials, err = bookTrials(ctx, p, facts.root, facts.dir, facts.book); err != nil {
		return nil, err
	}
	if trials.Published != "" {
		trials.NotCounted = trials.Published
	}
	if facts.names != nil {
		trials.NotCounted = facts.names.Mask(trials.NotCounted)
	}
	rb, err := PageRulebook(ctx, p.Store, facts.tables, model.PageStanding{Cells: PageCells(facts.book, facts.cells), Proven: proven, Blocked: blocked, Open: chain.Conflicts, Trials: trials})
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rb.Close()) }()
	// the rows hide a login in an address with no list too
	files, err := shownFiles(facts.files, facts.names)
	if err != nil {
		return nil, err
	}
	documents := facts.documents
	if documents == nil {
		read, err := pageDocuments(files)
		if err != nil {
			return nil, err
		}
		documents = &read
	}
	return pageRows(ctx, p.Assets, maskedPage(rb, facts.names), pageDocument{Program: facts.program, Released: facts.released, Documents: *documents}, facts.several)
}
