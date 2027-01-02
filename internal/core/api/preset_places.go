package coreapi

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// checkFills fills each binding of the rulebook once with its places' examples,
// so that a spot, a place or a group that is not there is refused at the
// release, and at validate, and not in the first project that names the place.
func checkFills(book model.Book) error {
	values, groups := examples(book.Vocabulary.Places)
	places, err := namedPlaces(values, book.Vocabulary.Places, groups)
	if err != nil {
		return fmt.Errorf("the examples of the rulebook's places: %w", err)
	}
	for _, rule := range book.Rules {
		if rule.Status != model.Active && rule.Status != model.Trial {
			continue
		}
		for _, bd := range rule.Bindings {
			filled, err := link.Fill(bd.Options, bd.Fills, places)
			if err != nil {
				return fmt.Errorf("%s %s: %w", rule.ID, bd.Key, err)
			}
			for _, name := range slices.Concat(filled.Waits, filled.Omitted, filled.Everywhere) {
				// a set that exempts holds everywhere for a group nobody named
				id, _, grouped := strings.Cut(name, ".")
				if grouped && (places[id].Own || values[id] != nil && !slices.Contains(filled.Everywhere, name)) {
					return fmt.Errorf("%s %s names %s, a group the place's example has not", rule.ID, bd.Key, name)
				}
			}
		}
	}
	return nil
}

// exampled is book as a proof presets it: each binding of a rule in force that
// has a place filled with the places' examples, so the pair meets the rule as a
// project that named them would. One that waits or omits a spot stays as it is
// written, for the release's rules to judge.
func exampled(book model.Book) (model.Book, error) {
	values, groups := examples(book.Vocabulary.Places)
	places, err := namedPlaces(values, book.Vocabulary.Places, groups)
	if err != nil {
		return book, fmt.Errorf("the examples of the rulebook's places: %w", err)
	}
	book.Rules = slices.Clone(book.Rules)
	for i, rule := range book.Rules {
		if rule.Status != model.Active && rule.Status != model.Trial {
			continue
		}
		bs := slices.Clone(rule.Bindings)
		for k, bd := range bs {
			if bd.Fills == nil {
				continue
			}
			filled, err := link.Fill(bd.Options, bd.Fills, places)
			if err != nil {
				return book, fmt.Errorf("%s %s: %w", rule.ID, bd.Key, err)
			}
			if len(filled.Waits) == 0 && len(filled.Omitted) == 0 {
				bs[k].Options, bs[k].Fills = filled.Options, nil
			}
		}
		book.Rules[i].Bindings = bs
	}
	return book, nil
}

// proofPresets is the presets a proof runs, and the book they are made from.
func proofPresets(ctx context.Context, p port.Ports, root model.Root, book model.Book, chain model.Chain, served map[string]port.Plugin) (model.Book, link.Generated, error) {
	filled, err := exampled(book)
	if err != nil {
		return book, link.Generated{}, err
	}
	gen, err := generatePresets(ctx, p, root, filled, chain, served)
	return filled, gen, err
}

// joinFills fills one tool's shipped entries with every place's example and
// joins them, as the first project that names the places would, so that two
// bindings of a key that do not join once filled are refused at the release.
// Two places whose examples are equal join here and may not in a project.
func joinFills(book model.Book, tool string, entries []link.Entry) error {
	values, groups := examples(book.Vocabulary.Places)
	places, err := namedPlaces(values, book.Vocabulary.Places, groups)
	if err != nil {
		return fmt.Errorf("the examples of the rulebook's places: %w", err)
	}
	if _, err := link.Complete(entries, places, slices.Contains(book.Identity.HandWrittenPresets, tool), func(model.RuleID) bool { return false }); err != nil {
		return fmt.Errorf("%s, with the places' examples: %w", tool, err)
	}
	return nil
}

// unplaced makes the entries of shipped those a release's preset holds, and
// answers notes with one more for each binding left to a project's places.
func unplaced(book model.Book, shipped map[string][]link.Entry, notes []string) ([]project.Said, error) {
	if err := checkFills(book); err != nil {
		return nil, err
	}
	places, err := namedPlaces(nil, book.Vocabulary.Places, nil)
	if err != nil {
		return nil, fmt.Errorf("the rulebook's places: %w", err)
	}
	onTrial := func(id model.RuleID) bool {
		return slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return r.ID == id && r.Status == model.Trial })
	}
	for _, tool := range slices.Sorted(maps.Keys(shipped)) {
		if err := joinFills(book, tool, shipped[tool]); err != nil {
			return nil, err
		}
		entries, said, err := link.Released(shipped[tool], places, slices.Contains(book.Identity.HandWrittenPresets, tool), onTrial)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", tool, err)
		}
		shipped[tool] = entries
		for _, w := range said.Waits {
			notes = append(notes, tool+": "+string(w.Rule)+" waits for "+strings.Join(w.Places, ", ")+" in a project, so the preset holds none of it")
		}
	}
	return byWords(notes), nil
}

// holdsReleased says whether a release's preset holds any of entries.
func holdsReleased(entries []link.Entry) bool {
	return slices.ContainsFunc(entries, link.Entry.Released)
}

// presetless says whether a project is asked for no file of a release that lists
// none for the tool of m, by the entries book, the release's own, has of it.
// With no entry there is no preset: its rules are proposed, at a target the
// plugin doesn't serve, or none. With each entry left to a project, by a place
// it names or by rules apart of which none stands, the project's build writes
// the file, so the tool has to build. An entry a release's preset holds has its
// file listed.
func presetless(book model.Book, m plugin.Tool, builds bool) (bool, error) {
	// joined as the release's build joins them, by what the plugin says
	book = link.Told(book, func(_, key string) []string {
		for _, a := range m.MembersAdd {
			if a.Key == key {
				return a.Options
			}
		}
		return nil
	})
	shipped, notes := link.Shippable(book, link.ChainOf(book, nil), func(tool string) bool { return tool == m.Tool },
		func(string) ([]model.TargetType, bool) { return targetTypes(m), true })
	// unplaced takes out the entries that wait, so it's asked before that
	if len(shipped[m.Tool]) == 0 {
		return true, nil
	}
	if _, err := unplaced(book, shipped, notes); err != nil {
		return false, err
	}
	return builds && !holdsReleased(shipped[m.Tool]), nil
}

// unfilled refuses e where a binding behind it leaves a place for a project to
// fill, and nobody filled it: the plugin would be given a null, or a value that
// is the project's to say. A null in the options with no place for it, or
// inside the value, is refused the same way.
func unfilled(tool string, e link.Entry) error {
	all := []model.Binding{e.Binding}
	for _, b := range e.Bound {
		all = append(all, b.Binding)
	}
	for _, b := range all {
		key := tool + ": " + b.Key
		if b.Fills != nil {
			places, ok := b.Fills.(map[string]any)
			if !ok {
				return fmt.Errorf("%s has places that nobody filled, so no preset is written", key)
			}
			if ats := slices.Sorted(maps.Keys(places)); len(ats) > 0 {
				return fmt.Errorf("%s has the place %v at %s, which nobody filled, so no preset is written", key, places[ats[0]], ats[0])
			}
		}
		if holdsNull(b.Options) {
			return fmt.Errorf("%s has a null in its options and no place for it, so no preset is written", key)
		}
		if holdsNull(b.Value) {
			return fmt.Errorf("%s has a null in its value, so no preset is written", key)
		}
	}
	return nil
}

// holdsNull says whether a null stands anywhere in v, which is not itself nil.
func holdsNull(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		for _, in := range v {
			if in == nil || holdsNull(in) {
				return true
			}
		}
	case []any:
		for _, in := range v {
			if in == nil || holdsNull(in) {
				return true
			}
		}
	}
	return false
}
