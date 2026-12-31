package coreapi

// What check and a plan say of a setting two rulebooks set two ways: silent
// once a line of change or prefer answers it, said while only the ranking
// holds it, and a line given over values that moved is named (spec S39).

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// conflictRows is a row for each setting of done that only the stricter value
// holds, and one for each line of stale, as say has a word of the rulebooks'
// and the pin's own said.
func conflictRows(done []bookSettled, stale []staleLine, say func(string) string) []string {
	var rows []string
	for _, k := range stale {
		row := fmt.Sprintf("line %d of the pin, change of %s: it answers %s %s no more, as %s",
			k.line, say(string(k.rule)), say(k.tool), say(k.key), say(strings.Join(k.moved, ", and ")))
		i := slices.IndexFunc(done, func(s bookSettled) bool { return s.tool == k.tool && s.key == k.key })
		if i < 0 {
			rows = append(rows, row+"; the rulebooks' own values hold: take the line out or give it over the values they have")
			continue
		}
		rows = append(rows, row+"; "+say(holdsSaid(done[i])))
	}
	for _, s := range done {
		answered := s.by != byStricter || slices.ContainsFunc(stale, func(k staleLine) bool { return s.tool == k.tool && s.key == k.key })
		if !answered {
			rows = append(rows, say(s.tool+" "+s.key+": "+holdsSaid(s)))
		}
	}
	return rows
}

// holdsSaid is what holds of s and, where no line of change and no prefer
// answered it, the line that would.
func holdsSaid(s bookSettled) string {
	values := make([]string, len(s.sides))
	for i, v := range s.sides {
		values[i] = v.book + " has " + valueShown(v.value)
	}
	said := strings.Join(values, " and ") + ": "
	switch s.by {
	case byLine:
		if s.line == 0 {
			return said + valueShown(s.holds) + " holds, by the line this writes"
		}
		return said + fmt.Sprintf("%s holds, by line %d of the pin", valueShown(s.holds), s.line)
	case byPrefer:
		return said + valueShown(s.holds) + " holds, by the pin's prefer"
	case byStricter:
		return said + "the stricter, " + valueShown(s.holds) + ", holds until a line of change answers, " +
			lineToAnswer(s.tool, s.key, s.sides[0].rule, s.sides)
	case byNothing:
	}
	return said + "nothing holds until a line of change answers, " + lineToAnswer(s.tool, s.key, s.sides[0].rule, s.sides)
}

// withoutStale is l with no line of change that stale names: such a line holds
// nothing, so nothing is said to differ by it.
func withoutStale(l project.Loaded, stale []staleLine) project.Loaded {
	out := map[int]bool{}
	for _, k := range stale {
		out[k.at] = true
	}
	l.Pin.Changes = replaced(l.Pin.Changes, out, nil)
	return l
}

// booksSaid is, for each rule of named that sets a setting of done, what holds
// of it and by what, and each line of stale about it.
func booksSaid(named map[model.RuleID]bool, rules []model.Rule, done []bookSettled, stale []staleLine, say func(string) string) []string {
	var out []string
	for _, r := range rules {
		if !named[r.ID] {
			continue
		}
		sets := func(tool, key string) bool {
			return slices.ContainsFunc(r.Bindings, func(b model.Binding) bool { return b.Tool == tool && b.Key == key })
		}
		for _, s := range done {
			if sets(s.tool, s.key) {
				out = append(out, say(string(r.ID)+" "+s.tool+" "+s.key+": "+holdsSaid(s)))
			}
		}
		for _, k := range stale {
			if sets(k.tool, k.key) {
				out = append(out, say(fmt.Sprintf("%s: line %d of the pin answers %s %s no more, as %s",
					r.ID, k.line, k.tool, k.key, strings.Join(k.moved, ", and "))))
			}
		}
	}
	return out
}
