package coreapi

// The ways out of the old findings the record counts: each counted rule says who
// owns it, in which ticket, and the day or stage by which it is zero. A rule
// that says none, one that is due, and an end put off since the merge base are
// findings. All of it is said only where a rule binds the baselines key.

import (
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// countedRule is a tool and a rule the record counts findings of, and how many.
type countedRule struct {
	tool, rule string
	count      int
}

func countedRules(r project.WeakerRecord) []countedRule {
	var out []countedRule
	at := map[[2]string]int{}
	for _, row := range r.Findings {
		if row.Count <= 0 {
			continue
		}
		i, met := at[[2]string{row.Tool, row.Rule}]
		if !met {
			i = len(out)
			at[[2]string{row.Tool, row.Rule}] = i
			out = append(out, countedRule{tool: row.Tool, rule: row.Rule})
		}
		out[i].count += row.Count
	}
	return out
}

func exitOf(r project.WeakerRecord, of countedRule) (project.Exit, bool) {
	i := slices.IndexFunc(r.Exits, func(e project.Exit) bool { return e.Tool == of.tool && e.Rule == of.rule })
	if i < 0 {
		return project.Exit{}, false
	}
	return r.Exits[i], true
}

// stageOf is where name stands among the stages, -1 where it is none of them.
func stageOf(s *project.Stages, name string) int {
	if s == nil {
		return -1
	}
	return slices.Index(s.Names, name)
}

// exitFinding adds a finding of the rule that binds the baselines key.
func (c *placedCheck) exitFinding(file, name, msg, fix string) {
	f := ruleFinding(c.counts.rule, gateFinding(model.GateToolConfig, name, file, 0, msg, fix))
	f.New = true
	c.out.Findings = append(c.out.Findings, f)
}

// dueExits says of each rule the record counts that it has no way out, or one
// whose end has come today.
func (c *placedCheck) dueExits(file string, r project.WeakerRecord) {
	if c.counts.rule == "" {
		return
	}
	today := dateOf(c.ask.Today)
	undated := false
	for _, of := range countedRules(r) {
		name := "record " + c.say(of.rule)
		held := file + " counts " + strconv.Itoa(of.count) + " of " + c.say(of.rule) + " in " + c.say(of.tool)
		e, has := exitOf(r, of)
		if !has {
			c.exitFinding(file, name, held+" and says no owner, ticket and end for them",
				"add to "+file+` the line {"format":2,"kind":"findings-exit","owner":"<who>","rule":"`+c.say(of.rule)+
					`","ticket":"<owner/repo#N>","tool":"`+c.say(of.tool)+`","zero_by":"<YYYY-MM-DD or a stage>"} with your own owner, ticket and end`)
			continue
		}
		const fix = "fix what is counted and run gragas baseline; a rule that cannot end by then takes a skip line of the pin"
		owned := "; " + c.say(e.Owner) + " owns them, in " + c.say(e.Ticket)
		if fault := project.ExitFault(e, r.Stages); fault != "" {
			c.exitFinding(file, name, held+" with an end that is none: "+c.say(fault), "write a day, or a stage of the record's stages line, in "+file)
			continue
		}
		switch at := stageOf(r.Stages, e.ZeroBy); {
		case at >= 0 && stageOf(r.Stages, r.Stages.Now) >= at:
			c.exitFinding(file, name, held+", to be zero by the stage "+c.say(e.ZeroBy)+", which the project is at or past"+owned, fix)
		case at >= 0:
		case today == "":
			undated = true
		case e.ZeroBy <= today:
			c.exitFinding(file, name, held+", to be zero by "+e.ZeroBy+", which has come"+owned, fix)
		}
	}
	if undated {
		msg := "whether a count of old findings in " + file + " is past its day was not checked: today's date is not known"
		c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: audit.Unjudged(audit.KeyBaselines, msg).String(), Counted: c.counts.must})
	}
}

// putOff holds the ways out to those of the merge base's record: no end of a
// rule still counted gets later, and no stage of one moves. Another owner or
// ticket is listed and fails nothing.
func (c *placedCheck) putOff(file string, base, now project.WeakerRecord) {
	if c.counts.rule == "" {
		return
	}
	const back = " as it was at the merge base; a rule that cannot end by then takes a skip line of the pin"
	staged := false
	for _, of := range countedRules(now) {
		was, had := exitOf(base, of)
		e, has := exitOf(now, of)
		if !had || !has {
			staged = staged || has && stageOf(now.Stages, e.ZeroBy) >= 0
			continue
		}
		staged = staged || stageOf(base.Stages, was.ZeroBy) >= 0 || stageOf(now.Stages, e.ZeroBy) >= 0
		name := "record " + c.say(of.rule)
		said := file + " says " + c.say(of.rule) + " of " + c.say(of.tool)
		if later(was.ZeroBy, e.ZeroBy, now.Stages) {
			c.exitFinding(file, name, said+" is zero by "+c.say(e.ZeroBy)+", where the merge base said "+c.say(was.ZeroBy),
				"put zero_by in "+file+back)
		}
		if was.Owner != e.Owner || was.Ticket != e.Ticket {
			f := gateFinding(model.GateToolConfig, name, file, 0, said+" is owned by "+c.say(e.Owner)+" in "+c.say(e.Ticket)+
				", where the merge base said "+c.say(was.Owner)+" in "+c.say(was.Ticket), "")
			f.Advisory = true
			c.out.Findings = append(c.out.Findings, f)
		}
	}
	if staged && base.Stages != nil {
		c.stagesMoved(file, *base.Stages, now.Stages, "put the stages line of "+file+back)
	}
}

// later says whether the end now is not held by the end was: a later day, a
// later stage, or a day for a stage and the other way round.
func later(was, now string, stages *project.Stages) bool {
	a, b := stageOf(stages, was), stageOf(stages, now)
	switch {
	case was == now:
		return false
	case a >= 0 && b >= 0:
		return b > a
	case project.IsDayShaped(was) && project.IsDayShaped(now):
		return now > was
	}
	return true
}

// stagesMoved adds a finding where the stages no longer hold what was said: the
// line gone, a stage taken out or moved, or the stage the project is in set back.
func (c *placedCheck) stagesMoved(file string, was project.Stages, now *project.Stages, fix string) {
	if now == nil {
		c.exitFinding(file, "record stages", file+" no longer says the stages, which a count of old findings ends by", fix)
		return
	}
	last := -1
	for _, name := range was.Names {
		at := stageOf(now, name)
		if at <= last {
			c.exitFinding(file, "record stages", file+" no longer has the stage "+c.say(name)+" where the merge base had it", fix)
			return
		}
		last = at
	}
	if stageOf(now, now.Now) < stageOf(now, was.Now) {
		c.exitFinding(file, "record stages", file+" says the project is at the stage "+c.say(now.Now)+", before "+c.say(was.Now)+" of the merge base", fix)
	}
}
