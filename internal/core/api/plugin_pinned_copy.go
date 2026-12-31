package coreapi

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
)

// copyOf is the cache's copy of the release at holds of book, which has a lock,
// held to that lock as every command that reads it holds it, once in a run.
func (b *PinnedBundles) copyOf(ctx context.Context, at pluginsAt, book heldBook) (release.Fetched, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := string(at.loaded.Root) + "\x00" + at.loaded.PinPath + "\x00" + book.lock.First().Fingerprint
	if got, ok := b.held[key]; ok {
		return got, nil
	}
	if b.readers == nil {
		made, err := b.from.Readers()
		if err != nil {
			return release.Fetched{}, err
		}
		b.readers = &made
	}
	p := b.from.Ports
	p.Medium, p.Remote = b.readers.Medium, b.readers.Remote
	l, err := loadAtLock(ctx, p, at.here, b.from.PinFile, ProjectAsk{NamesFile: b.from.NamesFile, Files: ProjectNames{Lock: b.from.Lock}, through: b.readers})
	if err != nil {
		return release.Fetched{}, err
	}
	// The lock read above is the one whose rows are asked for, so the copy is
	// held to its fingerprint, at the pin's own version too.
	books := b.books(l, b.from.Say)
	i := slices.IndexFunc(books, func(h heldBook) bool { return h.pin.hash == book.lock.First().Fingerprint })
	if i < 0 {
		rulebook, version := book.release()
		return release.Fetched{}, fmt.Errorf("%w: %s: the lock holds the release %s of %s at another content hash than the copy's, so no plugin of it is read", ErrNotReady, l.PinPath, version, rulebook)
	}
	pin := books[i].pin
	if own := ownRelease(l, l.Records.Lock); own.Rulebook == pin.rulebook && own.Fingerprint == pin.hash {
		pin.through = foundThrough(*b.readers, l)
	}
	got, err := heldCopy(ctx, p, Releases{Cache: b.from.Cache, Say: b.from.Say}, pin)
	if err != nil {
		return release.Fetched{}, releaseNotReady(pin.rulebook, pin.version, err)
	}
	b.held[key] = got
	return got, nil
}
