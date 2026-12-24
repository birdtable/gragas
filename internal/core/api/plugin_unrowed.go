package coreapi

// The lock of a project has a row for each plugin its release ships, and the one
// approval is of these rows. A lock that lacks one, by a hand or a bad merge, is
// refused: no row is filled in from the release's copy.

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// lockAnew is what to do about a lock that lacks a row, in words: init over a pin
// with no lock keeps the pin and makes the lock of the release it names.
const lockAnew = "set the project up anew: take " + projectLockPath + " away and run gragas init, which makes it from the release the pin names"

// UnrowedLock is a run ended by a lock that has no row for some plugin of the
// release it holds. It is ErrNotReady.
type UnrowedLock struct {
	Plugins []model.PluginRef
}

func (e *UnrowedLock) Error() string {
	names := make([]string, 0, len(e.Plugins))
	for _, ref := range e.Plugins {
		names = append(names, plugin.Shown(ref.Name)+" "+plugin.Shown(ref.Version))
	}
	return "the lock has no row for each plugin of the release it holds, and the plugins are approved by these rows: it lacks " + strings.Join(names, ", ")
}

// Unwrap is ErrNotReady.
func (e *UnrowedLock) Unwrap() error { return ErrNotReady }

// pluginFolder is the folder plugins/<tool>/<version> the release's file at is
// in, false for a file of no plugin.
func pluginFolder(at string) (string, bool) {
	steps := strings.Split(at, "/")
	if len(steps) < 4 || steps[0] != folderPlugins {
		return "", false
	}
	return path.Join(steps[:3]...), true
}

// unrowed are the plugins among the files lock lists of its release that no row
// of it names at that version, in the order of their folders. No file is read.
func unrowed(lock model.LockRecord) []model.PluginRef {
	var out []model.PluginRef
	for _, f := range lock.Files {
		at, ok := pluginFolder(f.Path)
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
// release; and the UnrowedLock where it lacks one.
func wholeLock(ctx context.Context, b port.Bundles, root model.Root) error {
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
		if gap := gapOf(book.lock); gap != nil {
			return gap
		}
	}
	return nil
}

// gapOf is the UnrowedLock of lock, nil where it lacks no row. A release that
// lists no rulebook.json was not made with gragas release: none of its plugins
// opens, and what reads the release says so.
func gapOf(lock *model.LockRecord) *UnrowedLock {
	if lock == nil || !slices.ContainsFunc(lock.Files, func(f model.LockFile) bool { return f.Path == release.RulebookTable }) {
		return nil
	}
	if lacks := unrowed(*lock); len(lacks) > 0 {
		return &UnrowedLock{Plugins: lacks}
	}
	return nil
}
