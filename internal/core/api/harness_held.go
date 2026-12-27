package coreapi

// A harness plugin in a project that pins a release: it comes from the release
// the lock holds, as every plugin does, and is off until the project opts in.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// projectHeld is what a project that pins a release holds: its rulebooks, each at
// its release, and the harness plugins the project is opted in to. The rows of the lock
// say what the release ships, so a row alone is no opt-in: the files written are.
type projectHeld struct {
	books []heldBook
	on    []string
}

// heldReader is a reader of bundles that knows the project a folder is of. A
// folder that is no project of a pinned release has none, a nil answer.
type heldReader interface {
	projectHeld(ctx context.Context, root string) (*projectHeld, error)
	// at is where the plugins of the folder root are.
	at(ctx context.Context, root string) (pluginsAt, error)
	// ships is what the held copy of the release of book, one of at's, lists.
	ships(ctx context.Context, at pluginsAt, book heldBook) (heldList, error)
}

var _ heldReader = (*PinnedBundles)(nil)

// projectHeld is what the project at root holds.
func (b *PinnedBundles) projectHeld(ctx context.Context, root string) (*projectHeld, error) {
	at, err := b.at(ctx, root)
	if err != nil || !at.pinned {
		return nil, err
	}
	out := &projectHeld{books: at.books}
	for _, book := range at.books {
		if book.lock != nil {
			out.on = append(out.on, lockedIn(*book.lock)...)
		}
	}
	return out, nil
}

// heldOf is what the project at root holds as b knows it, nil where b knows none.
// The program's own reader, which cmd/gragas hands in, always knows it.
func heldOf(ctx context.Context, b port.Bundles, root model.Root) (*projectHeld, error) {
	r, ok := b.(heldReader)
	if !ok {
		return nil, nil
	}
	return r.projectHeld(ctx, string(root))
}

// harnessesFrom is where the harness plugins of a project are opened from.
type harnessesFrom struct {
	bundles port.Bundles
	line    LineMaker
	// to is the release an upgrade moves the project to, whose plugins bundles
	// are, and nil for the project as it stands.
	to *harnessRelease
}

// harnessRelease names a release the project does not hold yet.
type harnessRelease struct {
	rulebook, source, version, hash string
	// rows is the one digest over the plugins it ships, "" where they were not
	// counted.
	rows model.Digest
}

// missing is the answer for the harness name, which is not there to open: a
// project that pins a release gets its plugins from that release alone, and one
// that pins a folder from that folder, so neither is told to add one to itself.
func (f harnessesFrom) missing(ctx context.Context, root model.Root, name string) error {
	if f.to != nil {
		return &apply.NotReadyError{
			Reason: "release " + f.to.version + " of " + f.to.rulebook + " ships no harness plugin " + name + ", which the project is opted in to: opt out of it first, or upgrade to a release that ships it",
			Hint:   f.typed("gragas status", "gragas", "init", "--no-agents", name),
		}
	}
	held, err := heldOf(ctx, f.bundles, root)
	if err != nil {
		return unasked{fmt.Errorf("the release the project holds: %w", err)}
	}
	if held == nil {
		way, err := pluginWayAt(ctx, f.bundles, root)
		if err != nil {
			return unasked{fmt.Errorf("the rulebook the project pins: %w", err)}
		}
		if way == addedThere {
			return &apply.NotReadyError{Reason: "the rulebook this project pins holds no plugin " + name,
				Hint: "run gragas plugin add <folder> in the folder of the rulebook the project pins", Advice: true}
		}
		return &apply.NotReadyError{Reason: "no plugin " + name + " is installed in this project: install it with gragas plugin add <folder>", Hint: "gragas plugin add <folder>"}
	}
	// a plugin whose row the lock lacks is shipped, and is not said to be missing
	err = wholeLock(ctx, f.bundles, root, heldList{})
	if gap, ok := errors.AsType[*UnrowedLock](err); ok {
		if gap.Older != "" {
			return &apply.NotReadyError{Reason: gap.Error(), Hint: "gragas upgrade"}
		}
		return &apply.NotReadyError{Reason: gap.Error(), Hint: "to mend the lock, " + project.LockAnew, Advice: true}
	}
	if err != nil {
		return f.uncompared(ctx, err)
	}
	return &apply.NotReadyError{Reason: releasesSaid(held.books, func(s string) string { return s }) + " ships no harness plugin " + name + "; one that does comes by gragas upgrade", Hint: "gragas upgrade"}
}

// uncompared is err, of reading what the release the project holds ships, as not
// ready with the line that mends it, and an ended run as that.
func (f harnessesFrom) uncompared(ctx context.Context, err error) error {
	if ended := ctx.Err(); ended != nil {
		return unasked{ended}
	}
	if !errors.Is(err, ErrNotReady) {
		return unasked{err}
	}
	next := ProjectNext(err, "gragas status", func(argv []string) (string, error) { return f.typed("gragas status", argv...), nil })
	return &apply.NotReadyError{Reason: err.Error(), Hint: next, Advice: !strings.HasPrefix(next, "gragas ")}
}

// onCI is harnessOnCI for an opt-in to the project at root, held to the copy of
// the release lock holds.
func (f harnessesFrom) onCI(ctx context.Context, root model.Root, was []model.LockPlugin, lock model.LockRecord, say func(string) string) ([]model.Section, error) {
	ships, err := shipsAt(ctx, f.bundles, root, lock)
	if err != nil {
		return nil, f.uncompared(ctx, err)
	}
	return harnessOnCI(was, lock, ships, say)
}

// approve is the line that approves the harness name at version: alone for the
// release the project holds, and with the other plugins of the release for one it
// does not hold yet. The words are the lock's, the pin's or the release's, so the
// line maker quotes them.
func (f harnessesFrom) approve(name, version string) string {
	if f.to != nil {
		return f.typed("gragas plugin list", f.to.approveArgv()...)
	}
	return approveHint(f.line, name, version)
}

// typed is argv as a line to type, or other where none can be made.
func (f harnessesFrom) typed(other string, argv ...string) string {
	if f.line != nil {
		if line, err := f.line(argv); err == nil {
			return line
		}
	}
	return other
}

// UnshippedPlugin is a plugin the lock names and the release the lock holds
// does not ship: none of the lock's plugins is approved while the row stands.
type UnshippedPlugin struct {
	Ref model.PluginRef
	Err error
}

func (e *UnshippedPlugin) Error() string {
	return e.Err.Error() + ": no plugin of the lock is approved while its row stands"
}

func (e *UnshippedPlugin) Unwrap() error { return e.Err }

// isOff says that the harness name is off in the project held: the project has
// it and is not opted in to it, so nothing of it is written there. A release that
// is not pinned yet is of no project, and its harness is off. A folder that is no
// project of a pinned release has none that is.
func isOff(held *projectHeld, name string, released bool) bool {
	if held == nil {
		return released
	}
	return !slices.Contains(held.on, name)
}

// offSection says which harness plugins of shipped are off in the project whose
// lock is lock, each with the line that opts in to it, and nothing for none.
func offSection(shipped []releasedPlugin, lock model.LockRecord) []model.Section {
	var lines []string
	on := lockedIn(lock)
	for _, p := range shipped {
		if p.harness && !slices.Contains(on, p.row.Name) {
			lines = append(lines, p.row.Name+" "+p.row.Version+": gragas init --agents "+p.row.Name)
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return []model.Section{{Title: "harness plugins, off until the project opts in", Lines: lines}}
}

// shipsRow says that the release whose files ships lists ships the plugin of the
// row e. No bundle is opened.
func shipsRow(ships heldList, e model.LockPlugin) bool {
	folder := pluginbundle.FolderOf(model.PluginRef{Name: e.Name, Version: e.Version}) + "/"
	return slices.ContainsFunc(ships.files, func(f string) bool { return strings.HasPrefix(f, folder) })
}

// unshipped is err, of reading the plugin ref for an approval of all of them, as
// an UnshippedPlugin where the project held names a plugin its release has not.
func unshipped(held *projectHeld, ref model.PluginRef, err error) error {
	if held != nil && errors.Is(err, port.ErrNotInstalled) {
		return &UnshippedPlugin{Ref: ref, Err: err}
	}
	return err
}
