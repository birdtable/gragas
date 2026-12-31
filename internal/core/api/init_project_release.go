package coreapi

// The release init reads, and the project's own rules joined to it.

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

func lockPath() string { return projectLockPath }

// readRelease is the release the form names, read by the one path that holds a
// pinned release to its hash: fetched into the cache when the form's releases
// say so, and otherwise read from it alone. A named installed package may stand
// for the source (InitPackage.read). The hash of a move of the parts is the
// lock's, which nobody typed, and a refusal of it says so.
func readRelease(ctx context.Context, p port.Ports, f ProjectInit) (pinnedRelease, error) {
	if f.unread != nil {
		return pinnedRelease{}, f.unread
	}
	if len(f.More) > 0 {
		return readReleases(ctx, p, f)
	}
	return readOneRelease(ctx, p, f)
}

// readOneRelease is readRelease of a form that names one rulebook.
func readOneRelease(ctx context.Context, p port.Ports, f ProjectInit) (pinnedRelease, error) {
	if f.unread != nil {
		return pinnedRelease{}, f.unread
	}
	pin := pinned{role: "project", rulebook: f.Rulebook, version: f.Version, source: f.Source, hash: f.ContentHash, field: contentHashFlag, commit: f.lockCommit, engine: &f.Engine, marked: f.private(), say: f.say}
	if f.moved != nil {
		pin.field = lockFingerprint
	}
	got, err := f.Installed.read(ctx, p, f.Releases, pin, f.moved != nil)
	if name := got.book().Identity.Name; err == nil && name != f.Rulebook {
		return pinnedRelease{}, &release.Refusal{
			Msg:    fmt.Sprintf("what the source gives as release %s of %s is the rulebook %s", f.Version, f.Rulebook, name),
			Hint:   "name the rulebook the release holds with --rulebook, or ask the maintainer of " + f.Rulebook + " about release " + f.Version,
			Advice: true,
		}
	}
	return got, err
}

// releaseBook is the release's rules, with their scope and the bindings the
// release gives them, and its structure.
func releaseBook(r pinnedRelease) model.Book { return r.book() }

// ownIDsOf reads the ids and aliases of the rules in the own folder the pin at
// root names, none where it names none or the folder is not read: the run that
// builds says why.
func (f ProjectInit) ownIDsOf(p port.Ports, root model.Root) func(context.Context, model.Pin) []model.RuleID {
	return func(ctx context.Context, pin model.Pin) (ids []model.RuleID) {
		if pin.Own == "" {
			return nil
		}
		l, err := loadProject(p, "", string(root), projectPinPath)
		if err != nil || l.Own == "" {
			return nil
		}
		own, err := loadOwnBook(ctx, p, l, f.NamesFile)
		if err != nil {
			return nil
		}
		for _, r := range own.Rules {
			ids = append(append(ids, r.ID), r.Aliases...)
		}
		return ids
	}
}

// ownJoin joins the own rules of the pin init writes to a release's.
func (f ProjectInit) ownJoin(p port.Ports, root model.Root) func(context.Context, model.Pin, model.Book) (model.Book, error) {
	return func(ctx context.Context, pin model.Pin, book model.Book) (model.Book, error) {
		return withOwnRules(ctx, p, project.Loaded{Root: root, Pin: pin, PinPath: projectPinPath}, ProjectAsk{NamesFile: f.NamesFile}, book)
	}
}
