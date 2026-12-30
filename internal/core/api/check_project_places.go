package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pathglob"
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
	rows      []model.NotChecked
}

// newPlaceFill holds what the pin names to the places of the book's release.
func newPlaceFill(book model.Book, pinned map[string]any) (*placeFill, error) {
	_, groups := examples(book.Vocabulary.Places)
	places, err := link.Named(pinned, book.Vocabulary.Places, groups)
	if err != nil {
		return nil, fmt.Errorf("the pin's places: %w", err)
	}
	return &placeFill{book: book, places: places, waits: map[waitingBinding]bool{}}, nil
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
}

// complete merges the entries the places complete into the tool's release
// preset, side's presets, so that the release's side of the comparison holds them. A
// preset that cannot be completed is said in side's unlisted and not compared. A tool
// that extends ships no file to merge into, and its presets are left.
func (f *placeFill) complete(ctx context.Context, tree port.Tree, held release.Fetched, pl port.Plugin, bs []audit.Binding, side releaseSide) {
	if f == nil {
		return
	}
	m := pl.Manifest()
	entries, placed := f.entries(f.chain, func(rule model.RuleID, bd model.Binding) bool {
		return standsFor(rule, bd, m.Tool, bs) && servedAt(m.Targets, bd)
	})
	if m.Extends {
		if placed {
			f.unheldExtending(m.Tool, entries)
		}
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

// placesSaid are the sentences on the places of the rules that apply, as
// their bindings' fills and the pin's places give them. No plugin is opened.
func placesSaid(book model.Book, pinned map[string]any, groups []model.StatusGroup) []string {
	applies := map[model.RuleID]bool{}
	for _, g := range groups {
		for _, r := range g.Rules {
			applies[r.ID] = true
		}
	}
	return placesOfRules(book, pinned, applies)
}

// placesOfRules are placesSaid's sentences for the rules of applies.
func placesOfRules(book model.Book, pinned map[string]any, applies map[model.RuleID]bool) []string {
	f, err := newPlaceFill(book, pinned)
	if err != nil {
		return []string{"the places were not filled: " + err.Error()}
	}
	for _, rule := range book.Rules {
		if !applies[rule.ID] {
			continue
		}
		f.filledFor(rule, func(_ model.Binding, filled link.Filled, err error) {
			if err != nil {
				f.say(string(rule.ID) + ": " + err.Error())
				return
			}
			f.tell(rule.ID, filled)
		})
	}
	out := make([]string, len(f.rows))
	for i, row := range f.rows {
		out[i] = row.Msg
	}
	return out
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

// addPlaces says, of each rule the answer names, what the pin's places leave of
// it: where it is not held, where it is held everywhere, and what it waits for.
// A release that cannot be read is said, and the answer stands without them.
func (r *projectRead) addPlaces(out *model.ProjectExplained) {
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
}

// say adds a row once. It names no tool, so it is said and ends no run: a
// project that names no place is right.
func (f *placeFill) say(msg string) {
	if !slices.ContainsFunc(f.rows, func(r model.NotChecked) bool { return r.Msg == msg }) {
		f.rows = append(f.rows, model.NotChecked{Msg: msg})
	}
}

func (f *placeFill) onTrial(id model.RuleID) bool {
	return slices.ContainsFunc(f.book.Rules, func(r model.Rule) bool { return r.ID == id && r.Status == model.Trial })
}

// uncompared takes every preset of the tool out of the comparison, with why.
func (f *placeFill) uncompared(m plugin.Tool, presets map[string][]byte, unlisted map[string]string, err error) {
	why := "the release's preset of " + m.Tool + " could not be completed with the project's places, so it is not compared: " + err.Error()
	for _, name := range m.Place {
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

// unmarked is one finding for each binding of an active must rule that waits
// where a project names no place, and says nothing of what shows that a project
// has what it is about. A book whose places cannot be read gives none:
// checkFills says why.
func unmarked(book model.Book) []model.Finding {
	out := unreadMarks(book)
	f, err := newPlaceFill(book, nil)
	if err != nil {
		return out
	}
	for _, rule := range book.Rules {
		if rule.Status != model.Active || rule.Strength != model.Must {
			continue
		}
		f.filledFor(rule, func(bd model.Binding, filled link.Filled, err error) {
			if err != nil || len(filled.Waits) == 0 || len(bd.ShownBy) > 0 {
				return
			}
			out = append(out, model.Finding{Entity: string(rule.ID),
				Msg: "its binding to " + bd.Tool + " " + bd.Key + " waits for " + strings.Join(filled.Waits, ", ") +
					" and has no shown_by, so nothing says which projects have that"})
		})
	}
	return out
}

// unreadMarks is one finding for each path mark of a binding that is outside
// the glob grammar: no file is ever seen by it, so the rule would wait in
// silence. It is said here and not where the mark is read, so that a release
// already out still reads.
func unreadMarks(book model.Book) []model.Finding {
	var out []model.Finding
	for _, rule := range book.Rules {
		for _, bd := range rule.Bindings {
			for _, m := range bd.ShownBy {
				if m.Path == "" {
					continue
				}
				if _, err := pathglob.Parse(m.Path); err != nil {
					out = append(out, model.Finding{Entity: string(rule.ID),
						Msg: "its binding to " + bd.Tool + " " + bd.Key + " has the shown_by path " + strconv.Quote(m.Path) + ", which no file is seen by: " + err.Error()})
				}
			}
		}
	}
	return out
}
