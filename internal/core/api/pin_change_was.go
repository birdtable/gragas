package coreapi

// What check says of a line of change beside what it changes (spec S39, S71):
// a rule the release retired or lacks, a was the release does not hold, and a
// question an upgrade left open.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// wasChecks adds to out what each line of l's change says of itself under
// rules: its words as mask has them said.
func wasChecks(l project.Loaded, rules []model.Rule, mask func(string) string, out model.ProjectCheck) (model.ProjectCheck, error) {
	asked := l.Records.Lock.AskedRows()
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
			if k.By == nil { // claimChecks has said what a claim of it does
				out.Exempt = append(out.Exempt, entity+": redundant, as the rule is retired")
			}
			continue
		}
		if k.Was == nil {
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
		case openedAt(asked, id, k):
			out.Exempt = append(out.Exempt, entity+": the question is open: the rulebook's value was "+mask(was)+" and is "+mask(now)+
				", and the project's "+mask(mine)+" holds")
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

// openedAt says whether the lock holds a question about the words of rule open,
// and the line k says it replaced the value the question holds.
func openedAt(asked []model.LockAsked, rule model.RuleID, k model.PinChange) bool {
	open, ok := project.AskedState(asked, rule, k)
	return ok && open.Was != nil && project.SameValue(open.Was, k.Was)
}

// wordsChecks adds to out a finding for each line of l's change whose
// was_words is not what rules say of its rule, and says which are left open by
// a question. p reads the release's examples.
func wordsChecks(p port.Ports, l project.Loaded, rules []model.Rule, mask func(string) string, out model.ProjectCheck) (model.ProjectCheck, error) {
	var asked []model.LockAsked
	if l.Records.Lock != nil {
		asked = l.Records.Lock.Asked
	}
	examples, err := exampleDigests(p, projectExamples(l), rules, l.Pin.Changes)
	if err != nil {
		return out, err
	}
	for _, k := range l.Pin.Changes {
		id, held := ruleNamed(rules, k.Rule)
		if !held || k.WasWords == nil {
			continue
		}
		entity := "change of " + mask(k.Rule)
		now := project.ReleaseWords(rules, k, examples[id])
		if now != nil && *k.WasWords == *now {
			continue
		}
		if open, ok := project.AskedState(asked, id, k); ok && open.Words != nil && *k.WasWords == *open.Words {
			out.Exempt = append(out.Exempt, entity+": the question is open: the rulebook moved what the project's words replace, and the project's words hold")
			continue
		}
		out.Findings = append(out.Findings, gateFinding(model.GateExemption, entity, l.PinPath, k.Line,
			entity+" has a was_words that is not what the rulebook says: was_words is gragas's to write",
			"take was_words out of the line in "+l.PinPath))
	}
	return out, nil
}
