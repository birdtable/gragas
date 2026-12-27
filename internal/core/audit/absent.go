package audit

import (
	"fmt"
	"slices"
	"strings"
)

// noConfigFor starts what a finding of a config that is not there says.
const noConfigFor = ": check looks for "

// Absent says f is the one finding of a config that is not there.
func (f Finding) Absent() bool {
	return f.Key == "" && strings.HasPrefix(f.Missing, "there is no ") && strings.Contains(f.Missing, noConfigFor)
}

// foldAbsent makes one finding of those from start on that src's missing
// config made: the file is one thing to add. A tool whose rules are files of the
// project has none, since what it lacks is no config. It names a rule that fails the
// run where one of them does, the places looked in and the key of each rule.
func (res *Result) foldAbsent(start int, in Input, src Source, bs []Binding) {
	c := find(in.Repo, src)
	if c.Present || c.Unread != "" || c.File == "" || byPath(src.Kind) || src.Project {
		return
	}
	soft := func(f Finding) bool {
		return slices.ContainsFunc(bs, func(b Binding) bool { return b.Rule == f.Rule && b.Key == f.Key && b.Soft })
	}
	var said []string
	var rules []string
	var rep Finding
	kept := res.Findings[:start:start]
	at := -1
	for _, f := range res.Findings[start:] {
		if f.Tool != src.Tool || f.File != c.File {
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
		return
	}
	where := "at the root of the repository"
	if in.Dir != "" {
		where = "in " + in.show(in.Dir)
	}
	count := fmt.Sprintf("%d rules are not set", len(rules))
	if len(rules) == 1 {
		count = "1 rule is not set"
	}
	rep.Key = ""
	rep.Missing = fmt.Sprintf("there is no %s%s%s %s, so %s: %s",
		c.File, noConfigFor, strings.Join(src.Files, " or "), where, count, strings.Join(said, ", "))
	res.Findings = slices.Insert(kept, at, rep)
}
