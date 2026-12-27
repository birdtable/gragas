package coreapi

// The lock of a project has a row for each plugin its release ships, and the one
// approval is of these rows. A lock that lacks one, by a hand or a bad merge, is
// refused. What the release ships is what its held copy lists, never what the
// lock says of itself, and no row is filled in from the copy.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// UnrowedLock is a run ended by a lock that has no row for some plugin of the
// release it holds. It is ErrNotReady.
type UnrowedLock struct {
	Plugins []model.PluginRef
	// Older is the version of the pinned release where it ships one of them on
	// a contract this gragas no longer reads: an earlier gragas wrote no such
	// row, and nobody changed the lock.
	Older string
}

func (e *UnrowedLock) Error() string {
	if e.Older != "" {
		return olderSaid(e.Older)
	}
	names := make([]string, 0, len(e.Plugins))
	for _, ref := range e.Plugins {
		names = append(names, plugin.Shown(ref.Name)+" "+plugin.Shown(ref.Version))
	}
	return "the lock has no row for each plugin of the release it holds, and the plugins are approved by these rows: it lacks " + strings.Join(names, ", ")
}

// Unwrap is ErrNotReady.
func (e *UnrowedLock) Unwrap() error { return ErrNotReady }

// listState is what is known of the files of a release.
type listState int

const (
	// listUnread is a list that could not be had, which is never an empty one:
	// whether a row lacks is then not known. It is the zero value.
	listUnread listState = iota
	// listNone is a release with no rulebook.json, which was not made with gragas
	// release, and a folder that pins none: no row lacks.
	listNone
	// listHad is the list of a release made with gragas release.
	listHad
)

// heldList is what the held copy of a release, the one of the content hash hash,
// lists as its files.
type heldList struct {
	hash  string
	state listState
	files []string
}

// listOf is the list of the held copy got.
func listOf(got release.Fetched) heldList {
	out := heldList{hash: got.Hash, state: listHad}
	for _, f := range got.List.Files {
		out.files = append(out.files, f.Path)
	}
	return out
}

// checkedList is the list of the release check holds the project l to, got where
// it is read from its bundle. A release read from its source files has no
// rulebook.json, so its copy is not asked for again.
func checkedList(l project.Loaded, got *pinnedRelease) heldList {
	switch {
	case got != nil:
		return listOf(got.held)
	case l.Pin.Version != "":
		return heldList{hash: l.Records.Lock.ReleaseFingerprint(), state: listNone}
	}
	return heldList{state: listNone}
}

// of is h where it is the list of the release lock holds, or of no release, and
// else one that could not be had.
func (h heldList) of(lock *model.LockRecord) heldList {
	if lock != nil && h.hash != "" && h.hash != lock.Fingerprint {
		return heldList{}
	}
	return h
}

// lockList is what lock itself lists as the files of its release.
func lockList(lock model.LockRecord) heldList {
	out := heldList{hash: lock.Fingerprint, state: listNone}
	for _, f := range lock.Files {
		out.files = append(out.files, f.Path)
		if f.Path == release.RulebookTable {
			out.state = listHad
		}
	}
	return out
}

// ships is what the copy of the release at holds of book, which has a lock,
// lists. A copy that can't be had is not ready, with its own reason, and a run
// that was ended ends as that.
func (b *PinnedBundles) ships(ctx context.Context, at pluginsAt, book heldBook) (heldList, error) {
	if err := ctx.Err(); err != nil {
		return heldList{}, err
	}
	got, err := b.copyOf(ctx, at, book)
	if err == nil {
		return listOf(got), nil
	}
	if ended := ctx.Err(); ended != nil {
		return heldList{}, ended
	}
	if ref, ok := errors.AsType[*release.Refused](err); ok && ref.NotBuilt && ref.Cause == release.FileMissing {
		return heldList{hash: book.lock.Fingerprint, state: listNone}, nil
	}
	rulebook, version := book.release()
	return heldList{}, fmt.Errorf("whether the lock has a row for each plugin of the release it holds is not known: %w", releaseNotReady(rulebook, version, err))
}

// shipsAt is what the release that lock holds ships, for a plan over the project
// at root that read lock.
func shipsAt(ctx context.Context, b port.Bundles, root model.Root, lock model.LockRecord) (heldList, error) {
	r, ok := b.(heldReader)
	if !ok {
		return heldList{state: listNone}, nil
	}
	at, err := r.at(ctx, string(root))
	if err != nil {
		return heldList{}, fmt.Errorf("the plugins of the release the project pins: %w", err)
	}
	if !at.pinned {
		return heldList{state: listNone}, nil
	}
	for _, book := range at.books {
		if book.lock != nil && book.lock.Fingerprint == lock.Fingerprint {
			return r.ships(ctx, at, book)
		}
	}
	return heldList{}, fmt.Errorf("%w: %s changed while it was read", ErrNotReady, projectLockPath)
}

// pluginFolder is the folder plugins/<tool>/<version> the release's file at is
// in, false for a file of no plugin.
func pluginFolder(at string) (string, bool) {
	steps := strings.Split(at, "/")
	if len(steps) < 4 || steps[0] != folderPlugins {
		return "", false
	}
	return path.Join(steps[:3]...), true
}

// unrowed are the plugins among the files ships lists that no row of lock names
// at that version, in the order of their folders. No file is read.
func unrowed(lock model.LockRecord, ships heldList) []model.PluginRef {
	var out []model.PluginRef
	for _, f := range ships.files {
		at, ok := pluginFolder(f)
		if !ok {
			continue
		}
		ref := model.PluginRef{Name: path.Base(path.Dir(at)), Version: path.Base(at)}
		if slices.Contains(out, ref) || slices.ContainsFunc(lock.Plugins, func(row model.LockPlugin) bool { return row.Name == ref.Name && row.Version == ref.Version }) {
			continue
		}
		out = append(out, ref)
	}
	slices.SortFunc(out, func(a, b model.PluginRef) int {
		return strings.Compare(a.Name+"/"+a.Version, b.Name+"/"+b.Version)
	})
	return out
}

// wholeLock is nil where the lock of the project the folder root is of has a row
// for each plugin of its release, and where the folder is no project of a pinned
// release; and the UnrowedLock where it lacks one. The copy of a release that own
// is the list of is not read again. One whose copy can't be had is ErrNotReady.
func wholeLock(ctx context.Context, b port.Bundles, root model.Root, own heldList) error {
	r, ok := b.(heldReader)
	if !ok {
		return nil
	}
	at, err := r.at(ctx, string(root))
	if err != nil {
		return fmt.Errorf("the plugins of the release the project pins: %w", err)
	}
	if !at.pinned {
		return nil
	}
	for _, book := range at.books {
		if book.lock == nil {
			continue
		}
		ships := own
		if own.state == listUnread || own.hash != book.lock.Fingerprint {
			if ships, err = r.ships(ctx, at, book); err != nil {
				return err
			}
		}
		if gap := gapOf(book.lock, ships); gap != nil {
			gap.Older = olderPinned(ctx, r, at, book, gap.Plugins)
			return gap
		}
	}
	return nil
}

// gapOf is the UnrowedLock of lock, whose release ships what ships lists, nil
// where it lacks no row. A release with no rulebook.json was not made with gragas
// release: none of its plugins opens, and what reads the release says so. Over a
// list that could not be had it knows of none, so its callers ask that first.
func gapOf(lock *model.LockRecord, ships heldList) *UnrowedLock {
	if lock == nil || ships.state != listHad {
		return nil
	}
	if lacks := unrowed(*lock, ships); len(lacks) > 0 {
		return &UnrowedLock{Plugins: lacks}
	}
	return nil
}

// olderPinned is the version of book's release where its held copy ships one of
// lacks on a contract older than this gragas reads, else "". It only chooses
// words, so a copy or a manifest that cannot be read says nothing.
func olderPinned(ctx context.Context, r heldReader, at pluginsAt, book heldBook, lacks []model.PluginRef) string {
	b, ok := r.(*PinnedBundles)
	if !ok {
		return ""
	}
	got, err := b.copyOf(ctx, at, book)
	if err != nil {
		return ""
	}
	for _, ref := range lacks {
		data, err := listedFile(b.from.Ports.Tree, got, path.Join(folderPlugins, ref.Name, ref.Version, pluginbundle.ManifestFile), "it is not read")
		if err != nil {
			continue
		}
		if _, err := pluginbundle.ReadManifest(ref.Name+" "+ref.Version, data); olderThanReads(err) != "" {
			_, version := book.release()
			return version
		}
	}
	return ""
}
