package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// SkipMiss is why a skip line does not leave a finding out; empty when it does.
type SkipMiss string

// The reasons a line does not.
const (
	SkipEnded     SkipMiss = "which has ended"
	SkipNoDay     SkipMiss = "whose until cannot be judged: no date is known"
	SkipOtherRule SkipMiss = "which is of another rule"
	SkipOtherPath SkipMiss = "which covers another path"
)

// SkipMisses says why s does not leave out a finding of rule in file on the
// day today (YYYY-MM-DD), or nothing when it does. The rule is matched by its
// id alone. file is relative to the project's root and slash-separated; a
// finding seen in no file gives "", which only a skip of the whole project
// clears. A skip with no until needs no date.
func SkipMisses(s model.Skip, rule model.RuleID, file, today string) SkipMiss {
	switch {
	case s.Lift:
		return SkipOtherRule
	case len(s.Except) > 0 && (file == "" || slices.ContainsFunc(s.Except, func(folder string) bool { return below(folder, file) })):
		return SkipOtherPath
	case s.Until != "" && !isDate(today):
		return SkipNoDay
	case s.Until != "" && s.Until < today:
		return SkipEnded
	case s.Rule == "" || s.Rule != string(rule):
		// a line of a tag is of no rule, a finding that names none included
		return SkipOtherRule
	case len(s.In) > 0 && !slices.ContainsFunc(s.In, func(folder string) bool {
		return file == folder || strings.HasPrefix(file, folder+"/")
	}):
		return SkipOtherPath
	}
	return ""
}

// SkippedAt says whether a skip of rule names file in its in, and nothing but
// it: no folder above it. It is for a finding about a file that runs or skips
// a check, which a wider skip does not speak of. Only a line with until counts:
// such a finding is excused with a last day, a reason and an owner alone.
func SkippedAt(skips []model.Skip, rule model.RuleID, file, today string) bool {
	return slices.ContainsFunc(skips, func(s model.Skip) bool {
		return s.Until != "" && slices.Contains(s.In, file) && SkipMisses(s, rule, file, today) == ""
	})
}

// SkipsByRuleID is skips with each rule written by an alias named by the id it
// has now, which is what the matchers hold. A name no rule carries stays.
func SkipsByRuleID(skips []model.Skip, rules []model.Rule) []model.Skip {
	out := slices.Clone(skips)
	for i := range out {
		if out[i].Rule == "" {
			continue
		}
		if r, ok := ruleNamed(rules, string(out[i].Rule)); ok {
			out[i].Rule = string(r.ID)
		}
	}
	return out
}

// LineSkips is SkipsByRuleID with, after each line of a subject, the lines of
// the rules it leaves out under take (BySubject), in place of any that stood
// there: what asks a skip by its rule's id reads these.
func LineSkips(take []model.Take, skips []model.Skip, rules []model.Rule) []model.Skip {
	out := []model.Skip{}
	for _, k := range SkipsByRuleID(skips, rules) {
		if BySubject(k) {
			continue
		}
		out = append(out, k)
		if OfSubject(k) {
			out = append(out, bySubject(take, k, rules)...)
		}
	}
	return lifted(out)
}
