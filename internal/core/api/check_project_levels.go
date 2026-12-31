package coreapi

// What check says of the pin's lines of level (spec S39): each a person wrote
// is listed and fails nothing, and one for a rule or a subject the release does
// not hold is a finding, as a line of skip or take is.

import (
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// levelChecks is out with the pin's lines of level, judged on today.
func levelChecks(l project.Loaded, rules []model.Rule, today string, out model.ProjectCheck) model.ProjectCheck {
	for _, k := range l.Levels() {
		entity, file := "level of "+model.Shown(k.For), l.PinPath
		if k.Package != "" {
			entity, file = entity+", package "+model.Shown(k.Package), k.File
		}
		switch {
		case len(project.LevelFaults([]model.PinLevel{k}, rules)) > 0:
			out.Findings = append(out.Findings, gateFinding(model.GateOrphanedWaiver, entity, file, k.Line,
				entity+" says nothing: the release holds no such rule",
				"name one the release holds in "+file+", or take the line out"))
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

// waitDays is how many days a rule waits before check names it ahead of the
// others that wait.
const waitDays = 90

// waitChecks is out with the rules that wait by the lock, judged on today: each
// is listed and fails nothing, those that have waited too long first.
func waitChecks(l project.Loaded, today string, out model.ProjectCheck) model.ProjectCheck {
	if l.Records.Lock == nil {
		return out
	}
	var late, rest []string
	// a day that is not one gives no first day, so nothing is late
	day, err := time.Parse(time.DateOnly, today)
	first := ""
	if err == nil {
		first = day.AddDate(0, 0, -waitDays).Format(time.DateOnly)
	}
	for _, w := range l.Records.Lock.Waits {
		line := "waits since " + w.Since + ", " + project.WaitLine(w)
		if w.Since < first {
			late = append(late, "waits more than 90 days, "+strings.TrimPrefix(line, "waits "))
			continue
		}
		rest = append(rest, line)
	}
	out.Exempt = append(append(out.Exempt, late...), rest...)
	return out
}
