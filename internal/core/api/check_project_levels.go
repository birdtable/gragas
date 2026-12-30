package coreapi

// What check says of the pin's lines of level (spec S39): each a person wrote
// is listed and fails nothing, and one for a rule or a subject the release does
// not hold is a finding, as a line of skip or take is.

import (
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// levelChecks is out with the pin's lines of level, judged on today.
func levelChecks(l project.Loaded, rules []model.Rule, today string, out model.ProjectCheck) model.ProjectCheck {
	for _, k := range l.Pin.Levels {
		entity := "level of " + model.Shown(k.For)
		switch {
		case len(project.LevelFaults([]model.PinLevel{k}, rules)) > 0:
			out.Findings = append(out.Findings, gateFinding(model.GateOrphanedWaiver, entity, l.PinPath, k.Line,
				entity+" says nothing: the release holds no such rule",
				"name one the release holds in "+l.PinPath+", or take the line out"))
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
