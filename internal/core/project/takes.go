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
	// pkg is a line of a package's pin, from that package's folder and file the
	// pin; lift one that takes back the project's skips.
	pkg, lift  bool
	from, file string
	line       int
}

// lines are the lines of the project that name one rule.
type lines struct {
	all []line
	// taking is a project with a take: a rule no line takes is not taken.
	taking bool
}

// linesOf are the lines of take and skip that name r on the scope's day.
func (s Scope) linesOf(r model.Rule) lines {
	out := lines{taking: slices.ContainsFunc(s.Take, func(k model.Take) bool { return k.Package == "" })}
	for _, k := range s.Take {
		if ofRule, ok := bearsOn(r, k.Rule, k.Subject); ok {
			out.all = append(out.all, line{ofRule: ofRule, in: k.In, pkg: k.Package != "", from: k.Package, file: k.File, line: k.Line})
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
			out.all = append(out.all, line{
				skip: !k.Lift, lift: k.Lift, ofRule: ofRule, in: k.In, reason: k.Reason,
				pkg: k.Package != "", from: k.Package, file: k.File, line: k.Line,
			})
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

// at is decides, with why where a skip decides.
func (l lines) at(at string) (Verdict, string) {
	v, k := l.decides(at)
	switch {
	case v != LeftOut:
		return v, ""
	case k.reason == "":
		return LeftOut, NoReason
	}
	return LeftOut, k.reason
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

// Dropped is a line of take or lift that went, and the rules it named that are
// no longer in force.
type Dropped struct {
	// In is the folder they are not in force in, "" for the whole project.
	In string
	// File is the package's pin that held the line, "" for the project's.
	File string
	// Lifted is a lift that went: the rules are left out again, not untaken.
	Lifted bool
	Rules  []model.RuleID
}

// DroppedSince are the must rules that fit one of the scopes and that were's
// lines of take, lift and skip had in force somewhere now's do not: not taken,
// or left out again where a lift went. Each place that a line of either names
// apart. A line of skip answers a take that went: were holds now's lines of
// skip, so the rule is then left out on both sides.
func DroppedSince(were, now Scope, fits []Scope, rules []model.Rule) []Dropped {
	places := []string{""}
	for _, k := range slices.Concat(were.Take, now.Take) {
		places = append(places, k.In...)
	}
	for _, k := range slices.Concat(were.Skips, now.Skips) {
		if k.Lift {
			places = append(places, k.In...)
		}
	}
	slices.Sort(places)
	var out []Dropped
	for _, p := range slices.Compact(places) {
		var here []Dropped
		for _, r := range rules {
			if r.Strength != model.Must || r.Status != model.Active || !slices.ContainsFunc(fits, func(s Scope) bool {
				return s.Applies(r).Verdict == InScope
			}) {
				continue
			}
			d, lost := lostAt(were.linesOf(r), now.linesOf(r), p)
			// a folder says what the whole project has not said
			if !lost || len(out) > 0 && out[0].In == "" && slices.Contains(out[0].Rules, r.ID) {
				continue
			}
			i := slices.IndexFunc(here, func(h Dropped) bool { return h.File == d.File && h.Lifted == d.Lifted })
			if i < 0 {
				i, here = len(here), append(here, d)
			}
			here[i].Rules = append(here[i].Rules, r.ID)
		}
		out = append(out, here...)
	}
	return out
}

// lostAt says whether a rule that were had in force at p is not by now, and by
// which line of were it was.
func lostAt(were, now lines, p string) (Dropped, bool) {
	before, k := were.decides(p)
	after, _ := now.decides(p)
	lift := were.first(p, func(k line) bool { return k.lift })
	d := Dropped{In: p}
	if k != nil {
		d.File = k.file
	}
	switch {
	case before != InScope:
		return d, false
	case after == NotTaken:
		return d, true
	case after == LeftOut && lift != nil:
		d.File, d.Lifted = lift.file, true
		return d, true
	}
	return d, false
}
