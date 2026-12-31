package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// UnlockedPin is the pin of the project at root when init sets the project up
// from it: one of a release, in a project with no lock. built says the release
// was made with gragas release, so the pin stays and init makes the lock it
// lacks; otherwise the release holds no rulebook.json or its tag states no
// fingerprint (holdsSource), and init replaces the pin. It is nil for a pin that is not
// init's to touch: one beside a lock, in order or not, one that is refused, and
// one that names a folder of the repository. Beside a lock of another form it is
// a refusal, and beside one the disk does not give an error (otherLockForm). The
// release is fetched into the cache and held to the fingerprint its tag states,
// and to f.ContentHash, first: a tree that is not the
// one meant is a refusal (RefusalOf), and one that cannot be read is an error.
// f.Rulebook, "" for the pin's, is the one to follow in place of a pin that goes:
// another is refused, as that is a switch. f.ContentHash, "" for none, is of the
// release of f.Version: with another version than the pin's it says nothing of it.
// goes says of each entry of the pin whether init replaces it, and is empty
// where old is nil; f.More are the further rulebooks typed.
func UnlockedPin(ctx context.Context, p port.Ports, root model.Root, f ProjectInit) (old *model.Pin, built bool, goes []bool, err error) {
	old, why, err := unlockedPin(ctx, p, root, f)
	for _, w := range why {
		goes = append(goes, w != "")
	}
	return old, old != nil && !anyGoes(why), goes, err
}

// anyGoes says whether a release of the pin's is one init replaces.
func anyGoes(why []string) bool {
	return slices.ContainsFunc(why, func(w string) bool { return w != "" })
}

// unlockedPin is UnlockedPin with why each entry of the pin is one init
// replaces, as holdsSource says it, "" for a built release.
func unlockedPin(ctx context.Context, p port.Ports, root model.Root, f ProjectInit) (old *model.Pin, why []string, err error) {
	if _, err := p.Tree.Stat(root, projectLockPath); err == nil {
		if err := otherLockForm(p, root); err != nil {
			return nil, nil, err
		}
		return nil, nil, lockWithNoPin(p, root)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fmt.Errorf("%s could not be read: %w", projectLockPath, err)
	}
	data, err := p.Tree.Read(root, projectPinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("%s could not be read: %w", projectPinPath, err)
	}
	pin, ok := releasePin(p.FileNames, data)
	if !ok {
		return nil, nil, nil
	}
	// the command's entries stand beside the pin's in its order
	cmds := f.each()
	entries := pin.Entries()
	why = make([]string, len(entries))
	for i, e := range entries {
		var of ProjectInit
		if i < len(cmds) {
			of = cmds[i]
		}
		if why[i], err = of.judged(ctx, p, f, e); err != nil {
			return nil, nil, err
		}
	}
	if !anyGoes(why) {
		return &pin, why, nil
	}
	for i, e := range entries {
		if i < len(cmds) && cmds[i].Rulebook != "" && cmds[i].Rulebook != e.Rulebook {
			return nil, nil, &release.Refusal{
				Msg:  fmt.Sprintf("%s names the rulebook %s, and the command gives %s: moving to another rulebook is a switch, and init makes none", projectPinPath, e.Rulebook, cmds[i].Rulebook),
				Hint: "leave --rulebook out", Advice: true,
			}
		}
	}
	return &pin, why, nil
}

// judged is holdsSource of the pin's entry e, where of is the command's entry
// beside it and whole the command's form.
func (of ProjectInit) judged(ctx context.Context, p port.Ports, whole ProjectInit, e model.PinEntry) (string, error) {
	pin := model.Pin{Rulebook: e.Rulebook, Source: e.Source, Version: e.Version}
	typed := of.ContentHash
	if of.Version != "" && of.Version != e.Version {
		typed = ""
	}
	// the named package is of the release the command names, so it can stand for
	// the pin's release only where they are one
	read := readPinned
	if (of.Version == "" || of.Version == e.Version) && (of.Source == "" || of.Source == e.Source) {
		read = func(ctx context.Context, p port.Ports, rs Releases, pin pinned) (pinnedRelease, error) {
			return whole.Installed.read(ctx, p, rs, pin, false)
		}
	}
	why, err := holdsSource(ctx, p, whole.Releases, pin, typed, read)
	if err != nil {
		return "", planRefusal(err, sourceOf(pin, typed, contentHashFlag), "")
	}
	return why, nil
}

// sourceOf is the release pin names, held to hash, which field gives: "" holds
// it to the fingerprint its tag states alone.
func sourceOf(pin model.Pin, hash, field string) pinned {
	return pinned{role: "project", rulebook: pin.Rulebook, version: pin.Version, source: pin.Source, hash: hash, field: field, marked: pin.Private}
}

// pinReader reads one pinned release, as readPinned does.
type pinReader func(context.Context, port.Ports, Releases, pinned) (pinnedRelease, error)

// notMade is said of a release whose tag states no fingerprint, after its name.
const notMade = "was not made with gragas release"

// holdsSource is why the release pin names is not one a project is set up on,
// as it follows the release's name: it holds no rulebook.json
// (release.NoTable), or has a tag that states no fingerprint, so it is the
// rulebook's source (notMade). It is
// "" for a built release. A release holds the source's own files, so only the tag's message
// tells the two apart (release.TagStates); a versions folder has no tag and is
// no source. typed, the tree's hash given by a person who has it from the owner,
// stands for a fingerprint the tag does not state. A release that is refused,
// its tag's message included, or that cannot be read is an error. read reads it.
func holdsSource(ctx context.Context, p port.Ports, rs Releases, pin model.Pin, typed string, read pinReader) (string, error) {
	rs.Fetch = true
	want := sourceOf(pin, typed, contentHashFlag)
	got, err := read(ctx, p, rs, want)
	if ref, ok := errors.AsType[*release.Refused](err); ok && ref.NotBuilt && ref.Cause == release.FileMissing {
		return release.NoTable, nil
	}
	if ref, ok := errors.AsType[*release.Refused](err); ok && ref.NotBuilt && typed == "" {
		return notMade, nil
	}
	tag := got.held.Tag
	var tableErr error // a source's rows carry no digest: its silent tag is said first
	if bad, ok := errors.AsType[*release.Refused](err); ok && bad.Cause == release.CheckerBad {
		tableErr, err = err, nil
	}
	if err != nil {
		return "", err
	}
	if tag.Folder {
		return "", tableErr
	}
	if _, err := release.TagStates(tag, pin.Rulebook, pin.Version); err != nil {
		want.say = rs.Say
		return "", want.unread(err, rs.Again)
	}
	return "", tableErr
}

// overPin is the form f over the pin of the project at root that has no lock:
// one init replaces, or one of a built release, which it keeps; and f when there
// is none. The pinned release again, in place of a pin that goes, is not ready,
// as it is no built release.
func (f ProjectInit) overPin(ctx context.Context, p port.Ports, root model.Root) (ProjectInit, error) {
	old, why, err := unlockedPin(ctx, p, root, f)
	if err != nil {
		return f, err
	}
	if old == nil {
		if f.Moves {
			if f, err = f.movingParts(p, root); err != nil {
				return f, err
			}
		}
		f.wasLock = heldLock(p.Tree, root)
		f.lockCommit = heldCommit(f.wasLock, f.Rulebook, f.Version, f.ContentHash, "")
		return f, nil
	}
	if !anyGoes(why) {
		if f, err = f.keeping(*old); err != nil {
			return f, err
		}
		f.bookMoves, err = movedBooks(p, root, *old)
		return f, err
	}
	if err := f.replaces(*old, why); err != nil {
		return f, err
	}
	f.replaced, f.replacedWhy = old, why
	return f, nil
}

// replaces is nil where the form may replace old, of which why says which
// entries go: it names each rulebook of old, says of one that stays what old
// says, and moves each that goes.
func (f ProjectInit) replaces(old model.Pin, why []string) error {
	cmds, entries := f.each(), old.Entries()
	if len(cmds) < len(entries) {
		return &apply.NotReadyError{
			Reason: projectPinPath + " lists the rulebooks " + rulebookNames(entries) + ", and the command names " + f.named(),
			Hint:   "name each of them with --rulebook, --from and --version, in the pin's order", Advice: true,
		}
	}
	for i, e := range entries {
		v := cmds[i]
		if why[i] == "" {
			var other []string
			if v.Source != e.Source {
				other = append(other, "--from")
			}
			if v.Version != e.Version {
				other = append(other, "--version")
			}
			if len(other) > 0 {
				return &apply.NotReadyError{
					Reason: fmt.Sprintf("release %s of %s is built, and init keeps that entry as %s says it: the command says something else with %s", e.Version, e.Rulebook, projectPinPath, strings.Join(other, ", ")),
					Hint:   "give what " + projectPinPath + " says of " + e.Rulebook, Advice: true,
				}
			}
			continue
		}
		if e.Version != v.Version || e.Source != v.Source {
			continue
		}
		if why[i] == release.NoTable {
			return &apply.NotReadyError{
				Reason: fmt.Sprintf("release %s of %s %s, and it is the one %s names already", v.Version, v.Rulebook, why[i], projectPinPath),
				Hint:   "gragas init --version <a newer release>",
			}
		}
		return &apply.NotReadyError{
			Reason: fmt.Sprintf("release %s of %s %s, and it is the one %s names already: %s", v.Version, v.Rulebook, why[i], projectPinPath, release.MadeFirst),
			Hint:   "gragas init --version <a built release>, once the maintainer of " + v.Rulebook + " has made one",
		}
	}
	return nil
}

// keeping is the form f over pin, of a built release: the pin stays as it is,
// and only the files beside it are made. An answer that says something else than
// the pin is refused by the flag that gives it, and none of them is said, as a
// source can hold a secret.
func (f ProjectInit) keeping(pin model.Pin) (ProjectInit, error) {
	other := f.otherThan(pin)
	if len(other) > 0 {
		flags := strings.Join(other, ", ")
		return f, &release.Refusal{
			Msg:  fmt.Sprintf("%s has no lock beside it, and init makes the lock of what that pin says: the command says something else with %s", projectPinPath, flags),
			Hint: "leave " + flags + " out", Advice: true,
		}
	}
	f.kept, f.keeps = true, pin
	return f, nil
}

// held reports whether the project has every file of targets already, as
// heldAlready says it. A pin the form replaces says something else, and one it
// keeps lacks its lock, so nothing is held.
func (f ProjectInit) held(inputs []model.Input, targets []model.Target) (bool, error) {
	if f.replaced != nil || f.kept || f.moved != nil {
		return false, nil
	}
	return heldAlready(inputs, targets)
}
