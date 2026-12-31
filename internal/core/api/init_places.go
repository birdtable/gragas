package coreapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReadPlacesFile reads the file that names a project's places, in the pin's own
// shape, written over as many lines as its author likes.
func ReadPlacesFile(data []byte) (map[string]any, error) {
	var line bytes.Buffer
	if err := json.Compact(&line, data); err != nil {
		return nil, errors.New("is not one JSON object")
	}
	line.WriteByte('\n')
	places, err := project.ReadPlaces(line.Bytes())
	if err != nil {
		return nil, errors.New(err.Error())
	}
	return places, nil
}

// PlacesAsk is where the pinned project is and what it names.
type PlacesAsk struct {
	Start, PinFile string
	Project        ProjectAsk
	// Named is what init --places writes, nil for preset.
	Named map[string]any
	// Tag is the tag tags add writes into the pin, or with Remove takes out.
	Tag    string
	Remove bool
	// raise is the rule gragas raise takes the waiting value of, "" for none.
	raise string
	// tags are the pin's tags as tags add or remove is about to write them,
	// nil for the rest.
	tags []string
	// keep takes the weaker lines open to ask.
	keep *keeping
	// seen is given each reading a plan is made of, nil but for gragas plan.
	seen func(projectPlaces)
	// rooted is the question about files at the root, preset's.
	rooted *rootAsk
}

// PlacesProject is init --places in a project that is pinned: the change that
// writes what the project names into the pin, the files the release places as
// those names make them, and the lock. A name the release does not know, or a
// value its place does not take, is refused before a plan.
func PlacesProject(ctx context.Context, p port.Ports, ask model.ChangeAsk, at PlacesAsk) (*Change, *model.Refusal, error) {
	return projectPlacing(ctx, p, ask, at)
}

// OpenPlaces is how many places the project at start has not named of those a
// rule of its release fills from: 0 too where the release cannot be read, which
// status says why. The releases cache alone is read.
func OpenPlaces(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) int {
	l, err := loadAtLock(ctx, p, start, pinFile, ask)
	if err != nil || l.Pin.Version == "" {
		return 0
	}
	got, err := heldAtLock(ctx, p, l, ask)
	if err != nil {
		return 0
	}
	f, err := newPlaceFill(got.book(), l.Pin.Places)
	if err != nil {
		return 0
	}
	open := 0
	for id, place := range f.places {
		if len(place.Values) == 0 && len(place.Groups) == 0 && filledFrom(got.book(), l.Pin, id) {
			open++
		}
	}
	return open
}

// filledFrom is whether a binding of a rule in force, of those that apply to
// the pin's parts and kinds as status lists them, fills from the place id.
func filledFrom(book model.Book, pin model.Pin, id string) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return ruleFills(book, r, pin, id) })
}

// ruleFills is filledFrom of the one rule r.
func ruleFills(book model.Book, r model.Rule, pin model.Pin, id string) bool {
	return (r.Status == model.Active || r.Status == model.Trial) && project.Applies(r, project.DeclaredScope(book, pin.Tags)) &&
		slices.ContainsFunc(r.Bindings, func(b model.Binding) bool { return fillsFrom(b, id) })
}

// placesSection are the plan's lines on places: what is named, what is not,
// and each rule that waits for one, or waits no more. A pattern is said with
// how many of files it takes in, where there are files to count.
func placesSection(book model.Book, was, now map[string]any, files []string, say func(string) string) (model.Section, error) {
	before, err := newPlaceFill(book, was)
	if err != nil {
		// a pin whose places the release no longer knows is what the new
		// names mend
		before = &placeFill{}
	}
	after, err := newPlaceFill(book, now)
	if err != nil {
		return model.Section{}, err
	}
	_, known := examples(book.Vocabulary.Places)
	words := map[string]bool{}
	for _, d := range book.Vocabulary.Places {
		words[d.ID] = d.Shape == "words"
	}
	said := func(id string, values []string) string {
		if words[id] || files == nil {
			return strings.Join(values, ", ")
		}
		return strings.Join(withCounts(values, files), ", ")
	}
	var lines, open []string
	for _, id := range slices.Sorted(maps.Keys(after.places)) {
		switch place := after.places[id]; {
		case len(place.Values) > 0:
			lines = append(lines, id+askedBy(book, id)+": "+said(id, place.Values))
		case len(place.Groups) > 0:
			for _, group := range slices.Sorted(maps.Keys(place.Groups)) {
				label := id + "." + group + askedBy(book, id)
				if !slices.Contains(known[id], group) {
					label += ", the project's own"
				}
				lines = append(lines, label+": "+said(id, place.Groups[group]))
			}
		default:
			open = append(open, id+askedBy(book, id))
		}
	}
	if len(open) > 0 {
		lines = append(lines, "not named: "+strings.Join(open, ", "))
	}
	lines = append(lines, waitingLines(book, before.places, after.places)...)
	for i, line := range lines {
		lines[i] = saidSentence(line, say)
	}
	return model.Section{Title: "places", Lines: lines}, nil
}

// askedBy says which rulebooks of a pin of several have a rule that fills from
// the place id, "" for one rulebook.
func askedBy(book model.Book, id string) string {
	var names []string
	for _, r := range book.Rules {
		if (r.Status != model.Active && r.Status != model.Trial) || !slices.ContainsFunc(r.Bindings, func(b model.Binding) bool { return fillsFrom(b, id) }) {
			continue
		}
		for _, name := range r.Books {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return ""
	}
	return " (asked by " + strings.Join(names, ", ") + ")"
}

// withCounts is each pattern with the number of files it takes in.
func withCounts(patterns, files []string) []string {
	out := make([]string, len(patterns))
	for i, p := range patterns {
		n := 0
		for _, file := range files {
			if takes(patterns[i:i+1], file) {
				n++
			}
		}
		noun := "files"
		if n == 1 {
			noun = "file"
		}
		out[i] = fmt.Sprintf("%s (%d %s)", p, n, noun)
	}
	return out
}

// waitingLines say of each rule with a binding that waits under now what it
// waits for, and of each that waited under was and waits no more, that it
// does.
func waitingLines(book model.Book, was, now map[string]link.Place) []string {
	var lines []string
	for _, rule := range book.Rules {
		if rule.Status != model.Active && rule.Status != model.Trial {
			continue
		}
		var waits []string
		waited := false
		for _, bd := range rule.Bindings {
			if bd.Fills == nil {
				continue
			}
			if old, err := link.Fill(bd.Options, bd.Fills, was); err == nil {
				waited = waited || len(old.Waits) > 0
			}
			if filled, err := link.Fill(bd.Options, bd.Fills, now); err == nil {
				waits = append(waits, filled.Waits...)
			}
		}
		slices.Sort(waits)
		switch {
		case len(waits) > 0:
			lines = append(lines, string(rule.ID)+" waits for "+strings.Join(slices.Compact(waits), ", "))
		case waited:
			lines = append(lines, string(rule.ID)+" waits no more")
		}
	}
	return lines
}

// plannedPin is the pin's file was with the values of pin, for a plan. A pin
// that cannot be written refuses the plan, so no file is written.
func plannedPin(file string, was []byte, pin model.Pin) ([]byte, error) {
	data, err := project.RewritePin(was, pin)
	if err != nil {
		return nil, &apply.RefusedError{Reason: file + " cannot be written: " + err.Error(), Hint: "shorten what the pin holds: its skips, its places, its tags or its publishers", Advice: true}
	}
	return data, nil
}

// naming adds to a plan of placed files the pin that names what they are made
// with, written first, and the plan's lines on the places.
func (r projectPlaces) naming(targets []model.Target, pl model.Plan, say func(string) string) ([]model.Target, model.Plan, error) {
	section, err := placesSection(r.book, r.was, r.named, r.tracked, say)
	if err != nil {
		return nil, model.Plan{}, &apply.RefusedError{Reason: saidSentence(err.Error(), say)}
	}
	pl.Sections = slices.Insert(pl.Sections, 0, section)
	after := "the places the project names"
	if _, lacks := project.FillWas(r.l.Pin.Changes, r.book.Rules); lacks {
		after += ", and was in its lines of change"
	}
	return r.writingPin(targets, pl, after)
}

// writingPin is targets with the pin written first where its bytes move, and pl
// saying after of it. gragas writes was, the release's value a line of change
// replaces, whenever it writes the pin so.
func (r projectPlaces) writingPin(targets []model.Target, pl model.Plan, after string) ([]model.Target, model.Plan, error) {
	pin := r.l.Pin
	pin.Changes, _ = project.FillWas(pin.Changes, r.book.Rules)
	data, err := plannedPin(r.l.PinPath, r.pinWas, pin)
	if err != nil {
		return nil, model.Plan{}, err
	}
	// r.inputs holds the pin first, then the lock
	if apply.DigestBytes(data) == r.inputs[0].Digest {
		return targets, pl, nil
	}
	pl.Delta.Changes = append(slices.Clone(pl.Delta.Changes), model.Change{Entity: "file:" + r.l.PinPath, Field: "content", After: after})
	return append([]model.Target{{Path: r.l.PinPath, Before: r.inputs[0].Digest, Data: data}}, targets...), pl, nil
}
