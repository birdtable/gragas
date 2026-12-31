package coreapi

// What holds where rules of two of a pin's rulebooks set one setting to two
// values (spec S8, S39): a line of change that was given for these values, else
// the rulebook the pin's prefer puts first where its value is not looser, else
// the stricter value where the plugin can say which it is. The book a project
// is built from holds that value, so every build, check and plan read it.

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// bookValue is what a rulebook gives a setting, by the rule that gives it.
type bookValue struct {
	book  string
	rule  model.RuleID
	value any
}

// decidedBy says what decides which value holds.
type decidedBy int

const (
	// byNothing: no value holds, so the run is not ready.
	byNothing decidedBy = iota
	byLine
	byPrefer
	byStricter
)

// settled is one setting two rulebooks set differently and what holds of it.
type bookSettled struct {
	tool, key string
	sides     []bookValue
	by        decidedBy
	holds     any
	// line is the pin's line of change that decides, 0 for none
	line int
	// at is that line's place among the pin's lines of change
	at int
}

// staleLine is a line of change with over whose values are no longer what the
// rulebooks give, so it holds nothing.
type staleLine struct {
	line, at  int
	rule      model.RuleID
	tool, key string
	moved     []string
}

// bookValuesAt is the value each rulebook gives the setting of tool and key among
// rules, the first rule of it for each.
func bookValuesAt(rules []model.Rule, tool, key string) []bookValue {
	var out []bookValue
	for _, r := range rules {
		for _, b := range r.Bindings {
			if b.Tool != tool || b.Key != key || b.Value == nil {
				continue
			}
			for _, name := range r.Books {
				if !slices.ContainsFunc(out, func(v bookValue) bool { return v.book == name }) {
					out = append(out, bookValue{book: name, rule: r.ID, value: b.Value})
				}
			}
		}
	}
	return out
}

// lineMoved is why the line k, given over the values it names, is not the
// answer to values: each rulebook it names that gives another value now, and
// each it doesn't name that disagrees with the line. Empty while it answers.
func lineMoved(k model.PinChange, values []bookValue, rank link.Rank, key string) []string {
	var moved []string
	same := func(a, b any) bool { return link.ValueAgainst(rank, key, a, b) == plugin.WordSame }
	for _, was := range k.Over {
		i := slices.IndexFunc(values, func(v bookValue) bool { return v.book == was.Book })
		switch {
		case i < 0:
			moved = append(moved, was.Book+" gives it no value now, not "+valueShown(was.Value))
		case !same(was.Value, values[i].value):
			moved = append(moved, was.Book+" now has "+valueShown(values[i].value)+", not "+valueShown(was.Value))
		}
	}
	for _, v := range values {
		named := slices.ContainsFunc(k.Over, func(was model.PinOver) bool { return was.Book == v.book })
		if !named && !same(k.Value, v.value) {
			moved = append(moved, v.book+" has "+valueShown(v.value)+", which the line was not given for")
		}
	}
	return moved
}

// notLooser says whether value is the same as, or tighter than, what each of
// sides gives, as far as the plugin can say.
func notLooser(rank link.Rank, key string, value any, sides []bookValue) bool {
	return !slices.ContainsFunc(sides, func(s bookValue) bool {
		w := link.ValueAgainst(rank, key, s.value, value)
		return w != plugin.WordSame && w != plugin.WordTighter
	})
}

// settle decides what holds of the setting s of the sides, by line, the pin's
// line of change that answers it (nil for none), then prefer, then the ranking.
func settle(s bookSettled, line *project.Changed, prefer []string, rank link.Rank) bookSettled {
	if line != nil {
		s.by, s.holds, s.line, s.at = byLine, line.Line.Value, line.Line.Line, line.At
		return s
	}
	for _, name := range prefer {
		i := slices.IndexFunc(s.sides, func(v bookValue) bool { return v.book == name })
		if i < 0 {
			continue
		}
		if notLooser(rank, s.key, s.sides[i].value, s.sides) {
			s.by, s.holds = byPrefer, s.sides[i].value
			return s
		}
		break
	}
	for _, v := range s.sides {
		if notLooser(rank, s.key, v.value, s.sides) {
			s.by, s.holds = byStricter, v.value
			return s
		}
	}
	return s
}

// bookWith is book with each active rule of met holding, at each setting of
// done that has a value, that value. book itself is left as it is.
func bookWith(book model.Book, met []model.Rule, done []bookSettled) model.Book {
	if len(done) == 0 {
		return book
	}
	in := map[model.RuleID]bool{}
	for _, r := range met {
		in[r.ID] = true
	}
	out := book
	out.Rules = slices.Clone(book.Rules)
	for i, r := range out.Rules {
		if !in[r.ID] {
			continue
		}
		bindings := slices.Clone(r.Bindings)
		for j, b := range bindings {
			for _, s := range done {
				if s.by != byNothing && b.Tool == s.tool && b.Key == s.key && b.Value != nil {
					bindings[j].Value = s.holds
				}
			}
		}
		out.Rules[i].Bindings = bindings
	}
	return out
}
