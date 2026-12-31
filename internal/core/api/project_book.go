package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// projectBook is the book check and status hold the project l to, with the
// names list and the notices of its read, and the held copy of the release
// when the book is its bundle's, else nil.
//
// CHOICE OF READER, made here and nowhere else: a release whose held copy has
// a rulebook.json is read from the bundle, as explain reads it (bookAtLock); a
// release with none, and a folder pin, are read from the source files
// (pinnedBook). Only a rulebook.json that does not exist leads to the source
// files: one that cannot be read, or cannot be decoded, is refused.
func projectBook(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (BookReport, *pinnedRelease, error) {
	rep, got, err := rulebookOf(ctx, p, l, ask)
	if err != nil {
		return rep, got, err
	}
	if rep.Book, rep.settledBooks, rep.staleLines, err = booksAgree(ctx, p, l, dateOf(ask.Today), rep.Book); err != nil {
		return BookReport{}, nil, maskErr(rep.names, err)
	}
	if l.Own == "" {
		return rep, got, nil
	}
	own, err := ownRulesBook(ctx, p, l, ask.NamesFile, rep.Book)
	if err != nil {
		return BookReport{}, nil, maskErr(rep.names, err)
	}
	rep.Book, rep.replaced = withOwn(rep.Book, own)
	return rep, got, nil
}

// rulebookOf is projectBook's read of the rulebook the pin names.
func rulebookOf(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (BookReport, *pinnedRelease, error) {
	var none BookReport
	released, err := holdsRelease(p.Tree, l)
	if err != nil {
		return none, nil, err
	}
	if !released {
		rep, err := pinnedBook(ctx, p, l, ask.NamesFile)
		return rep, nil, err
	}
	// A bundle holds the rules alone, so the names list the source's read
	// loads with the rulebook is read here, and hidden in what is said.
	names, notice, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return none, nil, maskErr(names, err)
	}
	got, book, err := releaseAtLock(ctx, p, l, ask)
	if err != nil {
		return none, nil, maskErr(names, err)
	}
	rep := BookReport{Book: book, names: names, say: SayBeforeCut(p.Owned, ask.NamesFile)}.saying(ask.Releases.Say)
	shown := got.whole.Shown(got.pin.marked)
	rep.unchecked, rep.texts = shown.Unchecked, shown.Texts
	uncut, err := uncutRules(p.Tree, got, book)
	if err != nil {
		return none, nil, maskErr(names, err)
	}
	maps.Copy(rep.unchecked, uncut)
	if names == nil {
		if notice == "" {
			notice = format.NamesUnlisted
		}
		rep.Notices = []model.Notice{{Entity: format.NamesNoticeFile, Msg: notice}}
	}
	return rep, &got, nil
}

// holdsRelease is whether l pins a release whose held copy has a rulebook.json,
// by the walk Load made of it where that lists one. A copy that lost it since
// that walk is no release without one: it is ErrNotReady, and nothing is read of
// it.
func holdsRelease(tree port.Tree, l project.Loaded) (bool, error) {
	if l.Pin.Version == "" {
		return false, nil
	}
	if _, walked := walkedDigest(tree, l.Rulebook, l.Sum, release.RulebookTable); walked {
		return true, nil
	}
	_, err := tree.ReadWithin(l.Rulebook, release.RulebookTable, release.MaxFile, port.AnyName)
	if _, had := l.Sum.Files[release.RulebookTable]; had && errors.Is(err, fs.ErrNotExist) {
		return false, projectNotReady(&project.CopyRefused{Path: l.PinPath,
			Msg: fmt.Sprintf("the cached release %s of %s, or its %s, went away while it was read", l.Pin.Version, l.Pin.Rulebook, release.RulebookTable)})
	}
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%w: %s of the release %s of %s: %w", ErrNotReady, release.RulebookTable, l.Pin.Version, l.Pin.Rulebook, err)
	}
	return true, nil
}

// releaseGrid is the proof grid of the held release got, and whether it holds
// one. The file is read once it has the digest the release's list gives, as
// the bundle is: one the list does not name is refused.
func releaseGrid(tree port.Tree, got release.Fetched, decode proof.Decode) (model.ProofGrid, bool, error) {
	var none model.ProofGrid
	want := ""
	for _, e := range got.List.Files {
		if e.Path == FolderProof {
			want = e.Digest
		}
	}
	data, err := tree.ReadWithin(got.Root, FolderProof, release.MaxFile, port.AnyName)
	if want == "" && errors.Is(err, fs.ErrNotExist) {
		return none, false, nil
	}
	if err != nil {
		return none, false, fmt.Errorf("%w: read %s of the release: %w", ErrNotReady, FolderProof, err)
	}
	if digest.Hex(data) != want {
		return none, false, fmt.Errorf("%w: %s of the release is not the file its list names, and it is not read", ErrNotReady, FolderProof)
	}
	grid, err := decode(data)
	if err == nil {
		err = proof.Validate(grid.Cells)
	}
	if err != nil {
		return none, false, fmt.Errorf("%w: read %s of the release: %w", ErrNotReady, FolderProof, err)
	}
	return grid, true, nil
}
