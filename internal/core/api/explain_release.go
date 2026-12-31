package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// bookAtLock is the book explain and tools read for l: a release pin's from
// its held bundle (bundleBook), a folder pin's from the folder's files, as
// pinnedBook reads it. The release copy was held before it was opened (the
// lock's fingerprint and its digests through AtLock), so its bundle is
// read as the copy has it. A bundle that cannot judge the project is
// ErrNotReady, as for a folder book (bookReady).
func bookAtLock(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.Book, error) {
	book, err := rulebookAtLock(ctx, p, l, ask)
	if err != nil {
		return book, err
	}
	book, err = project.Paired(l.PinPath, book, l.Pin.Same)
	if err != nil {
		return model.Book{}, projectNotReady(err)
	}
	if l.Own == "" {
		return book, nil
	}
	own, err := ownRulesBook(ctx, p, l, ask.NamesFile, book)
	if err != nil {
		return model.Book{}, err
	}
	book, _ = withOwn(book, own)
	return book, nil
}

// rulebookAtLock is bookAtLock's read of the rulebook the pin names.
func rulebookAtLock(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.Book, error) {
	if l.Pin.Version == "" {
		rep, err := pinnedBook(ctx, p, l, ask.NamesFile)
		return rep.Book, err
	}
	_, book, err := releaseAtLock(ctx, p, l, ask)
	return book, err
}

// releaseAtLock is the held copy of the release l pins and the book its bundle
// gives, held to the pin as bookAtLock says.
func releaseAtLock(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (pinnedRelease, model.Book, error) {
	got, err := heldAtLock(ctx, p, l, ask)
	if err != nil {
		return pinnedRelease{}, model.Book{}, err
	}
	book := got.book()
	return got, book, bundleReady(book, l)
}

// heldAtLock is the releases l holds, those of each entry of its pin joined, as
// releaseOfOne reads each.
func heldAtLock(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (pinnedRelease, error) {
	if len(l.Pin.More) == 0 {
		return releaseOfOne(ctx, p, l, ask)
	}
	var names []string
	var entries []pinnedRelease
	for i, e := range l.Pin.Entries() {
		got, err := releaseOfOne(ctx, p, l.Of(i), ask)
		if err != nil {
			return pinnedRelease{}, err
		}
		names, entries = append(names, e.Rulebook), append(entries, got)
	}
	return joinedRelease(p.Tree, names, entries)
}

// releaseOfOne is the release l holds, a release pin's of one entry, as the releases cache has
// it, with its book not read: what a run that places or compares files needs.
// One that is not there, or is not the one held, is ErrNotReady.
func releaseOfOne(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (pinnedRelease, error) {
	// The copy is read through readPinned, the one path: held to the content
	// hash of the pin AtLock gave it, and to its digest list. Nothing is
	// fetched: the cache is read, and the installed package can fill it for a
	// command that only shows (ask.further), and for check where someone vouches
	// for the release (confirming).
	rs := ask.Releases
	rs.Fetch = false
	if l.Records.Lock.ReleaseVersion() == "" {
		return pinnedRelease{}, fmt.Errorf("%w: no lock beside the pin holds a release", ErrNotReady)
	}
	pin := lockedPin(l, rs.Say)
	rd := ask.readers(p)
	if ask.further {
		rd = furtherReaders(p, rs.Say)
	}
	pin.through = foundThrough(rd, l)
	got, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return pinnedRelease{}, copyNotReady(l, err)
	}
	return got, nil
}

// lockFingerprint names the lock's hash of the release in a refusal.
const lockFingerprint = projectLockPath + ": fingerprint"

// lockedPin is the release l holds, as a pin readPinned and heldCopy take, said
// through say. It names the fetched copy alone: heldAtLock looks further for a
// command that only shows, and for check. With no lock the hash is "", which
// readPinned refuses.
func lockedPin(l project.Loaded, say func(string) string) pinned {
	return pinned{role: "release", rulebook: l.Pin.Rulebook, version: l.Pin.Version, source: l.Pin.Source, hash: l.Records.Lock.ReleaseFingerprint(), commit: lockCommit(l, l.Records.Lock),
		field: lockFingerprint, sum: l.Sum, say: say, marked: l.Pin.Private}
}

// copyNotReady is err, of reading the release l holds, as ErrNotReady.
func copyNotReady(l project.Loaded, err error) error {
	return releaseNotReady(l.Pin.Rulebook, l.Pin.Version, err)
}

// releaseNotReady is err, of reading that release of rulebook, as ErrNotReady.
func releaseNotReady(rulebook, version string, err error) error {
	if err == nil || errors.Is(err, ErrNotReady) {
		return err
	}
	return fmt.Errorf("%w: the release %s of %s: %w", ErrNotReady, version, rulebook, err)
}

// bundleReady is bookReady for a book read from a bundle: a release was
// checked when it was made, so its findings are not read again here, and the
// rest stands: it holds a rule and the parts, the kinds and the globs the pin
// and the rules name.
func bundleReady(b model.Book, l project.Loaded) error {
	if len(b.Rules) == 0 {
		return fmt.Errorf("%w: the release the pin names holds no rule", ErrNotReady)
	}
	if lacking := partsLacking(b, l.Pin.Parts()); len(lacking) > 0 {
		return fmt.Errorf("%w: %s names %s, which the release does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if lacking := kindsLacking(b, l.Pin.Kinds()); len(lacking) > 0 {
		return fmt.Errorf("%w: %s declares the kind %s, which the release's structure does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if lacking := tagsLacking(b, l.Pin.Tags); len(lacking) > 0 {
		return fmt.Errorf("%w: %s declares the tag %s, which the release does not have", ErrNotReady, l.PinPath, strings.Join(lacking, ", "))
	}
	if rule, why := globsUnread(b, project.DeclaredScope(b, l.Pin.Tags).Parts); why != nil {
		return fmt.Errorf("%w: rule %s gives a path gragas cannot read: %w", ErrNotReady, rule, why)
	}
	return nil
}
