package audit

import (
	"fmt"
	"slices"
	"strings"
)

// offRow is a finding of an exception that turns its binding off for the paths
// where names. soft says its rule fails no run.
type offRow struct {
	finding Finding
	where   string
	soft    bool
}

// foldOff makes one finding of the rules that exceptions turn off for the same
// paths: a folder a tool is told to ignore is one thing to put right. It names
// a rule that fails the run where one of them does, so the one finding fails
// as they did, and it names no key, which marks it as several. A waived rule
// has its own row and is none of them.
func (res *Result) foldOff() {
	rows := res.off
	res.off = nil
	for len(rows) > 0 {
		var same []offRow
		same, rows = splitAlike(rows)
		res.fold(same)
	}
}

// splitAlike are the rows of the first one's tool, file and paths, and the rest.
func splitAlike(rows []offRow) (same, rest []offRow) {
	first := rows[0]
	for _, r := range rows {
		if r.where == first.where && r.finding.Tool == first.finding.Tool && r.finding.File == first.finding.File {
			same = append(same, r)
		} else {
			rest = append(rest, r)
		}
	}
	return same, rest
}

// fold puts one finding in the place of those of same, where they are of more
// than one rule.
func (res *Result) fold(same []offRow) {
	var rules []string
	rep := same[0]
	for _, r := range same {
		if !slices.Contains(rules, r.finding.Rule) {
			rules = append(rules, r.finding.Rule)
		}
		if rep.soft && !r.soft {
			rep = r
		}
	}
	if len(rules) < 2 {
		return
	}
	one := rep.finding
	one.Key = ""
	one.Missing = fmt.Sprintf("%d rules are off %s: %s", len(rules), same[0].where, strings.Join(rules, ", "))
	at := slices.Index(res.Findings, same[0].finding)
	for _, r := range same {
		if j := slices.Index(res.Findings, r.finding); j >= 0 {
			res.Findings = slices.Delete(res.Findings, j, j+1)
		}
	}
	res.Findings = slices.Insert(res.Findings, at, one)
}
