package coreapi

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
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
	// given are the values of the pin's change, and changed, by tool, the
	// release's preset built with each of them.
	given   givenValues
	changed map[string]*changedSides
	rows    []model.NotChecked
	// read reads a config by the tool's plugin, nil where none is read.
	read audit.Entries
	// in is the project the places are said in.
	in placedIn
}

// reads has a folder's import path said from the project's own module, and a
// folder named from the repository's root said below the project's.
func (f *placeFill) reads(in placedIn) {
	f.in, f.places = in, link.Standing(link.Importing(f.places, in.imports), in.folder)
	if in.unplaced != nil {
		f.places = link.Unplaced(f.places, in.unplaced)
	}
}

// newPlaceFill holds what the pin names to the places of the book's release.
func newPlaceFill(book model.Book, pinned map[string]any) (*placeFill, error) {
	_, groups := examples(book.Vocabulary.Places)
	places, err := namedPlaces(pinned, book.Vocabulary.Places, groups)
	if err != nil {
		return nil, fmt.Errorf("the pin's places: %w", err)
	}
	return &placeFill{book: book, places: places, waits: map[waitingBinding]bool{}, onlyHeld: map[waitingBinding]bool{}, bare: map[string]releaseSide{}, changed: map[string]*changedSides{}}, nil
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
	f.buildGiven(ctx, tree, held, pl, side)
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
	out.Levels = r.levelsSaid(ctx, book, named)
	say := func(s string) string { return textSaid(r.names, s) }
	_, done, stale, err := booksAgree(ctx, r.p, r.l, dateOf(r.ask.Today), book)
	if err != nil {
		out.Changes = []string{"what two rulebooks set two ways was not read: " + say(err.Error())}
		return
	}
	out.Changes = booksSaid(named, book.Rules, done, stale, say)
	proven := claimsProven(ctx, r.p, r.l, book, r.ask, loginsThen(r.names.Mask))
	changed, err := changedLines(withoutStale(r.l, stale), book, holdsFrom{date: dateOf(r.ask.Today), mask: say, claimProofs: proven})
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
