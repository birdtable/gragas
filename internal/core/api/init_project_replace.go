package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// SourcePin is the pin of the project at root when it is one init replaces: a
// pin written by hand to a tag that holds the rulebook's source, in a project
// with no lock. It is nil for a pin that is not init's to change: one beside a
// lock, one that is refused, one that names a folder of the repository, and
// one of a built release. The release is fetched into the cache and held to
// the pin's own content hash first: a tree that is not the one pinned is a
// refusal (RefusalOf), one that cannot be read is an error, and neither pin is
// replaced. rulebook is the one the project is to follow, "" for the pin's:
// another is refused, as that is a switch.
func SourcePin(ctx context.Context, p port.Ports, root model.Root, rs Releases, rulebook string) (*model.Pin, error) {
	if _, err := p.Tree.Stat(root, projectLockPath); err == nil {
		return nil, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s could not be read: %w", projectLockPath, err)
	}
	data, err := p.Tree.Read(root, projectPinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s could not be read: %w", projectPinPath, err)
	}
	pin, ok := releasePin(p.FileNames, data)
	if !ok {
		return nil, nil
	}
	source, err := holdsSource(ctx, p, rs, pin, projectPinPath)
	if err != nil {
		return nil, planRefusal(err, sourceOf(pin, projectPinPath), "")
	}
	if !source {
		return nil, nil
	}
	if rulebook != "" && rulebook != pin.Rulebook {
		return nil, &release.Refusal{
			Msg:  fmt.Sprintf("%s names the rulebook %s, and the command gives %s: moving to another rulebook is a switch, and init makes none", projectPinPath, pin.Rulebook, rulebook),
			Hint: "leave --rulebook out",
		}
	}
	return &pin, nil
}

// releasePin is the pin in data, and whether it is one of a release: a pin
// that is refused, which status explains, and one of a folder are not.
func releasePin(names port.FileNames, data []byte) (model.Pin, bool) {
	pin, err := project.ParsePin(names, projectPinPath, data)
	return pin, err == nil && pin.Version != ""
}

// sourceOf is what pin, in the file at, holds its release to.
func sourceOf(pin model.Pin, at string) pinned {
	return pinned{role: "project", rulebook: pin.Rulebook, version: pin.Version, source: pin.Source, hash: pin.ContentHash, field: at + ": content_hash"}
}

// holdsSource reports whether the release pin names, in the file at, is the
// rulebook's source and no built release: its tree has the pin's content hash
// and holds no bundle. A release that is refused for anything else, or that
// cannot be read, is readPinned's error.
func holdsSource(ctx context.Context, p port.Ports, rs Releases, pin model.Pin, at string) (bool, error) {
	rs.Fetch = true
	_, err := readPinned(ctx, p, rs, sourceOf(pin, at))
	if ref, ok := errors.AsType[*release.Refused](err); ok && ref.Cause == release.FileMissing {
		return true, nil
	}
	return false, err
}

// replacing is the form f over the pin of the project at root that init
// replaces, or f when it has none. The pinned release again is not ready, as
// it is no built release.
func (f ProjectInit) replacing(ctx context.Context, p port.Ports, root model.Root) (ProjectInit, error) {
	old, err := SourcePin(ctx, p, root, f.Releases, f.Rulebook)
	if err != nil || old == nil {
		return f, err
	}
	if old.Version == f.Version && old.Source == f.Source {
		return f, &apply.NotReadyError{
			Reason: fmt.Sprintf("release %s of %s holds no bundle, and it is the one %s names already: a project is set up on a built release", f.Version, f.Rulebook, projectPinPath),
			Hint:   "gragas init --version <a built release>, once the maintainer of " + f.Rulebook + " has made one",
		}
	}
	f.replaced = old
	return f, nil
}

// held reports whether the project has every file of targets already, as
// heldAlready says it. A pin the form replaces is there and says something
// else, so nothing is held.
func (f ProjectInit) held(inputs []model.Input, targets []model.Target) (bool, error) {
	if f.replaced != nil {
		return false, nil
	}
	return heldAlready(inputs, targets)
}

// replacedLines says which pin goes, and why it may.
func replacedLines(old *model.Pin) []string {
	was := fmt.Sprintf("the pin it replaces: %s %s from %s, its parts %s", old.Rulebook, old.Version, release.Shown(old.Source), strings.Join(old.Parts(), ", "))
	if kinds := old.Kinds(); len(kinds) > 0 {
		was += ", its kinds " + strings.Join(kinds, ", ")
	}
	lines := []string{was, fmt.Sprintf("release %s holds the rulebook's source and no bundle, so no project is set up on it", old.Version)}
	if old.KeyFingerprint != "" {
		lines = append(lines, "the key the pin names stays: "+old.KeyFingerprint)
	}
	return lines
}
