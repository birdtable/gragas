package coreapi

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releaseReader is the book of the release a pin names, false where the release
// could not be read here.
type releaseReader func(pinned) (model.Book, bool)

// unjudgedOthers are the other rulebooks with rules that no run of a project
// judges, the pinned rulebook's chain first, then its imports. Nothing is
// fetched. show masks a rulebook's name.
func unjudgedOthers(ctx context.Context, p port.Ports, rs Releases, book model.Book, show func(string) string) []model.UnjudgedRulebook {
	rs.Fetch = false
	read := func(pin pinned) (model.Book, bool) {
		rel, err := readPinned(ctx, p, rs, pin)
		if err != nil {
			return model.Book{}, false
		}
		return rel.book, true
	}
	out := append(parentsUnjudged(book, read), importsUnjudged(book, read)...)
	for i := range out {
		out[i].Rulebook = show(out[i].Rulebook)
	}
	return out
}

// unjudgedLines are others as check and status say them.
func unjudgedLines(others []model.UnjudgedRulebook) []string {
	var out []string
	for _, u := range others {
		out = append(out, unjudgedLine(u))
	}
	return out
}

func unjudgedLine(u model.UnjudgedRulebook) string {
	if u.Rules == 0 {
		return "how many rules of " + u.Rulebook + " were not judged isn't known: its release could not be read here"
	}
	what := "parent"
	if u.As == model.UnjudgedImport {
		what = "imported"
	}
	if u.Rules == 1 {
		return fmt.Sprintf("1 rule of the %s rulebook %s was not judged", what, u.Rulebook)
	}
	return fmt.Sprintf("%d rules of the %s rulebook %s were not judged", u.Rules, what, u.Rulebook)
}

// parentsUnjudged is one row for each release of the pinned rulebook's chain
// that holds a rule in force which no nearer layer has, excludes or replaces. A release
// that could not be read ends the chain, as what lies behind it is not known.
func parentsUnjudged(book model.Book, read releaseReader) []model.UnjudgedRulebook {
	var out []model.UnjudgedRulebook
	nearer := settled{rules: map[model.RuleID]bool{}}
	for at := book; ; {
		nearer.add(at)
		pin, ok := parentPin(at)
		if !ok {
			return out
		}
		parent, held := read(pin)
		if !held {
			return append(out, model.UnjudgedRulebook{Rulebook: pin.rulebook, As: model.UnjudgedParent})
		}
		if n := nearer.leftOf(parent.Rules); n > 0 {
			out = append(out, model.UnjudgedRulebook{Rulebook: pin.rulebook, As: model.UnjudgedParent, Rules: n})
		}
		at = parent
	}
}

// importsUnjudged is one row for each import with a rule in force in the parts
// it takes that the pinned rulebook neither has, excludes nor replaces, and for each
// whose release could not be read.
func importsUnjudged(book model.Book, read releaseReader) []model.UnjudgedRulebook {
	nearer := settled{rules: map[model.RuleID]bool{}}
	nearer.add(book)
	var out []model.UnjudgedRulebook
	for i, pin := range importPins(book) {
		from, held := read(pin)
		if !held {
			out = append(out, model.UnjudgedRulebook{Rulebook: pin.rulebook, As: model.UnjudgedImport})
			continue
		}
		parts := book.Identity.Imports[i].Parts
		taken := slices.DeleteFunc(slices.Clone(from.Rules), func(r model.Rule) bool {
			part, _, _ := strings.Cut(string(r.ID), ".")
			return !slices.Contains(parts, part)
		})
		if n := nearer.leftOf(taken); n > 0 {
			out = append(out, model.UnjudgedRulebook{Rulebook: pin.rulebook, As: model.UnjudgedImport, Rules: n})
		}
	}
	return out
}

// settled is what the nearer layers have of a farther rulebook's rules: the
// rules they hold or exclude, and the bindings of their rules in force that
// tighten one.
type settled struct {
	rules    map[model.RuleID]bool
	tightens []tightening
}

// tightening is a binding that tightens a farther rule, of a rule that is on
// trial or not.
type tightening struct {
	model.Binding
	trial bool
}

// add adds what book has of its own and excludes.
func (s *settled) add(book model.Book) {
	for _, e := range book.Exclusions {
		if e.Lifted == nil && e.Overlay == book.Identity.Name {
			s.rules[e.Rule] = true
		}
	}
	for _, r := range book.Rules {
		s.rules[r.ID] = true
		if inForce(r) {
			for _, b := range r.Bindings {
				if b.Tightens != "" {
					s.tightens = append(s.tightens, tightening{b, r.Status == model.Trial})
				}
			}
		}
	}
}

// leftOf counts the rules in force that no nearer layer holds, excludes or
// replaces.
func (s *settled) leftOf(rules []model.Rule) int {
	n := 0
	for _, r := range rules {
		if inForce(r) && !s.rules[r.ID] && !s.replaces(r) {
			n++
		}
	}
	return n
}

// replaces says whether every binding of r, one at least, has a nearer one in
// its place: one that tightens r at the same tool, target and key, as
// link.Resolve replaces an entry. A trial rule's binding takes no active rule's
// place, as a build gives it none.
func (s *settled) replaces(r model.Rule) bool {
	for _, b := range r.Bindings {
		if !slices.ContainsFunc(s.tightens, func(t tightening) bool {
			return (!t.trial || r.Status == model.Trial) && t.Tightens == r.ID && t.Tool == b.Tool && t.Target == b.Target && t.Key == b.Key
		}) {
			return false
		}
	}
	return len(r.Bindings) > 0
}

func inForce(r model.Rule) bool { return r.Status == model.Active || r.Status == model.Trial }

// bookRows are the rows a check has of the pinned rulebook as a whole, one for
// each of said that is not "".
func bookRows(said ...string) []model.NotChecked {
	out := []model.NotChecked{}
	for _, msg := range said {
		if msg != "" {
			out = append(out, model.NotChecked{Msg: msg})
		}
	}
	return out
}
