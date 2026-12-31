package coreapi

// A move of the parts of a set up project, and what a form says otherwise than
// a pin.

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// PartsToMove is the pin of the set up project at root, one with a pin of a
// release and a lock, when parts, kinds or others name other tags than it
// holds. Another tag than a part is then refused (movingParts).
func PartsToMove(p port.Ports, root model.Root, parts, kinds, others []string) (model.Pin, bool) {
	if _, err := p.Tree.Stat(root, projectLockPath); err != nil {
		return model.Pin{}, false
	}
	data, err := p.Tree.Read(root, projectPinPath)
	if err != nil {
		return model.Pin{}, false
	}
	pin, ok := releasePin(p.FileNames, data)
	if !ok {
		return pin, false
	}
	add, drop := otherTags(kinds, others, pin)
	return pin, len(parts) > 0 && !sameWords(parts, pin.Parts()) || len(add)+len(drop) > 0
}

// movingParts is the form f over the set up project at root whose parts it
// moves: the release stays the pin's, the pin is written with the new parts,
// and the lock and the placed files are made again. The lock has to hold the
// release the pin names, as an upgrade that is owed goes first. A form whose
// parts are the pin's moves nothing.
func (f ProjectInit) movingParts(p port.Ports, root model.Root) (ProjectInit, error) {
	pin, ok := PartsToMove(p, root, f.Parts, f.Kinds, f.Others)
	if !ok {
		return f, nil
	}
	lock := heldLock(p.Tree, root)
	if f.ContentHash == "" {
		f.ContentHash = lock.First().Fingerprint
	}
	f.More = slices.Clone(f.More)
	sameHashes := true
	for i := range f.More {
		if i+1 >= len(lock.Rulebooks) {
			break
		}
		if f.More[i].ContentHash == "" {
			f.More[i].ContentHash = lock.Rulebooks[i+1].Fingerprint
		}
		sameHashes = sameHashes && f.More[i].ContentHash == lock.Rulebooks[i+1].Fingerprint
	}
	asPinned := f
	asPinned.Parts = pin.Parts()
	other := asPinned.otherThan(pin)
	if f.ContentHash != lock.First().Fingerprint || !sameHashes {
		other = append(other, contentHashFlag)
	}
	if f.Installed.named() != "" {
		other = append(other, installedFlag)
	}
	if len(other) > 0 {
		flags := strings.Join(other, ", ")
		return f, &release.Refusal{
			Msg:  fmt.Sprintf("init moves only the parts of a set up project, and the command says something else than %s with %s", projectPinPath, flags) + tagWays(f, pin, f.line, f.say),
			Hint: leaveOutWays(other), Advice: true,
		}
	}
	if !slices.EqualFunc(lock.Rulebooks, pin.Entries(), func(r model.LockRulebook, e model.PinEntry) bool {
		return r.Release == e.Rulebook && r.Version == e.Version
	}) {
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
		{"--rulebook", sameEntries(f, pin, func(e model.PinEntry) string { return e.Rulebook })},
		{"--from", sameEntries(f, pin, func(e model.PinEntry) string { return e.Source })},
		{"--version", sameEntries(f, pin, func(e model.PinEntry) string { return e.Version })},
		{"--tags", sameWords(f.Parts, pin.Parts()) && (len(f.Kinds) == 0 || sameWords(f.Kinds, pin.Kinds())) &&
			(len(f.Others) == 0 || sameWords(f.Others, inDimensionsOf(project.ScopeFrom(pin.Tags).Tags, f.Others)))},
		{"--places", f.Places == nil || samePlaces(f, pin)},
	} {
		if !a.same {
			other = append(other, a.flag)
		}
	}
	return other
}

// sameEntries reports whether the rulebooks f names answer of as the entries of
// pin do, in the pin's order.
func sameEntries(f ProjectInit, pin model.Pin, of func(model.PinEntry) string) bool {
	var said []string
	for _, v := range f.each() {
		said = append(said, of(model.PinEntry{Rulebook: v.Rulebook, Source: v.Source, Version: v.Version}))
	}
	var held []string
	for _, e := range pin.Entries() {
		held = append(held, of(e))
	}
	return slices.Equal(said, held)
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

// inDimensionsOf is the tags of held whose dimension a tag of given is in: a
// dimension the command does not name stays as the pin has it.
func inDimensionsOf(held, given []string) []string {
	dimension := func(tag string) string { d, _, _ := strings.Cut(tag, ":"); return d }
	return slices.DeleteFunc(slices.Clone(held), func(tag string) bool {
		return !slices.ContainsFunc(given, func(g string) bool { return dimension(g) == dimension(tag) })
	})
}

// otherTags are the tags of other dimensions than the part's that kinds and
// others name and pin does not hold, and those pin holds that they leave out of
// a dimension they name. The kinds are judged alone, as the other dimensions are.
func otherTags(kinds, others []string, pin model.Pin) (add, drop []string) {
	held := project.ScopeFrom(pin.Tags).Tags
	for _, g := range []struct{ given, held []string }{
		{model.DeclaredTags(nil, kinds), model.DeclaredTags(nil, pin.Kinds())},
		{others, inDimensionsOf(held, others)},
	} {
		if len(g.given) > 0 {
			add, drop = append(add, without(g.given, g.held)...), append(drop, without(g.held, g.given)...)
		}
	}
	return add, drop
}

// tagWays names the lines that change the tags otherTags gives, "" where it
// gives none. A tag is a word of the pin or of the command, so the line maker
// quotes it; where there is no line for it, the command is named alone.
func tagWays(f ProjectInit, pin model.Pin, line LineMaker, say func(string) string) string {
	add, drop := otherTags(f.Kinds, f.Others, pin)
	var ways []string
	way := func(verb, tag string, shown bool) {
		typed := ""
		if shown {
			typed = tagsLine(line, say, verb, tag)
		}
		if typed == "" {
			typed = "gragas tags " + verb
		}
		if !slices.Contains(ways, typed) {
			ways = append(ways, typed)
		}
	}
	given := slices.Concat(model.DeclaredTags(nil, f.Kinds), f.Others)
	for _, tag := range add {
		way("add", tag, ShownTags([]string{tag}, given)[0] == tag)
	}
	for _, tag := range drop {
		way("remove", tag, true)
	}
	if len(ways) == 0 {
		return ""
	}
	return "; another tag is changed by " + strings.Join(ways, " and ")
}

// leaveOutWays is the advice of a move that says something else than the pin: to
// leave those flags out, and of --tags to name the parts alone, as they are
// what moves.
func leaveOutWays(flags []string) string {
	var rest, ways []string
	for _, f := range flags {
		if f == "--tags" {
			ways = append(ways, "name only parts with --tags")
			continue
		}
		rest = append(rest, f)
	}
	if len(rest) > 0 {
		ways = append(ways, "leave "+strings.Join(rest, ", ")+" out")
	}
	return strings.Join(ways, " and ")
}
