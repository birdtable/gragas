package project

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// EntryCopy is what Loaded holds of one entry of the pin past the first: the
// members of Loaded of the same names.
type EntryCopy struct {
	Rulebook model.Root
	Sum      model.TreeSum
	Bumped   string
	Unasked  bool
}

// Of is l as a project of the pin's entry i alone, which every reader of one
// release takes: the pin names that entry's rulebook, the copy is its copy,
// and the lock holds its release and no other. The first entry's lock is the
// lock's first, whatever it names, so a pin whose first entry is not the
// lock's is refused; a later entry's is the one of its name. A pin of one
// entry is l.
func (l Loaded) Of(i int) Loaded {
	if len(l.Pin.More) == 0 {
		return l
	}
	e := l.Pin.Entries()[i]
	v := l
	v.Pin.Rulebook, v.Pin.Source, v.Pin.Version = e.Rulebook, e.Source, e.Version
	// the places are the project's, named in the first entry for all
	v.Pin.Publishers, v.Pin.Take, v.Pin.More = e.Publishers, e.Take, nil
	if lock := l.Records.Lock; lock != nil {
		of := *lock
		at := 0
		if i > 0 {
			at = slices.IndexFunc(lock.Rulebooks, func(r model.LockRulebook) bool { return r.Release == e.Rulebook })
		}
		of.Rulebooks = nil
		if at >= 0 && at < len(lock.Rulebooks) {
			of.Rulebooks = []model.LockRulebook{lock.Rulebooks[at]}
		}
		v.Records.Lock = &of
	}
	if i > 0 {
		var c EntryCopy
		if i <= len(l.Copies) {
			c = l.Copies[i-1]
		}
		v.Rulebook, v.Sum, v.Bumped, v.Unasked = c.Rulebook, c.Sum, c.Bumped, c.Unasked
	}
	return v
}

// Holding is l with the copy v holds of the pin's entry i, v being Of(i) once
// AtLock read it.
func (l Loaded) Holding(i int, v Loaded) Loaded {
	if len(l.Pin.More) == 0 {
		v.Records = l.Records
		return v
	}
	if i == 0 {
		l.Rulebook, l.Sum, l.Bumped, l.Unasked = v.Rulebook, v.Sum, v.Bumped, v.Unasked
		l.Pin.Version = v.Pin.Version
		return l
	}
	l.Copies = slices.Clone(l.Copies)
	for len(l.Copies) < i {
		l.Copies = append(l.Copies, EntryCopy{})
	}
	l.Copies[i-1] = EntryCopy{v.Rulebook, v.Sum, v.Bumped, v.Unasked}
	l.Pin.More = slices.Clone(l.Pin.More)
	l.Pin.More[i-1].Version = v.Pin.Version
	return l
}
