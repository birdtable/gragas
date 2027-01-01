package project

// How loud the pin has a rule (its level lines, spec S39). A line of level
// moves no rule in or out of the project: what take and skip leave out stays
// out at any level.

import (
	"cmp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// The kinds of thing a line names, the widest first.
const (
	namesAll = iota
	namesBook
	namesSubject
	namesRule
)

// nearer compares how near two lines of the pin come to one rule at one path:
// above 0 where a is nearer, below 0 where b is. The line that names the rule
// more narrowly is nearer, then the one of the narrower folder.
func nearer(aNames, aDepth, bNames, bDepth int) int {
	return cmp.Or(cmp.Compare(aNames, bNames), cmp.Compare(aDepth, bDepth))
}

// levelNames is how narrowly k names r, and whether it does.
func levelNames(k model.PinLevel, r model.Rule) (int, bool) {
	if k.For == model.LevelForAll {
		return namesAll, true
	}
	if book, ok := strings.CutPrefix(k.For, model.LevelForBook); ok {
		// a rule of a project of one rulebook names none, and the pin's reader
		// lets a line name that one alone; the project's own rules are of none
		return namesBook, !r.Own && (len(r.Books) == 0 || slices.Contains(r.Books, book))
	}
	if id, ok := strings.CutPrefix(k.For, model.LevelForRule); ok {
		_, ok = bearsOn(r, id, "")
		return namesRule, ok && id != ""
	}
	subject, ok := strings.CutPrefix(k.For, model.LevelForSubject)
	if !ok {
		return 0, false
	}
	_, ok = bearsOn(r, "", subject)
	return namesSubject, ok
}

// levelEnded says whether the last day of k has passed on day. With no day to
// judge it on, a line with an end holds nothing.
func levelEnded(k model.PinLevel, day string) bool {
	return k.Until != "" && (!isDate(day) || k.Until < day)
}

// LevelAt is the line of levels that says how loud r is on day at at, a path
// from the project's root, "" for no path in particular. Of two lines as near,
// the louder holds.
//
// A rule that several rulebooks have is asked for each of them, and the loudest
// answer holds, so a line for one rulebook quiets it only where the lines
// quiet it for every other one too.
func LevelAt(levels []model.PinLevel, r model.Rule, day, at string) (model.PinLevel, bool) {
	if len(r.Books) < 2 {
		return levelOfOne(levels, r, day, at)
	}
	var best model.PinLevel
	for i, book := range r.Books {
		one := r
		one.Books = []string{book}
		k, ok := levelOfOne(levels, one, day, at)
		if !ok {
			return model.PinLevel{}, false
		}
		if i == 0 || k.Is.Rank() > best.Is.Rank() {
			best = k
		}
	}
	return best, true
}

// levelOfOne is LevelAt for a rule of one rulebook.
func levelOfOne(levels []model.PinLevel, r model.Rule, day, at string) (model.PinLevel, bool) {
	// Where the lock's line holds with a package's lines for all and for a
	// subject left out, the rule waits there, and they do not move it.
	if k, found := holding(levels, r, day, at, true); found && k.Waiting {
		return k, true
	}
	if k, found := holding(levels, r, day, at, false); found || r.Level == "" {
		return k, found
	}
	// no line of the project names it here: the level its rulebook has it at
	return model.PinLevel{For: model.LevelForRule + string(r.ID), Is: r.Level, OfBook: true}, true
}

// holding is LevelAt among levels, without a package's lines that name r less
// narrowly than a rule where waiting is true.
func holding(levels []model.PinLevel, r model.Rule, day, at string, waiting bool) (model.PinLevel, bool) {
	var best model.PinLevel
	found, names, depth := false, 0, 0
	for _, k := range levels {
		n, ok := levelNames(k, r)
		if !ok || levelEnded(k, day) || waiting && !movesWaiting(k, n) {
			continue
		}
		d, covers := line{in: k.In}.depth(at)
		if !covers {
			continue
		}
		c := cmp.Or(compareLayers(k, best), nearer(n, d, names, depth))
		if !found || c > 0 || c == 0 && k.Is.Rank() > best.Is.Rank() {
			best, found, names, depth = k, true, n, d
		}
	}
	return best, found
}

// LiftsTrial says whether the pin's lines lift the trial of r on day at at:
// the rule is at error there, by levels, and one of the pin's own lines, written,
// that names the rule itself has it at error. A line for all, a rulebook, a
// subject or the new rules leaves a trial rule at its warning, so that no
// project turns red on a rule it never named.
func LiftsTrial(written, levels []model.PinLevel, r model.Rule, day, at string) bool {
	if k, ok := LevelAt(levels, r, day, at); !ok || k.Is != model.LoudError {
		return false
	}
	named := slices.DeleteFunc(slices.Clone(written), func(k model.PinLevel) bool {
		return !strings.HasPrefix(k.For, model.LevelForRule)
	})
	// its rulebook's level is no line of the project
	r.Level = ""
	k, ok := LevelAt(named, r, day, at)
	return ok && k.Is == model.LoudError
}

// Levelled is how loud one rule is in places of the project.
type Levelled struct {
	Rule model.RuleID
	Is   model.Loudness
	// In are the places, from the project's root, each with what is below it;
	// nil for the whole project.
	In []string
}

// LevelRows is how loud each rule of rules that a line names is on day, a row
// for each word, over the folders of packages ("" for the root) and those the
// lines name. A place of a row covers what is below it, so a place with a
// louder one below is in no row, and unsaid names it where it is a package or
// a folder of a line: the rule stays as loud as the release has it there.
func LevelRows(levels []model.PinLevel, rules []model.Rule, day string, packages []string) (rows, unsaid []Levelled) {
	for _, r := range rules {
		named := slices.DeleteFunc(slices.Clone(levels), func(k model.PinLevel) bool {
			_, ok := levelNames(k, r)
			return !ok || levelEnded(k, day)
		})
		if len(named) == 0 && r.Level == "" {
			continue
		}
		asked := slices.Clone(packages)
		for _, k := range named {
			asked = append(asked, k.In...)
		}
		slices.Sort(asked)
		asked = slices.Compact(asked)
		places := slices.Compact(append([]string{""}, asked...))
		word := make(map[string]model.Loudness, len(places))
		for _, p := range places {
			k, _ := LevelAt(named, r, day, p)
			word[p] = k.Is
		}
		for _, is := range []model.Loudness{model.LoudReport, model.LoudWarn, model.LoudError} {
			said, not := levelPlaces(is, places, asked, word)
			if len(said) == 1 && said[0] == "" {
				rows = append(rows, Levelled{Rule: r.ID, Is: is})
			} else if len(said) > 0 {
				rows = append(rows, Levelled{Rule: r.ID, Is: is, In: said})
			}
			if len(not) > 0 {
				unsaid = append(unsaid, Levelled{Rule: r.ID, Is: is, In: not})
			}
		}
	}
	return rows, unsaid
}

// levelPlaces is the places of places, each after those above it, that one row
// of is can name, and those of asked at that word that no row can.
func levelPlaces(is model.Loudness, places, asked []string, word map[string]model.Loudness) (said, not []string) {
	under := func(p, above string) bool { return above == "" || p == above || strings.HasPrefix(p, above+"/") }
	for _, p := range places {
		if word[p] != is || slices.ContainsFunc(said, func(above string) bool { return under(p, above) }) {
			continue
		}
		louderBelow := slices.ContainsFunc(places, func(q string) bool {
			return q != p && under(q, p) && word[q].Rank() > is.Rank()
		})
		switch {
		case !louderBelow:
			said = append(said, p)
		case slices.Contains(asked, p):
			not = append(not, p)
		}
	}
	return said, not
}

// LevelSaid is a line of level and a place it says how loud a rule is at.
type LevelSaid struct {
	// At is the place, from the project's root, "" for the whole project.
	At   string
	Line model.PinLevel
}

// LevelsSaid are the lines that say how loud r is on day: the one for the whole
// project, where one holds, then each other one at a folder a line names.
func LevelsSaid(levels []model.PinLevel, r model.Rule, day string) []LevelSaid {
	var places []string
	for _, k := range levels {
		if _, ok := levelNames(k, r); ok {
			places = append(places, k.In...)
		}
	}
	slices.Sort(places)
	var out []LevelSaid
	root, found := LevelAt(levels, r, day, "")
	if found {
		out = append(out, LevelSaid{Line: root})
	}
	for _, at := range slices.Compact(places) {
		if k, ok := LevelAt(levels, r, day, at); ok && (!found || k.For != root.For || k.Is != root.Is || k.File != root.File || k.Line != root.Line) {
			out = append(out, LevelSaid{At: at, Line: k})
		}
	}
	return out
}

// LevelFaults are the lines of levels for a rule or a subject that rules does
// not hold, each by the line of the pin it starts on. The pin's reader refuses
// what needs no release to tell.
func LevelFaults(levels []model.PinLevel, rules []model.Rule) []Finding {
	var out []Finding
	for _, k := range levels {
		if k.For != model.LevelForAll && k.For != model.LevelForNew && !slices.ContainsFunc(rules, func(r model.Rule) bool { _, ok := levelNames(k, r); return ok }) {
			out = append(out, finding(cmp.Or(k.File, ".gragas/pin.json"), k.Line, "a line of level is for %q, which names no rule of the release", k.For))
		}
	}
	return out
}
