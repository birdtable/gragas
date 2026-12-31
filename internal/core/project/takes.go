package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// line is one line of the project that names a rule, by its id or by a subject
// of it: a take or a skip.
type line struct {
	skip bool
	// ofRule is a line that names the rule, which beats one that names a
	// subject.
	ofRule bool
	in     []string
	reason string
}

// lines are the lines of the project that name one rule.
type lines struct {
	all []line
	// taking is a project with a take: a rule no line takes is not taken.
	taking bool
}

// linesOf are the lines of take and skip that name r on the scope's day.
func (s Scope) linesOf(r model.Rule) lines {
	out := lines{taking: len(s.Take) > 0}
	for _, k := range s.Take {
		if ofRule, ok := bearsOn(r, k.Rule, k.Subject); ok {
			out.all = append(out.all, line{ofRule: ofRule, in: k.In})
		}
	}
	for _, k := range s.Skips {
		if BySubject(k) {
			continue
		}
		if k.Until != "" && (!isDate(s.Day) || k.Until < s.Day) {
			continue
		}
		if ofRule, ok := bearsOn(r, k.Rule, k.Subject); ok {
			out.all = append(out.all, line{skip: true, ofRule: ofRule, in: k.In, reason: k.Reason})
		}
	}
	return out
}

// bearsOn says whether a line that names rule, or subject, names r, and whether
// it names the rule itself.
func bearsOn(r model.Rule, rule, subject string) (ofRule, ok bool) {
	if rule != "" {
		return true, rule == string(r.ID) || slices.Contains(r.Aliases, model.RuleID(rule))
	}
	return false, subject != "" && slices.ContainsFunc(r.Tags, func(t model.RuleTag) bool {
		return t.Dimension == model.SubjectDimension && t.Tag == model.SubjectDimension+"."+subject
	})
}

// at is the verdict of the lines at the path at, from the repository's root,
// "" for no path in particular, and why where a skip decides: InScope, LeftOut
// or NotTaken. Of the lines that cover the path, a line that names the rule
// beats one that names a subject, then the narrower folder wins, then a skip
// beats a take.
func (l lines) at(at string) (Verdict, string) {
	var best *line
	depth := 0
	for i, k := range l.all {
		d, covers := k.depth(at)
		if !covers {
			continue
		}
		if best == nil || beats(k, d, *best, depth) {
			best, depth = &l.all[i], d
		}
	}
	switch {
	case best == nil && l.taking:
		return NotTaken, ""
	case best == nil || !best.skip:
		return InScope, ""
	case best.reason == "":
		return LeftOut, NoReason
	}
	return LeftOut, best.reason
}

// depth is how narrow k is where it covers at: 0 for the whole project, else
// the length of the folder of its in that holds at.
func (k line) depth(at string) (int, bool) {
	if len(k.in) == 0 {
		return 0, true
	}
	depth := 0
	for _, in := range k.in {
		if at == in || strings.HasPrefix(at, in+"/") {
			depth = max(depth, len(in))
		}
	}
	return depth, depth > 0
}

func beats(a line, aDepth int, b line, bDepth int) bool {
	switch {
	case a.ofRule != b.ofRule:
		return a.ofRule
	case aDepth != bDepth:
		return aDepth > bDepth
	}
	return a.skip && !b.skip
}

// inSomewhere says whether the rule applies in a folder a line names, so that
// it is judged there although it is out for the project as a whole.
func (l lines) inSomewhere() bool {
	return slices.ContainsFunc(l.all, func(k line) bool {
		return !k.skip && slices.ContainsFunc(k.in, func(in string) bool {
			v, _ := l.at(in)
			return v == InScope
		})
	})
}

// LineNames says whether a line of take or skip that names rule, or subject, names
// r.
func LineNames(r model.Rule, rule, subject string) bool {
	_, ok := bearsOn(r, rule, subject)
	return ok
}

// OfSubject says whether k is a line of a subject as the pin writes it.
func OfSubject(k model.Skip) bool { return k.Subject != "" && k.Rule == "" }

// BySubject says whether k is a line of one rule that stands for a line of a
// subject (SkipsByRuleID). The pin writes no such line.
func BySubject(k model.Skip) bool { return k.Subject != "" && k.Rule != "" }

// bySubject is a line of each rule that the line of a subject k leaves out,
// for what asks a skip by its rule's id. A place of k in which a line of take
// keeps the rule, there or below, is left off, and a line with no place left is
// none.
func bySubject(take []model.Take, k model.Skip, rules []model.Rule) []model.Skip {
	places := k.In
	if len(places) == 0 {
		places = []string{""}
	}
	var out []model.Skip
	for _, r := range rules {
		if !LineNames(r, "", k.Subject) {
			continue
		}
		stands := k
		stands.Until = ""
		l := Scope{Take: take, Skips: []model.Skip{stands}}.linesOf(r)
		var in []string
		for _, p := range places {
			keptBelow := slices.ContainsFunc(l.all, func(other line) bool {
				return slices.ContainsFunc(other.in, func(f string) bool {
					v, _ := l.at(f)
					return (p == "" || strings.HasPrefix(f, p+"/")) && v != LeftOut
				})
			})
			if v, _ := l.at(p); v == LeftOut && !keptBelow {
				in = append(in, p)
			}
		}
		if len(in) == 0 {
			continue
		}
		each := k
		each.Rule, each.In = string(r.ID), in
		if len(k.In) == 0 {
			each.In = nil
		}
		out = append(out, each)
	}
	return out
}

// Dropped is a line of take that names rules no longer taken.
type Dropped struct {
	// In is the folder they are not taken in, "" for the whole project.
	In    string
	Rules []model.RuleID
}

// DroppedSince are the must rules that fit one of the scopes and that were's
// lines of take and skip applied somewhere now's do not take them, each place
// that a line of take of either names apart. A line of skip answers: the rule
// is then left out there and not dropped.
func DroppedSince(were, now Scope, fits []Scope, rules []model.Rule) []Dropped {
	places := []string{""}
	for _, k := range slices.Concat(were.Take, now.Take) {
		places = append(places, k.In...)
	}
	slices.Sort(places)
	var out []Dropped
	for _, p := range slices.Compact(places) {
		d := Dropped{In: p}
		for _, r := range rules {
			if r.Strength != model.Must || r.Status != model.Active || !slices.ContainsFunc(fits, func(s Scope) bool {
				return s.Applies(r).Verdict == InScope
			}) {
				continue
			}
			before, _ := were.linesOf(r).at(p)
			after, _ := now.linesOf(r).at(p)
			if before == InScope && after == NotTaken {
				d.Rules = append(d.Rules, r.ID)
			}
		}
		// a folder says what the whole project has not said
		if len(out) > 0 && out[0].In == "" {
			d.Rules = slices.DeleteFunc(d.Rules, func(id model.RuleID) bool { return slices.Contains(out[0].Rules, id) })
		}
		if len(d.Rules) > 0 {
			out = append(out, d)
		}
	}
	return out
}
