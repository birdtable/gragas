package project

// The locked rules of the rulebooks a project takes, and the lines of allow
// that open one for it.

import (
	"cmp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Locked is one rule one rulebook locks.
type Locked struct {
	Rule     model.Rule
	Rulebook string
	// Open is the line of allow that opens the rule for this project on the
	// day, nil where the lock holds.
	Open *model.Allow
}

// LockedRules are the rules of rules that a rulebook of book locks, in the
// order of rules. An own rule is of no rulebook, and a proposed or retired one
// binds nobody. A line of allow opens its rule for the project whose pin holds
// its name, up to and on its day; with no day to judge it on, it opens
// nothing.
func LockedRules(pin model.Pin, book model.Book, rules []model.Rule, today string) []Locked {
	books := book.Locks
	if len(books) == 0 {
		books = book.Identity.LockedBy(pin.Rulebook)
	}
	var out []Locked
	for _, r := range rules {
		if r.Own || r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		first := len(out)
		for _, b := range books {
			if !ofRulebook(pin, r, cmp.Or(b.Of, b.Rulebook)) || !lockCovers(b.Lock, r) {
				continue
			}
			one := Locked{Rule: r, Rulebook: b.Rulebook, Open: openedBy(b.Allow, r, pin.Name, today)}
			// one rulebook a project meets twice is said once, and holds where
			// either of the two does
			i := slices.IndexFunc(out[first:], func(k Locked) bool { return k.Rulebook == b.Rulebook })
			switch {
			case i < 0:
				out = append(out, one)
			case one.Open == nil:
				out[first+i].Open = nil
			}
		}
	}
	return out
}

// LayerOf is at, the layer a release is made over, holding what its release
// locks, allows and requires: a lock as the ids of the rules it covers there,
// so that a subject covers none of the rules a rulebook over it writes.
func LayerOf(at model.Base, release model.Book) model.Base {
	at.Lock, at.Allow, at.Require, at.RequireRules = nil, release.Identity.Allow, release.Identity.Require, nil
	for _, r := range release.Rules {
		if (r.Status == model.Active || r.Status == model.Trial) && lockCovers(release.Identity.Lock, r) {
			at.Lock = append(at.Lock, string(r.ID))
		}
		if len(at.Require) > 0 {
			at.RequireRules = append(at.RequireRules, string(r.ID))
		}
	}
	return at
}

// openedBy is the line of allow that opens r for the project of name on the
// day, nil for none.
func openedBy(allow []model.Allow, r model.Rule, name, today string) *model.Allow {
	for i, a := range allow {
		if a.Rule == string(r.ID) && name != "" && a.Project == name && isDate(today) && a.Until >= today {
			return &allow[i]
		}
	}
	return nil
}

// lockCovers says whether an entry of lock names r, by its id or its subject.
func lockCovers(lock []string, r model.Rule) bool {
	return slices.ContainsFunc(lock, func(entry string) bool {
		if subject, ok := strings.CutPrefix(entry, model.LevelForSubject); ok {
			return LineNames(r, "", subject)
		}
		return entry == string(r.ID)
	})
}

// TakenOnlyIn says whether take takes r in the whole project, and where it
// does not, the folders it takes it in, none for a rule it does not take.
func TakenOnlyIn(take []model.Take, r model.Rule) (in []string, whole bool) {
	if len(take) == 0 {
		return nil, true
	}
	for _, k := range take {
		if !LineNames(r, k.Rule, k.Subject) {
			continue
		}
		if len(k.In) == 0 || slices.Contains(k.In, ".") {
			return nil, true
		}
		in = append(in, k.In...)
	}
	slices.Sort(in)
	return slices.Compact(in), false
}

// SkipCovering is what a line of skip names that covers r and holds on the
// day: a rule, a subject or a tag, which counts with the tags it implies. It is
// "" for a line that does not.
func SkipCovering(s model.Skip, implied Implications, r model.Rule, today string) string {
	if BySubject(s) || s.Until != "" && (!isDate(today) || s.Until < today) {
		return ""
	}
	switch {
	case s.Rule != "" && LineNames(r, s.Rule, ""):
		return s.Rule
	case s.Subject != "" && LineNames(r, "", s.Subject):
		return "subject " + s.Subject
	case s.Tag != "" && slices.ContainsFunc(append([]string{s.Tag}, implied[s.Tag]...), func(t string) bool { return hasTag(r, t) }):
		return "tag " + s.Tag
	}
	return ""
}
