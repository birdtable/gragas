package coreapi

// What gragas baseline (baseline.go) says of a report: its plan, its check and
// its refusals.

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// shownBy is say with what a screen cannot show escaped: a report's names are
// not trusted.
func shownBy(say func(string) string) func(string) string {
	return func(s string) string { return plugin.Shown(say(s)) }
}

// shownParts is text as say lets its parts be said, then escaped once: an
// escape said again would be another one.
func shownParts(sep, text string, say func(string) string) string {
	return plugin.Shown(saidBy(sep, text, say))
}

// totalOf is how many findings, of how many rules and files, rows hold.
func totalOf(rows []model.BaselineRow) string {
	n, rules, files := 0, map[string]bool{}, map[string]bool{}
	for _, row := range rows {
		n += row.Count
		rules[row.Rule], files[row.Path] = true, true
	}
	return count(n, "finding") + " of " + count(len(rules), "rule") + " in " + count(len(files), "file")
}

// count is n of noun.
func count(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return strconv.Itoa(n) + " " + noun + "s"
}

// grownRefused is the refusal of a report that holds more than the record lets
// in.
func grownRefused(r reportRead, mask func(string) string) error {
	lines := grownLines(r.counted.Grown, mask)
	if len(lines) > 10 {
		lines = append(lines[:10], "and "+strconv.Itoa(len(lines)-10)+" more")
	}
	return &ledgerStop{msg: "the report holds more findings than recorded, so nothing is written: " + strings.Join(lines, "; "),
		wayOn: advise("fix them; --new-rules takes in the findings of rules counted for the first time, and --moved those of a moved file")}
}

func grownLines(grown []project.Growth, mask func(string) string) []string {
	say := shownBy(mask)
	out := make([]string, len(grown))
	for i, g := range grown {
		out[i] = say(g.Rule) + " in " + shownParts("/", g.Path, mask) + ": " + strconv.Itoa(g.Was) + " recorded, " + strconv.Itoa(g.Now) + " now"
	}
	return out
}

// planBaseline is the plan of r for command: nothing to do when the record
// would hold what it holds. The delta names rules and totals, never a file of
// the project: it is what the journal keeps (S13).
func planBaseline(r reportRead, command string, mask func(string) string) model.Plan {
	out := model.Plan{Command: command, Inputs: []model.Input{r.input()}}
	if r.exists && string(r.after) == string(r.data) || !r.exists && len(r.after) == 0 {
		return out
	}
	was, now := byRule(r.have, r.tool), byRule(r.counted.Next, r.tool)
	rules := maps.Clone(was)
	maps.Copy(rules, now)
	var changes []model.Change
	for _, rule := range slices.Sorted(maps.Keys(rules)) {
		if was[rule] != now[rule] {
			changes = append(changes, model.Change{Entity: "baseline:" + r.tool + ":" + rule, Field: "count", Before: strconv.Itoa(was[rule]), After: strconv.Itoa(now[rule])})
		}
	}
	// a moved file changes rows and no total
	record := model.Change{Entity: "baseline:" + r.tool, Field: "record", After: string(apply.DigestBytes(r.after))}
	if r.exists {
		record.Before = string(apply.DigestBytes(r.data))
	}
	out.Delta = model.Delta{Changes: append(changes, record)}
	out.Sections = inBothForms(mask, func(say func(string) string) []model.Section { return baselineSections(r, say) })
	return out
}

// byRule is the findings of tool rows hold, by rule.
func byRule(rows []model.BaselineRow, tool string) map[string]int {
	out := map[string]int{}
	for _, row := range rows {
		if row.Tool == tool {
			out[row.Rule] += row.Count
		}
	}
	return out
}

// rowLines are the first rows, a line for a rule and a file.
func rowLines(rows []model.BaselineRow, mask func(string) string) []string {
	say := shownBy(mask)
	var out []string
	for i, row := range rows {
		if i == maxShownRows {
			return append(out, "and "+strconv.Itoa(len(rows)-i)+" more lines")
		}
		out = append(out, say(row.Rule)+"  "+shownParts("/", row.Path, mask)+"  "+strconv.Itoa(row.Count))
	}
	return out
}

// baselineSections are the sections of r's plan as say lets their words be
// said: the findings of rules of the subject bugs first and apart.
func baselineSections(r reportRead, mask func(string) string) []model.Section {
	say := shownBy(mask)
	var bugs, others []model.BaselineRow
	for _, row := range r.found {
		if r.bugs[row.Rule] {
			bugs = append(bugs, row)
		} else {
			others = append(others, row)
		}
	}
	var out []model.Section
	if len(bugs) > 0 {
		out = append(out, model.Section{Title: "bugs, to fix before they are recorded: " + totalOf(bugs), Lines: rowLines(bugs, mask)})
	}
	if len(others) > 0 {
		out = append(out, model.Section{Title: "the other findings: " + totalOf(others), Lines: rowLines(others, mask)})
	}
	out = append(out, model.Section{Title: "the record", Lines: recordLines(r, say)})
	if r.recorded() && len(r.counted.Added) > 0 {
		extra := map[string]int{}
		for _, g := range r.counted.Added {
			extra[g.Rule] += g.Now - g.Was
		}
		var lines []string
		for _, rule := range slices.Sorted(maps.Keys(extra)) {
			lines = append(lines, say(rule)+": "+count(extra[rule], "finding")+" added")
		}
		out = append(out, model.Section{Title: "added to the record: " + count(len(extra), "rule"), Lines: lines})
	}
	if len(r.unknown) > 0 {
		var lines []string
		for i, name := range r.unknown {
			if i == maxShownUnknown {
				lines = append(lines, "and "+strconv.Itoa(len(r.unknown)-i)+" more")
				break
			}
			lines = append(lines, say(name))
		}
		out = append(out, model.Section{Title: "not counted, no rule states them", Lines: lines})
	}
	if own := ownBaselineLines(r, say); len(own) > 0 {
		out = append(out, model.Section{Title: say(r.tool) + "'s own way to report only what is new (gragas writes none of it)", Lines: own})
	}
	return out
}

// recordLines are what the plan says of the record itself.
func recordLines(r reportRead, say func(string) string) []string {
	out := []string{"the report of " + say(r.tool) + " holds " + totalOf(r.found)}
	if r.counted.Fewer > 0 {
		// a finding that moved is counted here and among the added, so no word on the record's size
		out = append(out, "no longer in the file recorded: "+count(r.counted.Fewer, "finding")+", taken out of the record")
	}
	if r.given > 0 {
		out = append(out, "given an owner, a ticket and an end: "+count(r.given, "rule"))
	}
	return out
}

// ownBaselineLines is how the tool starts on old code, from its plugin's
// manifest: a command a person runs, or a setting they write.
func ownBaselineLines(r reportRead, say func(string) string) []string {
	switch {
	case r.own == nil:
		return nil
	case r.own.Command != nil:
		return []string{"run: " + say(*r.own.Command)}
	case r.own.Setting != nil:
		return []string{"set " + say(r.own.Setting.At) + " to " + say(r.own.Setting.Value) + " in its settings"}
	}
	return nil
}

// checkedSections are what a check of a report says.
func checkedSections(r reportRead, got project.Counted, mask func(string) string) []model.Section {
	say := shownBy(mask)
	switch {
	case len(got.Grown) > 0:
		lines := grownLines(got.Grown, mask)
		if len(lines) > maxShownRows {
			lines = append(lines[:maxShownRows], "and "+strconv.Itoa(len(lines)-maxShownRows)+" more")
		}
		return []model.Section{{Title: "more findings than recorded", Lines: lines}}
	case got.Fewer > 0:
		return []model.Section{{Title: "no more findings than recorded", Lines: []string{
			count(got.Fewer, "finding") + " fewer than recorded: gragas baseline <report> --apply makes the record smaller"}}}
	}
	return []model.Section{{Title: "no more findings than recorded", Lines: []string{"the report of " + say(r.tool) + " holds what is recorded or less"}}}
}
