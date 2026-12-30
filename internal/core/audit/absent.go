package audit

import (
	"fmt"
	"slices"
	"strings"
)

// noConfigFor starts the names looked for in a finding of a config that is not
// there.
const noConfigFor = ": check looks for "

// atTheRoot is where a config of the whole repository is looked for.
const atTheRoot = "at the root of the repository"

// AndPackages ends where the root's config was looked for, when a package with
// none of its own is held to it: its folder was looked in too. A package with a
// config of its own is not held to it, so the words name no other.
const AndPackages = " and in the folder of each package held to it"

// oneRule counts a fold of a single rule.
const oneRule = "1 rule is not held"

// OfOneRule says the finding of a config that is not there holds one rule.
func (f Finding) OfOneRule() bool {
	return f.Absent() && strings.Contains(f.Missing, ", so "+oneRule+": ")
}

// Absent says f is the one finding of a config that is not there. The file is
// left out of the match, since a folder may be put on it after.
func (f Finding) Absent() bool {
	return f.Key == "" && strings.HasPrefix(f.Missing, "there is no ") && strings.Contains(f.Missing, noConfigFor)
}

// placedGone follows the name of a gone file gragas places, in the one finding
// of the rules nothing holds with it gone.
const placedGone = ", which gragas places, so "

// Unheld is the rules a finding of a gone placed file holds, as its words end:
// "2 rules are not held: ..."; "" for any other finding.
func (f Finding) Unheld() string {
	if _, rules, ok := strings.Cut(f.Missing, placedGone); ok && f.Key == "" {
		return rules
	}
	return ""
}

// FoldGone is FoldAbsent for a gone file that gragas places, which no tool
// looks for by itself.
func FoldGone(findings []Finding, file string, soft func(Finding) bool) []Finding {
	return fold(findings, 0, file, soft, func(rules string) string {
		return "there is no " + file + placedGone + rules
	})
}

// FoldAbsent makes one finding of those from start on that say file is not
// there: the file is one thing to add. names are the names looked for and where
// is the folder, both as they are shown. It names a rule that fails the run
// where one of them does, and the key of each rule. A finding that says
// anything else of the file is left as it is.
func FoldAbsent(findings []Finding, start int, file string, names []string, where string, soft func(Finding) bool) []Finding {
	return fold(findings, start, file, soft, func(rules string) string {
		return fmt.Sprintf("there is no %s%s%s %s, so %s", file, noConfigFor, strings.Join(names, " or "), where, rules)
	})
}

func fold(findings []Finding, start int, file string, soft func(Finding) bool, say func(rules string) string) []Finding {
	var said, rules []string
	var rep Finding
	kept := findings[:start:start]
	at := -1
	for _, f := range findings[start:] {
		if f.File != file || !strings.HasPrefix(f.Missing, "there is no "+file) {
			kept = append(kept, f)
			continue
		}
		if at < 0 {
			at, rep = len(kept), f
		} else if soft(rep) && !soft(f) {
			rep = f
		}
		if one := f.Rule + " (" + f.Key + ")"; !slices.Contains(said, one) {
			said = append(said, one)
		}
		if !slices.Contains(rules, f.Rule) {
			rules = append(rules, f.Rule)
		}
	}
	if at < 0 {
		return findings
	}
	count := fmt.Sprintf("%d rules are not held", len(rules))
	if len(rules) == 1 {
		count = oneRule
	}
	rep.Key = ""
	rep.Missing = say(count + ": " + strings.Join(said, ", "))
	return slices.Insert(kept, at, rep)
}

// LeaveSkipped takes out of the findings from start on those of a rule that
// skipped says yes to; a nil skipped says it of none. It goes before a fold of
// them into one, which would name the rule, or be dropped with it.
func (res *Result) LeaveSkipped(start int, skipped func(rule string) bool) {
	if skipped == nil {
		return
	}
	left := slices.DeleteFunc(res.Findings[start:], func(f Finding) bool { return skipped(f.Rule) })
	res.Findings = res.Findings[:start+len(left)]
}

// foldAbsent folds what src's missing config made. A tool whose rules are files
// of the project has none, since what it lacks is no config.
func (res *Result) foldAbsent(start int, in Input, src Source, bs []Binding) {
	c := find(in.Repo, src)
	if c.Present || c.Unread != "" || c.File == "" || byPath(src.Kind) || src.Project {
		return
	}
	where := atTheRoot
	if in.Dir != "" {
		where = "in " + in.show(in.Dir)
	}
	if in.Packages {
		where += AndPackages
	}
	res.Findings = FoldAbsent(res.Findings, start, c.File, src.Files, where, func(f Finding) bool {
		return slices.ContainsFunc(bs, func(b Binding) bool { return b.Rule == f.Rule && b.Key == f.Key && b.Soft })
	})
}
