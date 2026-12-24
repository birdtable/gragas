package coreapi

// The lock of a project has a row for each plugin its release ships, and the one
// approval is of these rows. A lock that lacks one is not filled from the
// release's copy by what reads it: init writes the row, or the upgrade under way
// does, and the approval is asked for after that.

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// UnrowedLock is a run ended by a lock that has no row for some plugin of the
// release it holds. It is ErrNotReady, and Next is the line that writes the rows.
type UnrowedLock struct {
	Plugins []model.PluginRef
	Next    string
	// Prose says that Next is what to do in words, and no line to type.
	Prose bool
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
// of it names, in the order of their folders. A row of the name at another
// version is no gap: what reads that plugin refuses it. No file is read.
func unrowed(lock model.LockRecord) []model.PluginRef {
	var out []model.PluginRef
	for _, f := range lock.Files {
		at, ok := pluginFolder(f.Path)
		if !ok {
			continue
		}
		ref := model.PluginRef{Name: path.Base(path.Dir(at)), Version: path.Base(at)}
		if slices.Contains(out, ref) || slices.ContainsFunc(lock.Plugins, func(row model.LockPlugin) bool { return row.Name == ref.Name }) {
			continue
		}
		out = append(out, ref)
	}
	slices.SortFunc(out, func(a, b model.PluginRef) int {
		return strings.Compare(a.Name+"/"+a.Version, b.Name+"/"+b.Version)
	})
	return out
}

// atPinned reports whether lock holds the release pin names.
func atPinned(lock model.LockRecord, pin model.Pin) bool {
	return lock.Release == pin.Rulebook && lock.ReleaseVersion() == pin.Version && lock.Fingerprint == pin.ContentHash
}

// wholeLock is nil where the lock of the project the folder root is of has a row
// for each plugin of its release, and where the folder is no project of a pinned
// release; and the UnrowedLock where it lacks one. The line is init's, which
// makes the lock of the pin. Where the pin names another release than the lock
// holds, no line leads on: init leaves such a lock alone, and an upgrade needs
// the plugins of the lock approved, which takes its rows. So the words put the
// pin back first. A release that lists no rulebook.json was not made with gragas
// release: none of its plugins opens, init writes no rows from it, and what reads
// the release says so.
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
	if gap := gapOf(at.loaded); gap != nil {
		return gap
	}
	return nil
}

// gapOf is the UnrowedLock of l, a project that pins a release, as wholeLock
// says it; nil where its lock lacks no row.
func gapOf(l project.Loaded) *UnrowedLock {
	lock := l.Records.Lock
	if lock == nil || !slices.ContainsFunc(lock.Files, func(f model.LockFile) bool { return f.Path == release.RulebookTable }) {
		return nil
	}
	lacks := unrowed(*lock)
	if len(lacks) == 0 {
		return nil
	}
	if atPinned(*lock, l.Pin) {
		return &UnrowedLock{Plugins: lacks, Next: project.InitLine}
	}
	return &UnrowedLock{Plugins: lacks, Prose: true, Next: fmt.Sprintf(
		"put %s back to the release the lock holds, %s %s with the content hash %s, and run %s; an upgrade comes after that",
		projectPinPath, plugin.Shown(lock.Release), plugin.Shown(lock.ReleaseVersion()), plugin.Shown(lock.Fingerprint), project.InitLine)}
}
