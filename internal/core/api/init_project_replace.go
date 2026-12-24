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

// UnlockedPin is the pin of the project at root when init sets the project up
// from it: one of a release, in a project with no lock. built says the release
// was made with gragas release, so the pin stays and init makes the lock it
// lacks; otherwise the pin was written by hand to a tag that holds the
// rulebook's source, and init replaces it. It is nil for a pin that is not
// init's to touch: one beside a lock, readable or not, one that is refused, and
// one that names a folder of the repository. The release is fetched into the
// cache and held to the pin's own content hash first: a tree that is not the
// one pinned is a refusal (RefusalOf), and one that cannot be read is an error.
// rulebook is the one the project is to follow in place of a pin that goes, ""
// for the pin's: another is refused, as that is a switch. typed is the content
// hash the person gave, "" for none (holdsSource).
func UnlockedPin(ctx context.Context, p port.Ports, root model.Root, rs Releases, rulebook, typed string) (old *model.Pin, built bool, err error) {
	if _, err := p.Tree.Stat(root, projectLockPath); err == nil {
		return nil, false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, fmt.Errorf("%s could not be read: %w", projectLockPath, err)
	}
	data, err := p.Tree.Read(root, projectPinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("%s could not be read: %w", projectPinPath, err)
	}
	pin, ok := releasePin(p.FileNames, data)
	if !ok {
		return nil, false, nil
	}
	source, err := holdsSource(ctx, p, rs, pin, projectPinPath, typed)
	if err != nil {
		return nil, false, planRefusal(err, sourceOf(pin, projectPinPath), "")
	}
	if !source {
		return &pin, true, nil
	}
	if rulebook != "" && rulebook != pin.Rulebook {
		return nil, false, &release.Refusal{
			Msg:  fmt.Sprintf("%s names the rulebook %s, and the command gives %s: moving to another rulebook is a switch, and init makes none", projectPinPath, pin.Rulebook, rulebook),
			Hint: "leave --rulebook out", Advice: true,
		}
	}
	return &pin, false, nil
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
// rulebook's source and no release made with gragas release: its tree has the
// pin's content hash, and holds no rulebook or has a tag that states no
// fingerprint. A release holds the source's own files, so only the tag's message
// tells the two apart (release.TagStates); a versions folder has no tag and is
// no source. typed, the pin's hash given by a person who has it from the owner,
// stands for a fingerprint the tag does not state. A release that is refused,
// its tag's message included, or that cannot be read is an error.
func holdsSource(ctx context.Context, p port.Ports, rs Releases, pin model.Pin, at, typed string) (bool, error) {
	rs.Fetch = true
	want := sourceOf(pin, at)
	got, err := readPinned(ctx, p, rs, want)
	if ref, ok := errors.AsType[*release.Refused](err); ok && ref.Cause == release.FileMissing {
		return true, nil
	}
	if err != nil || got.held.Tag.Folder {
		return false, err
	}
	stated, err := release.TagStates(got.held.Tag, pin.Rulebook, pin.Version)
	if err != nil {
		want.say = rs.Say
		return false, want.unread(err, rs.Again)
	}
	return stated == "" && typed != pin.ContentHash, nil
}

// overPin is the form f over the pin of the project at root that has no lock:
// one init replaces, or one of a built release, which it keeps; and f when there
// is none. The pinned release again, in place of a pin that goes, is not ready,
// as it is no built release.
func (f ProjectInit) overPin(ctx context.Context, p port.Ports, root model.Root) (ProjectInit, error) {
	old, built, err := UnlockedPin(ctx, p, root, f.Releases, f.Rulebook, f.ContentHash)
	if err != nil || old == nil {
		return f, err
	}
	if built {
		return f.keeping(*old)
	}
	if old.Version == f.Version && old.Source == f.Source {
		return f, &apply.NotReadyError{
			Reason: fmt.Sprintf("release %s of %s was not made with gragas release, and it is the one %s names already: %s", f.Version, f.Rulebook, projectPinPath, release.MadeFirst),
			Hint:   "gragas init --version <a built release>, once the maintainer of " + f.Rulebook + " has made one",
		}
	}
	f.replaced = old
	return f, nil
}

// keeping is the form f over pin, of a built release: the pin stays as it is,
// and only the files beside it are made. An answer that says something else than
// the pin is refused by the flag that gives it, and none of them is said, as a
// source can hold a secret.
func (f ProjectInit) keeping(pin model.Pin) (ProjectInit, error) {
	if f.ContentHash == "" {
		f.ContentHash = pin.ContentHash
	}
	var other []string
	for _, a := range []struct {
		flag string
		same bool
	}{
		{"--rulebook", f.Rulebook == pin.Rulebook},
		{"--from", f.Source == pin.Source},
		{"--version", f.Version == pin.Version},
		{contentHashFlag, f.ContentHash == pin.ContentHash},
		{"--parts", sameWords(f.Parts, pin.Parts())},
		{"--kinds", sameWords(f.Kinds, pin.Kinds())},
		{"--places", f.Places == nil || samePlaces(f, pin)},
	} {
		if !a.same {
			other = append(other, a.flag)
		}
	}
	if len(other) > 0 {
		flags := strings.Join(other, ", ")
		return f, &release.Refusal{
			Msg:  fmt.Sprintf("%s has no lock beside it, and init makes the lock of what that pin says: the command says something else with %s", projectPinPath, flags),
			Hint: "leave " + flags + " out", Advice: true,
		}
	}
	f.kept = true
	return f, nil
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
	if f.replaced != nil || f.kept {
		return false, nil
	}
	return heldAlready(inputs, targets)
}

// replacedLines says which pin goes, and why it may.
func replacedLines(old *model.Pin, say func(string) string) []string {
	source := old.Source
	if say != nil {
		source = say(source)
	}
	was := fmt.Sprintf("the pin it replaces: %s %s from %s, its parts %s", old.Rulebook, old.Version, release.Shown(source), strings.Join(old.Parts(), ", "))
	if kinds := old.Kinds(); len(kinds) > 0 {
		was += ", its kinds " + strings.Join(kinds, ", ")
	}
	lines := []string{was, fmt.Sprintf("release %s holds the rulebook's source and no bundle, so no project is set up on it", old.Version)}
	if old.KeyFingerprint != "" {
		lines = append(lines, "the key the pin names stays: "+old.KeyFingerprint)
	}
	return lines
}
