package coreapi

// What check says of a line of change beside what it changes (spec S39, S71):
// a rule the release retired or lacks, a was the release does not hold, and a
// question an upgrade left open.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// wasChecks adds to out what each line of l's change says of itself under
// rules: its words as mask has them said.
func wasChecks(l project.Loaded, rules []model.Rule, mask func(string) string, out model.ProjectCheck) (model.ProjectCheck, error) {
	var asked []model.LockAsked
	if l.Records.Lock != nil {
		asked = l.Records.Lock.Asked
	}
	for _, k := range l.Pin.Changes {
		entity := "change of " + mask(k.Rule)
		finding := func(kind model.GateKind, msg, fix string) {
			out.Findings = append(out.Findings, gateFinding(kind, entity, l.PinPath, k.Line, msg, fix))
		}
		id, held := ruleNamed(rules, k.Rule)
		switch {
		case !held:
			finding(model.GateOrphanedWaiver, entity+" changes nothing: the release holds no rule with that id",
				"name one the release holds in "+l.PinPath+", or take the line out")
			continue
		case slices.ContainsFunc(rules, func(r model.Rule) bool { return r.ID == id && r.Status == model.Retired }):
			out.Exempt = append(out.Exempt, entity+": redundant, as the rule is retired")
			continue
		case k.Was == nil:
			continue
		}
		tool, key, value, ok := project.ReleaseValue(rules, k)
		if !ok {
			continue
		}
		var said [3]string
		for i, v := range []any{k.Was, value, k.Value} {
			var err error
			if said[i], err = valueSaid(v); err != nil {
				return out, fmt.Errorf("a value of %s cannot be said: %w", key, err)
			}
		}
		was, now, mine := said[0], said[1], said[2]
		switch {
		case was == now:
		case slices.Contains(asked, model.LockAsked{Tool: tool, Key: key, Was: was}):
			out.Exempt = append(out.Exempt, entity+": the question is open: the rulebook's value was "+mask(was)+" and is "+mask(now)+
				", and the project's "+mask(mine)+" holds: take was out of the line to keep it, or take the line out to follow")
		default:
			finding(model.GateExemption, entity+" has was "+mask(was)+", and the rulebook's value is "+mask(now)+": was is gragas's to write",
				"take was out of the line in "+l.PinPath)
		}
	}
	return out, nil
}
