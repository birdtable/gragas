package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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
func UnlockedPin(ctx context.Context, p port.Ports, root model.Root, f ProjectInit) (old *model.Pin, built bool, err error) {
	old, why, err := unlockedPin(ctx, p, root, f)
	return old, old != nil && why == "", err
}

// unlockedPin is UnlockedPin with why the pin is one init replaces, as
// holdsSource says it, "" for a built release.
func unlockedPin(ctx context.Context, p port.Ports, root model.Root, f ProjectInit) (old *model.Pin, why string, err error) {
	rs, rulebook, version, typed := f.Releases, f.Rulebook, f.Version, f.ContentHash
	if _, err := p.Tree.Stat(root, projectLockPath); err == nil {
		if err := otherLockForm(p, root); err != nil {
			return nil, "", err
		}
		return nil, "", lockWithNoPin(p, root)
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
	// the named package is of the release the command names, so it can stand for
	// the pin's release only where they are one
	read := readPinned
	if (version == "" || version == pin.Version) && (f.Source == "" || f.Source == pin.Source) {
		read = func(ctx context.Context, p port.Ports, rs Releases, pin pinned) (pinnedRelease, error) {
			return f.Installed.read(ctx, p, rs, pin, false)
		}
	}
	why, err = holdsSource(ctx, p, rs, pin, typed, read)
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

// sourceOf is the release pin names, held to hash, which field gives: "" holds
// it to the fingerprint its tag states alone.
func sourceOf(pin model.Pin, hash, field string) pinned {
	return pinned{role: "project", rulebook: pin.Rulebook, version: pin.Version, source: pin.Source, hash: hash, field: field}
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
		f.lockCommit = heldCommit(heldLock(p.Tree, root), f.Rulebook, f.Version, f.ContentHash, "")
		return f, nil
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

// droppedTitle says of the lines it heads that the new pin lacks them. They are
// not carried over, since the new release may not have the rules they name.
const droppedTitle = "The lines of the old pin that go: who still wants one writes it into the new pin"

// mostDropped is how many of those lines are named.
const mostDropped = 20

// droppedLines names the change, level, skip and take lines of a replaced pin, each by
// its word and what it names; init writes no such line. Nil for a pin with none.
func droppedLines(old *model.Pin, say func(string) string) []string {
	var lines []string
	add := func(word, names string) {
		if say != nil {
			names = say(names)
		}
		lines = append(lines, word+" "+release.Shown(names))
	}
	subject := func(name string) string { return model.SubjectDimension + ":" + name }
	for _, c := range old.Changes {
		add("change", c.Rule)
	}
	for _, l := range old.Levels {
		add("level", l.For)
	}
	for _, s := range old.Skips {
		switch {
		case s.Rule != "":
			add("skip", s.Rule)
		case s.Tag != "":
			add("skip", s.Tag)
		default:
			add("skip", subject(s.Subject))
		}
	}
	for _, t := range old.Take {
		if t.Rule != "" {
			add("take", t.Rule)
		} else {
			add("take", subject(t.Subject))
		}
	}
	if more := len(lines) - mostDropped; more > 0 {
		lines = append(lines[:mostDropped], fmt.Sprintf("and %d more", more))
	}
	return lines
}

// droppedSections is the section of a plan that names those lines, none where
// the pin has none.
func droppedSections(old *model.Pin, say func(string) string) []model.Section {
	lines := droppedLines(old, say)
	if lines == nil {
		return nil
	}
	return []model.Section{{Title: droppedTitle, Lines: droppedLines(old, nil), Shown: &model.Section{Title: droppedTitle, Lines: lines}}}
}

// droppedNamed is the dropped lines sections name, as the screen says them.
func droppedNamed(sections []model.Section) []string {
	for _, s := range sections {
		if s.Title == droppedTitle && s.Shown != nil {
			return s.Shown.Lines
		}
	}
	return nil
}

// replacedReason says why the pin of version goes: why, as holdsSource says it.
func replacedReason(version, why string) string {
	if why == notMade {
		why += ", so no project is set up on it"
	}
	return "release " + version + " " + why
}

// lockWithNoPin refuses a lock that stands where the pin is gone, naming the
// file to bring back: a pin init made anew could name another release than the
// lock's.
func lockWithNoPin(p port.Ports, root model.Root) error {
	if _, err := p.Tree.Stat(root, projectPinPath); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return &release.Refusal{
		Msg:  fmt.Sprintf("%s is there and %s is gone", projectLockPath, projectPinPath),
		Hint: "bring back " + projectPinPath + ", from the last commit that holds it", Advice: true,
	}
}
