package link

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// Unnamed is a binding's entry and places it asked for: those the project has
// not named, or in Lets those it has.
type Unnamed struct {
	Rule   model.RuleID
	Key    string
	Places []string
}

// Completed is the entries the project's places complete, which a merge writes
// beside the release's preset; Waits are the bindings left out for a place,
// Everywhere those held everywhere since a place is not named, and Lets those
// a named place lets something through, and Omitted those held but for a set's
// group nobody named.
type Completed struct {
	Entries           []Entry
	Waits, Everywhere []Unnamed
	Lets, Omitted     []Unnamed
}

// Complete fills each binding behind entries, one tool's, then joins the
// options of those that do not wait: of one key, and of one target where
// byTarget. An entry no binding of which has a place is the preset's and is
// not returned; one that is returned is whole, the bindings the preset ships
// included. trial says whether a rule is on trial.
func Complete(entries []Entry, places map[string]Place, byTarget bool, trial func(model.RuleID) bool) (Completed, error) {
	var out Completed
	var options [][]map[string]any
	for _, e := range entries {
		kept, of, placed, err := out.complete(e, places, trial)
		if err != nil {
			return Completed{}, err
		}
		if placed {
			out.Entries = append(out.Entries, kept)
			options = append(options, of)
		}
	}
	return out, joinCompleted(out.Entries, options, byTarget)
}

// Released is what is left of entries with places, the book's, for a release's
// preset, where no project names one, and for a project's build and check: an
// entry with no place as it is, one with a place filled with what is named, its
// waiting bindings gone, and no entry that all of them waited for. said holds
// what the places leave to say, and as its Entries those with a place that are
// left.
func Released(entries []Entry, places map[string]Place, byTarget bool, trial func(model.RuleID) bool) (left []Entry, said Completed, err error) {
	var placed []Entry
	var options [][]map[string]any
	for _, e := range entries {
		if !slices.ContainsFunc(e.Bound, func(b Bound) bool { return b.Binding.Fills != nil }) {
			left = append(left, e)
			continue
		}
		kept, of, _, err := said.complete(e, places, trial)
		if err != nil {
			return nil, Completed{}, err
		}
		if len(kept.Bound) > 0 {
			placed = append(placed, kept)
			options = append(options, of)
		}
	}
	if err := joinCompleted(placed, options, byTarget); err != nil {
		return nil, Completed{}, err
	}
	said.Entries = placed
	return append(left, placed...), said, nil
}

// complete fills the bindings behind e: what is left of the entry, the options
// that join, and whether a place filled any of it.
func (c *Completed) complete(e Entry, places map[string]Place, trial func(model.RuleID) bool) (kept Entry, of []map[string]any, placed bool, err error) {
	kept.Trial = true
	for _, b := range e.Bound {
		filled, err := Fill(b.Binding.Options, b.Binding.Fills, places)
		if err != nil {
			return Entry{}, nil, false, fmt.Errorf("%s %s: %w", b.Rule, b.Binding.Key, err)
		}
		if !c.note(b, filled) {
			continue
		}
		placed = placed || b.Binding.Fills != nil
		done := b.Binding
		done.Options, done.Fills = filled.Options, nil
		if len(kept.Bound) == 0 {
			kept.Binding = done
		}
		kept.Rules = append(kept.Rules, b.Rule)
		kept.Bound = append(kept.Bound, Bound{b.Rule, done})
		kept.Trial = kept.Trial && trial(b.Rule)
		// a binding the fill empties whole never joins as "no options"
		if b.Binding.Fills == nil || len(done.Options) > 0 {
			of = append(of, takingOptions(done)...)
		}
	}
	slices.SortFunc(kept.Rules, func(a, b model.RuleID) int { return canon.Compare(string(a), string(b)) })
	return kept, of, placed, nil
}

// note keeps what the fill of b leaves to say, and is false where b waits.
func (c *Completed) note(b Bound, filled Filled) (held bool) {
	said := func(to *[]Unnamed, places []string) {
		if len(places) > 0 {
			*to = append(*to, Unnamed{b.Rule, b.Binding.Key, places})
		}
	}
	if len(filled.Waits) > 0 {
		said(&c.Waits, filled.Waits)
		return false
	}
	said(&c.Everywhere, filled.Everywhere)
	said(&c.Omitted, filled.Omitted)
	said(&c.Lets, filled.Lets)
	return true
}

// joinCompleted gives each entry the options of every entry of its key joined.
func joinCompleted(entries []Entry, options [][]map[string]any, byTarget bool) error {
	of := func(b model.Binding) [2]string {
		if byTarget {
			return [2]string{b.Key, string(b.Target)}
		}
		return [2]string{b.Key}
	}
	all := map[[2]string][]map[string]any{}
	for i, e := range entries {
		all[of(e.Binding)] = append(all[of(e.Binding)], options[i]...)
	}
	for i, e := range entries {
		joined, clash := JoinOptions(e.Binding.Tool, e.Binding.Key, all[of(e.Binding)]...)
		if clash != "" {
			return fmt.Errorf("the bindings of %s do not join once filled: they differ at %s", e.Binding.Key, clash)
		}
		if len(joined) > 0 {
			entries[i].Binding.Options = joined
		}
	}
	return nil
}
