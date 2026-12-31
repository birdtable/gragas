package project

// What a new release of a rulebook's base does to that rulebook (S64): the
// rules it adds, changes and takes away, and what it does to each line the
// rulebook writes on them.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// BaseMove is what moving from one release of a base to another does.
type BaseMove struct {
	// Rules are the lines on the base's rules that change.
	Rules []string
	// Own are the lines on what the move does to the rulebook's own lines.
	Own []string
	// Open are the lines that keep the move from being made: the release over
	// the new base would be refused while they stand.
	Open []string
}

// PlanBaseMove is the move of the rulebook at file, whose lines on its base are
// l, from old, the rules of the release it stands on, to rules, those of the
// release to. A needless line is named and left as it is. say is how a word is
// said.
func PlanBaseMove(file string, l BaseLines, old, rules []model.Rule, to string, say func(string) string) BaseMove {
	var out BaseMove
	changed, _ := ruleChanges(UpgradeInput{Old: old, New: rules, To: to, Say: say}, say)
	out.Rules = append(changed, looseningChanges(old, rules, say)...)

	g := &goneLines{out: &out, rules: rules, to: to, say: say}
	left := l
	left.Take = slices.DeleteFunc(slices.Clone(l.Take), func(k model.Take) bool {
		return g.gone("take", cmp.Or(k.Rule, k.Subject), k.Line, naming(k.Rule, k.Subject))
	})
	left.Skips = slices.DeleteFunc(slices.Clone(l.Skips), func(k model.Skip) bool {
		return g.gone("skip", cmp.Or(k.Rule, k.Subject), k.Line, naming(k.Rule, k.Subject))
	})
	left.Levels = slices.DeleteFunc(slices.Clone(l.Levels), func(k model.PinLevel) bool {
		return k.For != model.LevelForAll && g.gone("level", k.For, k.Line,
			func(r model.Rule) bool { _, ok := levelNames(k, r); return ok })
	})
	left.Changes = slices.DeleteFunc(slices.Clone(l.Changes), func(k model.PinChange) bool {
		return g.gone("change", k.Rule, k.Line, naming(k.Rule, ""))
	})

	_, diffs, err := OverBase(file, left, rules)
	if err != nil {
		out.Open = append(out.Open, say(err.Error()))
		return out
	}
	for _, k := range left.Skips {
		what, ok := retiredLine(rules, naming(k.Rule, k.Subject), to, say)
		if !ok {
			what = "stays"
		}
		out.Own = append(out.Own, baseLineSaid("skip", cmp.Or(k.Rule, k.Subject), k.Line, what, say))
	}
	for _, k := range left.Levels {
		what := "stays"
		if retired, ok := retiredLine(rules, func(r model.Rule) bool { _, ok := levelNames(k, r); return ok }, to, say); ok && k.For != model.LevelForAll {
			what = retired
		} else if needlessLevel(k, rules) {
			what = "needless, since the new base has this level itself: a person can take it out"
		}
		out.Own = append(out.Own, baseLineSaid("level", k.For, k.Line, what, say))
	}
	for _, k := range left.Changes {
		what := "stays"
		if retired, ok := retiredLine(rules, naming(k.Rule, ""), to, say); ok {
			what = retired
		} else if needlessChange(k, rules, diffs) {
			what = "needless, since the new base has this value itself: a person can take it out"
		}
		out.Own = append(out.Own, baseLineSaid("change", k.Rule, k.Line, what, say))
	}
	return out
}

// retiredLine is what is said of a line where every rule it names is retired in
// release to, so it has nothing left to act on; false where one is not.
func retiredLine(rules []model.Rule, names func(model.Rule) bool, to string, say func(string) string) (string, bool) {
	found := false
	var by []string
	for _, r := range rules {
		if !names(r) {
			continue
		}
		if r.Status != model.Retired {
			return "", false
		}
		found = true
		if r.ReplacedBy != "" && !slices.Contains(by, say(string(r.ReplacedBy))) {
			by = append(by, say(string(r.ReplacedBy)))
		}
	}
	what := "its rule is retired in " + say(to)
	if len(by) > 0 {
		what += ", replaced by " + strings.Join(by, ", ")
	}
	return what + ": a person can take it out", found
}

// goneLines records in out the lines that name no rule of release to.
type goneLines struct {
	out   *BaseMove
	rules []model.Rule
	to    string
	say   func(string) string
}

// gone says no rule of the release is one the line names, and where it is so
// records the line as open.
func (g *goneLines) gone(of, name string, line int, names func(model.Rule) bool) bool {
	if slices.ContainsFunc(g.rules, names) {
		return false
	}
	g.out.Open = append(g.out.Open, baseLineSaid(of, name, line,
		"release "+g.say(g.to)+" of the base holds no such rule: take the line out", g.say))
	return true
}

// naming is whether a rule is one a line's rule or subject names.
func naming(rule, subject string) func(model.Rule) bool {
	return func(r model.Rule) bool { return LineNames(r, rule, subject) }
}

func baseLineSaid(of, name string, line int, what string, say func(string) string) string {
	return fmt.Sprintf("%s %s (line %d): %s", of, say(name), line, what)
}

// needlessLevel says every rule k names has k's level in rules already.
func needlessLevel(k model.PinLevel, rules []model.Rule) bool {
	return !slices.ContainsFunc(rules, func(r model.Rule) bool {
		_, ok := levelNames(k, r)
		return ok && r.Level != k.Is
	})
}

// needlessChange says each setting k changes has k's value in rules already.
func needlessChange(k model.PinChange, rules []model.Rule, diffs []BaseDifference) bool {
	r, ok := ruleNamed(rules, k.Rule)
	if !ok {
		return false
	}
	found := false
	for _, d := range diffs {
		if d.Kind != DiffValue || d.Rule != r.ID || k.Tool != "" && (d.Tool != k.Tool || d.Key != k.Key) {
			continue
		}
		if jsonText(d.Was) != jsonText(d.Is) {
			return false
		}
		found = true
	}
	return found
}

// looseningChanges are the lines on what no setting shows of the rules of rules
// that old holds: the sentence, the level and where the rule holds.
func looseningChanges(old, rules []model.Rule, say func(string) string) []string {
	ix := indexRules(old)
	var out []string
	for _, r := range rules {
		was, _ := ix.before(r)
		if was == nil {
			continue
		}
		rule := "rule " + say(string(r.ID)) + ": "
		if was.Level.Rank() != r.Level.Rank() {
			out = append(out, rule+"its level "+levelSaid(was.Level)+" to "+levelSaid(r.Level))
		}
		if !model.SameScope(*was, r) {
			out = append(out, rule+"where it holds changed")
		}
		if !model.SameSentence(*was, r) {
			out = append(out, rule+"its sentence changed")
		}
	}
	return out
}

// levelSaid is how a rule's level is said, "unset" where the release names none.
func levelSaid(l model.Loudness) string {
	return cmp.Or(string(l), "unset")
}
