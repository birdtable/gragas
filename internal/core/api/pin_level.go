package coreapi

// How loud the pin's lines of level have the rules of a project's build (spec
// S39): report and warn are handed to build as level, error as the severity of
// the entry, and compare is handed the entries as that decides them. A line that
// names a trial rule at error lifts its trial as well.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// levelLines are the pin's lines of level, the rules it waits on, and the day
// both are judged on.
type levelLines struct {
	written []model.PinLevel
	waits   []model.LockWait
	day     string
}

// keptOut is what the pin keeps out of packages: the rules its lines of skip
// leave out, and those parted between the folders.
type keptOut struct {
	leftOut []plugin.RuleLeftOut
	parted  parts
}

// levelled is packages, their parted rules parted, with each entry the pin has
// at error raised to it, the rows build is handed for report and warn, their
// folders from the repository's root, and what neither can say, from the
// project's. folder is the project's, and a package's folder counts from the
// repository's root. A line says something of an entry only through a rule
// that is in force in its package: one left out of it moves no other rule.
func levelled(book model.Book, folder string, pin levelLines, kept keptOut,
	packages []plugin.BuildPackage,
) (out []plugin.BuildPackage, rows []plugin.RuleLevel, unsaid []project.Levelled) {
	packages = kept.parted.apply(packages)
	rows = []plugin.RuleLevel{}
	day := pin.day
	levels := project.WaitingLevels(pin.written, pin.waits, day)
	if len(levels) == 0 && !slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return r.Level != "" }) {
		return packages, rows, nil
	}
	if folder == "." {
		folder = ""
	}
	at := make([]string, len(packages))
	for i, pkg := range packages {
		at[i] = strings.TrimPrefix(strings.TrimPrefix(pkg.Folder, folder), "/")
	}
	said, unsaid := project.LevelRows(levels, book.Rules, day, at)
	out = slices.Clone(packages)
	for _, row := range said {
		if row.Is == model.LoudError {
			continue
		}
		folders := make([]string, len(row.In))
		for i, in := range row.In {
			folders[i] = path.Join(folder, in)
		}
		rows = append(rows, plugin.RuleLevel{Rule: string(row.Rule), Level: plugin.LevelWord(row.Is), Folders: folders})
	}
	rules := map[string]model.Rule{}
	for _, r := range book.Rules {
		rules[string(r.ID)] = r
	}
	for i := range out {
		out[i].Entries = withSeverity(out[i].Entries, plugin.SeverityError, func(held []string) bool {
			return slices.ContainsFunc(held, func(id string) bool {
				k, ok := project.LevelAt(levels, rules[id], day, at[i])
				return ok && k.Is == model.LoudError && !leftOutOf(kept.leftOut, out[i].Folder, id)
			})
		})
	}
	inForce := withoutLeftOut(out, kept.leftOut)
	for _, row := range said {
		if row.Is != model.LoudError {
			continue
		}
		if below := belowPackages(row, at, inForce); len(below) > 0 {
			unsaid = append(unsaid, project.Levelled{Rule: row.Rule, Is: row.Is, In: below})
		}
	}
	lifts := func(rule, place string) bool {
		return rules[rule].Status == model.Trial && project.LiftsTrial(pin.written, levels, rules[rule], day, place)
	}
	for i := range out {
		liftTrials(out[i].Entries, func(rule string) bool { return lifts(rule, at[i]) && !leftOutOf(kept.leftOut, out[i].Folder, rule) })
	}
	return out, rows, unliftedBelow(pin.written, book.Rules, at, withoutLeftOut(out, kept.leftOut), lifts, unsaid)
}

// liftTrials takes the trial mark off each entry at error that has a rule lifts
// says so of. An entry is marked only where all its rules are on trial, so one
// rule lifted lifts it.
func liftTrials(entries []plugin.BuildEntry, lifts func(rule string) bool) {
	for i, e := range entries {
		if e.Trial && e.Severity != nil && slices.ContainsFunc(e.Rules, lifts) {
			entries[i].Trial = false
		}
	}
}

// unliftedBelow is unsaid with each folder inside a package where a line lifts
// a rule's trial and the package's entry keeps it: a mark, like a severity, is
// of a whole package's entry. A line for all at error hides such a folder from
// the rows, so the lines are asked for it.
func unliftedBelow(written []model.PinLevel, rules []model.Rule, at []string, packages []plugin.BuildPackage,
	lifts func(rule, place string) bool, unsaid []project.Levelled,
) []project.Levelled {
	var places []string
	for _, k := range written {
		places = append(places, k.In...)
	}
	slices.Sort(places)
	places = slices.Compact(places)
	for _, r := range rules {
		var below []string
		for _, p := range places {
			if !slices.Contains(at, p) && lifts(string(r.ID), p) && onTrialIn(packages, packageHolding(p, at), string(r.ID)) && !alreadyUnsaid(unsaid, r.ID, p) {
				below = append(below, p)
			}
		}
		if len(below) > 0 {
			unsaid = append(unsaid, project.Levelled{Rule: r.ID, Is: model.LoudError, In: below})
		}
	}
	return unsaid
}

func onTrialIn(packages []plugin.BuildPackage, holder int, rule string) bool {
	return holder >= 0 && slices.ContainsFunc(packages[holder].Entries, func(e plugin.BuildEntry) bool {
		return e.Trial && slices.Contains(e.Rules, rule)
	})
}

func alreadyUnsaid(unsaid []project.Levelled, rule model.RuleID, place string) bool {
	return slices.ContainsFunc(unsaid, func(u project.Levelled) bool {
		return u.Rule == rule && u.Is == model.LoudError && slices.Contains(u.In, place)
	})
}

// packageHolding is the package of at that holds place, the narrowest, -1 for none.
func packageHolding(place string, at []string) int {
	holder := -1
	for i, dir := range at {
		if (dir == "" || strings.HasPrefix(place, dir+"/")) && (holder < 0 || len(dir) > len(at[holder])) {
			holder = i
		}
	}
	return holder
}

// belowPackages is the places of row, a row of error, that are folders inside a
// package where an entry of its rule stays below error: a severity is said of a
// whole package's entry.
func belowPackages(row project.Levelled, at []string, packages []plugin.BuildPackage) []string {
	var below []string
	for _, p := range row.In {
		if slices.Contains(at, p) {
			continue
		}
		holder := packageHolding(p, at)
		if holder >= 0 && slices.ContainsFunc(packages[holder].Entries, func(e plugin.BuildEntry) bool {
			return slices.Contains(e.Rules, string(row.Rule)) && e.Severity != nil && *e.Severity != plugin.SeverityError
		}) {
			below = append(below, p)
		}
	}
	return below
}

// withSeverity is entries with severity on each that is on and whose rules
// takes says so of.
func withSeverity(entries []plugin.BuildEntry, severity plugin.Severity, takes func(rules []string) bool) []plugin.BuildEntry {
	out := slices.Clone(entries)
	for i, e := range out {
		if e.Severity != nil && takes(e.Rules) {
			s := severity
			out[i].Severity = &s
		}
	}
	return out
}

// asCompared is packages as compare is handed them: asDecided, of the rules
// none of leftOut keeps out.
func asCompared(packages []plugin.BuildPackage, rows []plugin.RuleLevel, leftOut []plugin.RuleLeftOut) []plugin.BuildPackage {
	return asDecided(withoutLeftOut(packages, leftOut), rows)
}

// asDecided is packages as compare is handed them under rows: a rule at report
// is not among them, and an entry whose every rule is at warn is a warning. It
// is for packages that levelled has raised.
func asDecided(packages []plugin.BuildPackage, rows []plugin.RuleLevel) []plugin.BuildPackage {
	var report []plugin.RuleLeftOut
	for _, row := range rows {
		if row.Level == plugin.LevelWordReport {
			report = append(report, plugin.RuleLeftOut{Rule: row.Rule, Folders: row.Folders})
		}
	}
	out := withoutLeftOut(packages, report)
	for i := range out {
		folder := out[i].Folder
		warned := func(rule string) bool {
			return slices.ContainsFunc(rows, func(row plugin.RuleLevel) bool {
				return row.Level == plugin.LevelWordWarn && row.Rule == rule && covers(row.Folders, folder)
			})
		}
		out[i].Entries = withSeverity(out[i].Entries, plugin.SeverityWarning, func(rules []string) bool {
			return len(rules) > 0 && !slices.ContainsFunc(rules, func(r string) bool { return !warned(r) })
		})
	}
	return out
}

// covers says whether a row's folders, each with what is below it, hold folder;
// no folder is the whole project.
func covers(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool {
		return folder == f || strings.HasPrefix(folder, f+"/")
	})
}
