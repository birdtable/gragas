package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TypedPin is what the person typed to init that a pin with no lock is read
// against: the rulebook, the version and the content hash, each "" for none.
type TypedPin struct{ Rulebook, Version, Hash string }

// UnlockedPin is the pin of the project at root when init sets the project up
// from it: one of a release, in a project with no lock. built says the release
// was made with gragas release, so the pin stays and init makes the lock it
// lacks; otherwise the release holds no rulebook.json or its tag states no
// fingerprint (holdsSource), and init replaces the pin. It is nil for a pin that is not
// init's to touch: one beside a lock, in order or not, one that is refused, and
// one that names a folder of the repository. Beside a lock of another form it is
// a refusal, and beside one the disk does not give an error (otherLockForm). The
// release is fetched into the cache and held to the fingerprint its tag states,
// and to said.Hash, first: a tree that is not the
// one meant is a refusal (RefusalOf), and one that cannot be read is an error.
// said.Rulebook is the one the project is to follow in place of a pin that goes, ""
// for the pin's: another is refused, as that is a switch. said.Hash is the content
// hash the person gave, "" for none (holdsSource). It is the hash of the release
// of said.Version, "" for the pin's: with another version it says nothing of the pin's.
func UnlockedPin(ctx context.Context, p port.Ports, root model.Root, rs Releases, said TypedPin) (old *model.Pin, built bool, err error) {
	old, why, err := unlockedPin(ctx, p, root, rs, said)
	return old, old != nil && why == "", err
}

// unlockedPin is UnlockedPin with why the pin is one init replaces, as
// holdsSource says it, "" for a built release.
func unlockedPin(ctx context.Context, p port.Ports, root model.Root, rs Releases, said TypedPin) (old *model.Pin, why string, err error) {
	rulebook, version, typed := said.Rulebook, said.Version, said.Hash
	if _, err := p.Tree.Stat(root, projectLockPath); err == nil {
		return nil, "", otherLockForm(p, root)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, "", fmt.Errorf("%s could not be read: %w", projectLockPath, err)
	}
	data, err := p.Tree.Read(root, projectPinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("%s could not be read: %w", projectPinPath, err)
	}
	pin, ok := releasePin(p.FileNames, data)
	if !ok {
		return nil, "", nil
	}
	if version != "" && version != pin.Version {
		typed = ""
	}
	why, err = holdsSource(ctx, p, rs, pin, typed)
	if err != nil {
		return nil, "", planRefusal(err, sourceOf(pin, typed, contentHashFlag), "")
	}
	if why == "" {
		return &pin, "", nil
	}
	if rulebook != "" && rulebook != pin.Rulebook {
		return nil, "", &release.Refusal{
			Msg:  fmt.Sprintf("%s names the rulebook %s, and the command gives %s: moving to another rulebook is a switch, and init makes none", projectPinPath, pin.Rulebook, rulebook),
			Hint: "leave --rulebook out", Advice: true,
		}
	}
	return &pin, why, nil
}

// releasePin is the pin in data, and whether it is one of a release: a pin
// that is refused, which status explains, and one of a folder are not.
func releasePin(names port.FileNames, data []byte) (model.Pin, bool) {
	pin, err := project.ParsePin(names, projectPinPath, data)
	return pin, err == nil && pin.Version != ""
}

// sourceOf is the release pin names, held to hash, which field gives: "" holds
// it to the fingerprint its tag states alone.
func sourceOf(pin model.Pin, hash, field string) pinned {
	return pinned{role: "project", rulebook: pin.Rulebook, version: pin.Version, source: pin.Source, hash: hash, field: field}
}

// lockFingerprint names the lock's hash of the release in a refusal.
const lockFingerprint = projectLockPath + ": fingerprint"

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
// its tag's message included, or that cannot be read is an error.
func holdsSource(ctx context.Context, p port.Ports, rs Releases, pin model.Pin, typed string) (string, error) {
	rs.Fetch = true
	want := sourceOf(pin, typed, contentHashFlag)
	got, err := readPinned(ctx, p, rs, want)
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
	old, why, err := unlockedPin(ctx, p, root, f.Releases, TypedPin{Rulebook: f.Rulebook, Version: f.Version, Hash: f.ContentHash})
	if err != nil {
		return f, err
	}
	if old == nil {
		if !f.Moves {
			return f, nil
		}
		return f.movingParts(p, root)
	}
	if why == "" {
		return f.keeping(*old)
	}
	if old.Version == f.Version && old.Source == f.Source {
		if why == release.NoTable {
			return f, &apply.NotReadyError{
				Reason: fmt.Sprintf("release %s of %s %s, and it is the one %s names already", f.Version, f.Rulebook, why, projectPinPath),
				Hint:   "gragas init --version <a newer release>",
			}
		}
		return f, &apply.NotReadyError{
			Reason: fmt.Sprintf("release %s of %s %s, and it is the one %s names already: %s", f.Version, f.Rulebook, why, projectPinPath, release.MadeFirst),
			Hint:   "gragas init --version <a built release>, once the maintainer of " + f.Rulebook + " has made one",
		}
	}
	f.replaced, f.replacedWhy = old, why
	return f, nil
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

// PartsToMove is the pin of the set up project at root, one with a pin of a
// release and a lock, when parts names other parts than it follows.
func PartsToMove(p port.Ports, root model.Root, parts []string) (model.Pin, bool) {
	if _, err := p.Tree.Stat(root, projectLockPath); err != nil {
		return model.Pin{}, false
	}
	data, err := p.Tree.Read(root, projectPinPath)
	if err != nil {
		return model.Pin{}, false
	}
	pin, ok := releasePin(p.FileNames, data)
	return pin, ok && !sameWords(parts, pin.Parts())
}

// movingParts is the form f over the set up project at root whose parts it
// moves: the release stays the pin's, the pin is written with the new parts,
// and the lock and the placed files are made again. The lock has to hold the
// release the pin names, as an upgrade that is owed goes first. A form whose
// parts are the pin's moves nothing.
func (f ProjectInit) movingParts(p port.Ports, root model.Root) (ProjectInit, error) {
	pin, ok := PartsToMove(p, root, f.Parts)
	if !ok {
		return f, nil
	}
	lock := heldLock(p.Tree, root)
	if f.ContentHash == "" {
		f.ContentHash = lock.Fingerprint
	}
	asPinned := f
	asPinned.Parts = pin.Parts()
	other := asPinned.otherThan(pin)
	if f.ContentHash != lock.Fingerprint {
		other = append(other, contentHashFlag)
	}
	if len(other) > 0 {
		flags := strings.Join(other, ", ")
		return f, &release.Refusal{
			Msg:  fmt.Sprintf("init moves only the parts of a set up project, and the command says something else than %s with %s", projectPinPath, flags),
			Hint: "leave " + flags + " out", Advice: true,
		}
	}
	if lock.Release != pin.Rulebook || lock.Version != pin.Version {
		return f, &apply.NotReadyError{
			Reason: fmt.Sprintf("%s does not hold the release %s names, so the parts are not moved", projectLockPath, projectPinPath),
			Hint:   "gragas upgrade",
		}
	}
	f.moved = &pin
	return f, nil
}

// otherThan names the flags by which f says something else than pin does.
func (f ProjectInit) otherThan(pin model.Pin) []string {
	var other []string
	for _, a := range []struct {
		flag string
		same bool
	}{
		{"--rulebook", f.Rulebook == pin.Rulebook},
		{"--from", f.Source == pin.Source},
		{"--version", f.Version == pin.Version},
		{"--parts", sameWords(f.Parts, pin.Parts())},
		{"--kinds", sameWords(f.Kinds, pin.Kinds())},
		{"--places", f.Places == nil || samePlaces(f, pin)},
	} {
		if !a.same {
			other = append(other, a.flag)
		}
	}
	return other
}

// samePlaces reports whether the places f names are those pin holds: the two
// render as one pin.
func samePlaces(f ProjectInit, pin model.Pin) bool {
	named := pin
	named.Places = f.Places
	a, errA := project.RenderPin(named)
	b, errB := project.RenderPin(pin)
	return errA == nil && errB == nil && bytes.Equal(a, b)
}

// sameWords reports whether a and b hold the same words, in any order.
func sameWords(a, b []string) bool {
	set := func(words []string) []string { return slices.Compact(slices.Sorted(slices.Values(words))) }
	return slices.Equal(set(a), set(b))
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

// replacedLines says which pin goes, and what of it stays.
func replacedLines(old *model.Pin, say func(string) string) []string {
	source := old.Source
	if say != nil {
		source = say(source)
	}
	was := fmt.Sprintf("the pin it replaces: %s %s from %s, its parts %s", old.Rulebook, old.Version, release.Shown(source), strings.Join(old.Parts(), ", "))
	if kinds := old.Kinds(); len(kinds) > 0 {
		was += ", its kinds " + strings.Join(kinds, ", ")
	}
	lines := []string{was}
	return lines
}

// replacedReason says why the pin of version goes: why, as holdsSource says it.
func replacedReason(version, why string) string {
	if why == notMade {
		why += ", so no project is set up on it"
	}
	return "release " + version + " " + why
}
