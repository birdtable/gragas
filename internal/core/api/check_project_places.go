package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// waitingBinding is a binding left out for a place the project has not named.
type waitingBinding struct{ rule, tool, key string }

// placeFill fills the release's places with what the pin names, one tool at a
// time, and keeps what waits.
type placeFill struct {
	// chain is the book's, set before complete, and unchained why it could not
	// be had: nothing is then filled.
	chain     model.Chain
	unchained error
	book      model.Book
	places    map[string]link.Place
	waits     map[waitingBinding]bool
	// placed are the placed files of the project by tool, and onlyHeld the
	// bindings a place reaches only through them.
	placed   map[string][]string
	onlyHeld map[waitingBinding]bool
	// bare is, by tool, the release's side with no place filled, of each tool
	// whose config says which placed files it holds.
	bare map[string]releaseSide
	rows []model.NotChecked
	// read reads a config by the tool's plugin, nil where none is read.
	read audit.Entries
	// imports reads the project's module, nil where nothing does.
	imports func(string) (string, error)
}

// reads has a folder's import path said from the project's own module.
func (f *placeFill) reads(imports func(string) (string, error)) {
	f.imports, f.places = imports, link.Importing(f.places, imports)
}

// newPlaceFill holds what the pin names to the places of the book's release.
func newPlaceFill(book model.Book, pinned map[string]any) (*placeFill, error) {
	_, groups := examples(book.Vocabulary.Places)
	places, err := namedPlaces(pinned, book.Vocabulary.Places, groups)
	if err != nil {
		return nil, fmt.Errorf("the pin's places: %w", err)
	}
	return &placeFill{book: book, places: places, waits: map[waitingBinding]bool{}, onlyHeld: map[waitingBinding]bool{}, bare: map[string]releaseSide{}}, nil
}

// examples are each declared place's example by its id, and each set's group
// names as its example gives them. An example that cannot be read gives none.
func examples(declared []model.Place) (values map[string]any, groups map[string][]string) {
	values, groups = map[string]any{}, map[string][]string{}
	for _, d := range declared {
		example, err := ValueOf(d.Example)
		if err != nil {
			continue
		}
		values[d.ID] = example
		if sets, ok := example.(map[string]any); ok && d.Shape == "sets" {
			groups[d.ID] = slices.Sorted(maps.Keys(sets))
		}
	}
	return values, groups
}

// entries are the tool's entries that the bindings stands picks stand behind
// and chain does not withhold, as the release's preset picks them (gather): a
// key at a target once, an active rule's binding before a trial rule's, and
// whether any of them has a place.
func (f *placeFill) entries(chain model.Chain, stands func(model.RuleID, model.Binding) bool) (out []link.Entry, placed bool) {
	at := map[[2]string]int{}
	for _, status := range []model.Status{model.Active, model.Trial} {
		for _, rule := range f.book.Rules {
			if rule.Status != status {
				continue
			}
			for _, bd := range rule.Bindings {
				if !stands(rule.ID, bd) || chain.Withholds(bd.Ref(rule.ID)) {
					continue
				}
				placed = placed || bd.Fills != nil
				out = stood(out, at, link.Bound{Rule: rule.ID, Binding: bd})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b link.Entry) int {
		if by := strings.Compare(a.Binding.Key, b.Binding.Key); by != 0 {
			return by
		}
		return strings.Compare(string(a.Binding.Target), string(b.Binding.Target))
	})
	for i := range out {
		f.name(&out[i])
	}
	return out, placed
}

// standsFor is whether rule's binding bd is one of bs, an entry of the tool.
func standsFor(rule model.RuleID, bd model.Binding, tool string, bs []audit.Binding) bool {
	return bd.Tool == tool && bd.Rung < model.MaxRung && bd.Key != "" && slices.ContainsFunc(bs, func(b audit.Binding) bool {
		return b.Rule == string(rule) && b.Tool == tool && b.Key == bd.Key
	})
}

// releaseSide is one tool's side of the comparison that the release holds: its
// presets by name, and why each that is not compared is left.
type releaseSide struct {
	presets  map[string][]byte
	unlisted map[string]string
	// apart is filled where the release holds no one statement of an entry
	// for every folder.
	apart *apartSides
}

// complete merges the entries the places complete into the tool's release
// preset, side's presets, so that the release's side of the comparison holds them. A
// preset that cannot be completed is said in side's unlisted and not compared. A tool
// that extends ships no file to merge into: the sides of what the release holds
// apart are built from its files, and its rule file is then cut to the
// project's rules where that reads the same (narrow), and else left.
func (f *placeFill) complete(ctx context.Context, tree port.Tree, held release.Fetched, pl port.Plugin, bs []audit.Binding, side releaseSide) {
	if f == nil {
		return
	}
	m := pl.Manifest()
	entries, placed := f.entries(f.chain, func(rule model.RuleID, bd model.Binding) bool {
		return standsFor(rule, bd, m.Tool, bs) && servedAt(m.Targets, bd)
	})
	if m.Extends && f.saysHeld(m) {
		f.heldOnly(m.Tool, entries)
		// before the places complete side: a config that holds no placed file
		// is compared with the release as it is without them
		f.bare[m.Tool] = f.bareSide(ctx, tree, held, pl, side)
	} else if m.Extends {
		if placed {
			f.unheldExtending(m.Tool, entries)
		}
		if err := f.extendingSides(ctx, tree, held, pl, side); err != nil {
			f.uncompared(m, side.presets, side.unlisted, err)
		}
		f.narrow(ctx, tree, held, pl, bs, side)
		return
	}
	if f.unchained != nil {
		if placed {
			f.uncompared(m, side.presets, side.unlisted, f.unchained)
		}
		return
	}
	// A project's build takes the places of every rule of the book, also of one
	// that doesn't apply here and shares a key with one that does.
	all, done, err := f.released(f.chain, m)
	if err != nil {
		f.uncompared(m, side.presets, side.unlisted, err)
		return
	}
	f.tellOf(m.Tool, bs, done)
	if side.apart != nil {
		completed := func(es []link.Entry) (map[string][]byte, error) {
			return completedPreset(ctx, tree, held, f.book, pl, es)
		}
		if err := side.apart.build(ctx, all, side.presets, completed); err != nil {
			f.uncompared(m, side.presets, side.unlisted, err)
			return
		}
	}
	if len(done.Entries) == 0 {
		return
	}
	built, err := completedPreset(ctx, tree, held, f.book, pl, all)
	if err != nil {
		f.uncompared(m, side.presets, side.unlisted, err)
		return
	}
	maps.Copy(side.presets, built)
}

// tell says what the pin's places leave of one binding of rule.
func (f *placeFill) tell(rule model.RuleID, filled link.Filled) {
	if len(filled.Waits) > 0 {
		f.say(string(rule) + " waits for " + strings.Join(filled.Waits, ", "))
		return
	}
	for _, place := range filled.Omitted {
		f.say(place + " isn't named: " + string(rule) + " isn't checked for it")
	}
	for _, place := range filled.Everywhere {
		f.say(string(rule) + ": " + place + " isn't named: held everywhere")
	}
	for _, place := range filled.Lets {
		f.say(string(rule) + ": not held in " + strings.Join(f.places[place].Values, ", ") + ", by the pin's " + place)
	}
}

// filledFor calls each for every binding of rule that has a place, as the pin's
// places fill it.
func (f *placeFill) filledFor(rule model.Rule, each func(model.Binding, link.Filled, error)) {
	for _, bd := range rule.Bindings {
		if bd.Fills == nil {
			continue
		}
		filled, err := link.Fill(bd.Options, bd.Fills, f.places)
		each(bd, filled, err)
	}
}

// addPlaces says, of each rule the answer names, what the pin's change gives it
// and what the pin's places leave of
// it: where it is not held, where it is held everywhere, and what it waits for.
// A release that cannot be read is said, and the answer stands without them.
func (r *projectRead) addPlaces(ctx context.Context, out *model.ProjectExplained) {
	named := map[model.RuleID]bool{}
	if out.Says != nil {
		named[out.Says.Rule] = true
	}
	for _, rule := range out.Rules {
		named[rule.Rule] = true
	}
	for _, o := range out.Observations {
		for _, id := range o.Rules {
			named[id] = true
		}
	}
	if len(named) == 0 {
		return
	}
	book, err := r.book()
	if err != nil {
		out.Places = []string{"the places were not read: " + err.Error()}
		return
	}
	out.Places = placesOfRules(book, r.l.Pin.Places, named)
	mask := func(s string) string { return textSaid(r.names, s) }
	proven := claimsProven(ctx, r.p, r.l, book, r.ask, loginsThen(r.names.Mask))
	changed, err := changedLines(r.l, book, holdsFrom{date: dateOf(r.ask.Today), mask: mask, claimProofs: proven})
	if err != nil {
		out.Changes = []string{"the pin's lines of change were not read: " + err.Error()}
		return
	}
	for _, id := range slices.Sorted(maps.Keys(named)) {
		if said := changed[string(id)]; said != "" {
			out.Changes = append(out.Changes, string(id)+" "+said)
		}
	}
}

// say adds a row once. It names no tool, so it is said and ends no run: a
// project that names no place is right.
func (f *placeFill) say(msg string) {
	if !slices.ContainsFunc(f.rows, func(r model.NotChecked) bool { return r.Msg == msg }) {
		f.rows = append(f.rows, model.NotChecked{Msg: msg})
	}
}

// uncompared takes every preset of the tool out of the comparison, with why.
func (f *placeFill) uncompared(m plugin.Tool, presets map[string][]byte, unlisted map[string]string, err error) {
	why := "the release's preset of " + m.Tool + " could not be completed with the project's places, so it is not compared: " + err.Error()
	for _, name := range releaseNames(m) {
		delete(presets, name)
		unlisted[name] = why
	}
}

// completedPreset is the release's preset files as pl builds them of entries,
// as a release does: one package at the root, and no file of the project's.
func completedPreset(ctx context.Context, tree port.Tree, held release.Fetched, book model.Book, pl port.Plugin, entries []link.Entry) (map[string][]byte, error) {
	m := pl.Manifest()
	if !slices.Contains(m.Provides, plugin.OpBuild) {
		return nil, errors.New("its plugin builds nothing")
	}
	var inputs []plugin.File
	var err error
	if m.Build != nil {
		inputs, err = listedInputs(tree, held, m, "the preset of "+m.Tool+" cannot be completed")
	}
	if err != nil {
		return nil, err
	}
	req, _, err := releaseBuild(book, m.Tool, m, inputs, entries)
	if err != nil {
		return nil, err
	}
	got, err := pl.Build(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("the build failed: %w", err)
	}
	if err := judgeBuild(m, req.Packages, got); err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, f := range got.Files {
		if f.Role == plugin.RoleBuilt {
			out[f.Path] = []byte(f.Text)
		}
	}
	return out, nil
}
