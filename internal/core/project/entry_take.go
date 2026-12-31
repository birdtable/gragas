package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// TakeOf is the lines of take of pin over rules, the join of its rulebooks:
// the pin's own where it lists one. Where it lists several, a take covers its
// entry's rulebook alone and names its rules bare, and an entry without one
// takes all of its own: each is written out as a line of a rule of the join,
// so that a shared rule is taken where any entry that has it takes it. Nil
// where no entry has a take.
func TakeOf(pin model.Pin, rules []model.Rule) []model.Take {
	entries := pin.Entries()
	if len(pin.More) == 0 || !slices.ContainsFunc(entries, func(e model.PinEntry) bool { return len(e.Take) > 0 }) {
		return pin.Take
	}
	var out []model.Take
	for _, e := range entries {
		out = append(out, entryTake(pin, e, rules)...)
	}
	// a package's pin lists no rulebooks: its lines name rules as the
	// project writes them
	for _, k := range pin.Take {
		if k.Package != "" {
			out = append(out, k)
		}
	}
	return out
}

// entryTake is the take of the entry e alone: every rule of its rulebook where
// none of its lines is the root's.
func entryTake(pin model.Pin, e model.PinEntry, rules []model.Rule) []model.Take {
	var out []model.Take
	var own []model.Rule
	for _, r := range rules {
		if ofRulebook(pin, r, e.Rulebook) {
			own = append(own, r)
		}
	}
	// a package's line is no take of the entry's: it says nothing of the root
	if !slices.ContainsFunc(e.Take, func(k model.Take) bool { return k.Package == "" }) {
		for _, r := range own {
			out = append(out, model.Take{Rule: string(r.ID)})
		}
		return out
	}
	for _, k := range e.Take {
		if k.Package != "" {
			continue // a package's line, kept as it is below
		}
		found := false
		for _, r := range own {
			if takesOwn(r, k) {
				out, found = append(out, model.Take{Rule: string(r.ID), In: k.In, Line: k.Line}), true
			}
		}
		// a line that names no rule takes none, and keeps the list a list
		if !found {
			out = append(out, model.Take{Rule: e.Rulebook + ":" + k.Rule + k.Subject, In: k.In, Line: k.Line})
		}
	}
	return out
}

// ofRulebook is whether r is a rule of the rulebook name: one of its Books, or
// for a rule read from an index, which holds none, the one its id is written
// under, the first of the pin where it names none.
func ofRulebook(pin model.Pin, r model.Rule, name string) bool {
	if len(r.Books) > 0 {
		return slices.Contains(r.Books, name)
	}
	at := strings.LastIndexByte(string(r.ID), ':')
	if at < 0 {
		return name == pin.Rulebook
	}
	return string(r.ID)[:at] == name
}

// takesOwn is whether the line k of an entry names r, a rule of that entry's
// rulebook, by its subject or by an id the rulebook writes.
func takesOwn(r model.Rule, k model.Take) bool {
	if k.Rule == "" {
		return LineNames(r, "", k.Subject)
	}
	bare := func(id model.RuleID) string { return string(id)[strings.LastIndexByte(string(id), ':')+1:] }
	return bare(r.ID) == k.Rule || slices.ContainsFunc(r.Aliases, func(a model.RuleID) bool { return bare(a) == k.Rule })
}

// TakeBefore is the lines of take of pin over before, the rules of a release
// older than now, which the pin's lines are written for. A line with a rule
// names it by the id it has in now, so a rule of before that stands under
// another id there, as after says, has a line of its own id where a line names
// that one. A line with a subject goes by the tags of before.
func TakeBefore(pin model.Pin, before, now []model.Rule, after map[model.RuleID][]model.RuleID) []model.Take {
	out := TakeOf(pin, before)
	if len(out) == 0 {
		return out
	}
	out = slices.Clone(out)
	for _, e := range pin.Entries() {
		for _, r := range before {
			ids, moved := after[r.ID]
			// a rule that keeps its id, a shared one that splits among them, is in
			// TakeOf already; a line speaks for its own entry's rules alone
			if !moved || slices.Contains(ids, r.ID) || !ofRulebook(pin, r, e.Rulebook) {
				continue
			}
			for _, k := range e.Take {
				if k.Rule != "" && slices.ContainsFunc(now, func(n model.Rule) bool {
					return slices.Contains(ids, n.ID) && ofRulebook(pin, n, e.Rulebook) && takesOwn(n, k)
				}) {
					out = append(out, model.Take{Rule: string(r.ID), In: k.In, Line: k.Line})
				}
			}
		}
	}
	return out
}
