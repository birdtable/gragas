package coreapi

// What check says of the pin's lines of level (spec S39): each a person wrote
// is listed and fails nothing, and one for a rule or a subject the release does
// not hold is a finding, as a line of skip or take is.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// levelChecks is out with the pin's lines of level, judged on today.
func levelChecks(l project.Loaded, rules []model.Rule, today string, out model.ProjectCheck) model.ProjectCheck {
	current := project.CurrentIDs(rules)
	for _, k := range l.Levels() {
		named := k.For
		// a rule is said under the number it has now, beside the one written
		if id, ofRule := strings.CutPrefix(k.For, "rule:"); ofRule && current(id) != id {
			named = "rule:" + current(id) + " (written " + id + ")"
		}
		entity, file := "level of "+model.Shown(named), l.PinPath
		if k.Package != "" {
			entity, file = entity+", package "+model.Shown(k.Package), k.File
		}
		switch {
		case len(project.LevelFaults([]model.PinLevel{k}, rules)) > 0:
			fix := "name one the release holds in " + file + ", or take the line out"
			if id, ofRule := strings.CutPrefix(k.For, "rule:"); ofRule {
				if other := project.OtherForm(rules, id); other != "" {
					fix = "write it rule:" + other + " in " + file
				}
			}
			out.Findings = append(out.Findings, gateFinding(model.GateOrphanedWaiver, entity, file, k.Line,
				entity+" says nothing: the release holds no such rule", fix))
		case k.Until != "" && today == "":
			out.Exempt = append(out.Exempt, entity+": its last day is not judged, as no day is known, so it holds nothing")
		case k.Until != "" && k.Until < today:
			out.Exempt = append(out.Exempt, entity+": ended on "+k.Until+", so it holds no more")
		default:
			stands := leftOutAsItStands(model.Skip{In: k.In, Reason: k.Reason, Until: k.Until})
			out.Exempt = append(out.Exempt, entity+": at "+string(k.Is)+strings.TrimPrefix(stands, "left out"))
		}
	}
	return out
}

// levelsSaid are levelsSaid of the project with its packages' pins read, so a
// package's line is said where it holds, as a build has it.
func (r *projectRead) levelsSaid(ctx context.Context, book model.Book, named map[model.RuleID]bool) []string {
	_, packages, err := readUnits(ctx, r.p, r.l, r.ask, book)
	if err != nil {
		return []string{"the levels were not read: " + err.Error()}
	}
	l := r.l
	l.Packages = packages
	return levelsSaid(l, book, dateOf(r.ask.Today), named, func(s string) string { return textSaid(r.names, s) })
}

// levelsSaid are the sentences explain says of the rules named: how loud each
// is by the lines of level and those of the lock's waiting rules, as a build
// has them, and by which line.
func levelsSaid(l project.Loaded, book model.Book, day string, named map[model.RuleID]bool, say func(string) string) []string {
	waits := l.Records.Lock.WaitRows()
	levels := project.WaitingLevels(l.Levels(), waits, day)
	var out []string
	for _, rule := range book.Rules {
		if !named[rule.ID] {
			continue
		}
		for _, s := range project.LevelsSaid(levels, rule, day) {
			k := s.Line
			line := string(rule.ID) + " is at " + string(k.Is)
			if s.At != "" {
				line += " in " + model.Shown(s.At)
			}
			if k.Waiting && k.Line == 0 {
				out = append(out, line+" while it waits, by the lock")
				continue
			}
			line += whoseLine(l, k)
			if k.Reason != "" {
				line += ": " + say(k.Reason)
			}
			out = append(out, line)
		}
	}
	return out
}

// waitDays is how many days a rule waits before check names it ahead of the
// others that wait.
const waitDays = 90

// waitsSaid are the rows of the rules that wait, judged on today: each
// waiting longer than 90 days stands first.
func waitsSaid(waits []model.LockWait, today string) []string {
	var late, rest []string
	// a day that is not one gives no first day, so nothing is late
	day, err := time.Parse(time.DateOnly, today)
	first := ""
	if err == nil {
		first = day.AddDate(0, 0, -waitDays).Format(time.DateOnly)
	}
	for _, w := range waits {
		line := "waits since " + w.Since + ", " + project.WaitLine(w)
		if w.Since < first {
			late = append(late, "waits more than 90 days, "+strings.TrimPrefix(line, "waits "))
			continue
		}
		rest = append(rest, line)
	}
	return append(late, rest...)
}

// whoseLine says which line has a rule at its level: one of a pin, or the
// rulebook's own on its base.
func whoseLine(l project.Loaded, k model.PinLevel) string {
	if k.OfBook {
		return " by its rulebook's line on its base"
	}
	file := l.PinPath
	if k.File != "" {
		file = k.File
	}
	return fmt.Sprintf(" by the line of level for %s (%s line %d)", model.Shown(k.For), file, k.Line)
}
