package project

// The entries of a pin's rulebooks against the lock's rows, and what a change
// of that list means for the lines that name a rule (spec S39, S40).

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// ListMove is how the pin's list of rulebooks differs from the lock's: the
// places in the pin of the entries the lock holds no row of, and the lock's
// rows the pin lists no more.
type ListMove struct {
	Came []int
	Gone []model.LockRulebook
}

// ListMoved is how pin's list differs from lock's, and false where they list
// the same rulebooks, or each lists one and another: that is a switch.
func ListMoved(pin model.Pin, lock *model.LockRecord) (ListMove, bool) {
	var m ListMove
	entries := pin.Entries()
	if lock == nil || len(lock.Rulebooks) == 0 || len(entries) == 1 && len(lock.Rulebooks) == 1 {
		return m, false
	}
	for i, e := range entries {
		if !slices.ContainsFunc(lock.Rulebooks, func(r model.LockRulebook) bool { return r.Release == e.Rulebook }) {
			m.Came = append(m.Came, i)
		}
	}
	for _, r := range lock.Rulebooks {
		if !slices.ContainsFunc(entries, func(e model.PinEntry) bool { return e.Rulebook == r.Release }) {
			m.Gone = append(m.Gone, r)
		}
	}
	return m, len(m.Came)+len(m.Gone) > 0
}

// Sourced is lock with the source of each rulebook pin names on its row where
// the lock holds several, which is how a rulebook taken out of the pin is
// still read, and with no source where it holds one. A row pin does not name
// keeps what it has.
func Sourced(lock model.LockRecord, pin model.Pin) model.LockRecord {
	lock.Rulebooks = slices.Clone(lock.Rulebooks)
	for i := range lock.Rulebooks {
		r := &lock.Rulebooks[i]
		if len(lock.Rulebooks) == 1 {
			r.Source = ""
			continue
		}
		for _, e := range pin.Entries() {
			if e.Rulebook == r.Release {
				r.Source = e.Source
			}
		}
	}
	return lock
}

// Unknown is the first line of lines whose name stands for no rule of rules,
// for a move that cannot say what a rulebook taken out held.
func Unknown(rules []model.Rule, lines []NamingLine) (NamingLine, bool) {
	for _, line := range lines {
		if len(namedIn(rules, line.Name)) == 0 {
			return line, true
		}
	}
	return NamingLine{}, false
}

// Unnamed is the first line of lines whose name stood for a rule of old and
// stands for none of now, and false where every name that stood for one still
// does.
func Unnamed(old, now []model.Rule, lines []NamingLine) (NamingLine, []BookRule, bool) {
	for _, line := range lines {
		if was := namedWas(old, line.Name); len(was) > 0 && len(namedIn(now, line.Name)) == 0 {
			return line, was, true
		}
	}
	return NamingLine{}, nil, false
}
