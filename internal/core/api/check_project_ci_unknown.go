package coreapi

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// unknownMust counts the must rules of ids, those the CI look could not say a
// CI job runs: each once, and none that out already counts as not checked for
// want of a plugin in the release or as not for this project's parts.
func unknownMust(out model.ProjectCheck, ids []model.RuleID) int {
	open := map[model.RuleID]bool{}
	for _, id := range ids {
		open[id] = true
	}
	for _, n := range out.NotChecked {
		if n.Left == nil {
			continue
		}
		for _, id := range n.Left.MustRules {
			delete(open, id)
		}
	}
	return len(open)
}

// missingStep is the finding of a tool whose command no CI step runs, with why
// none was found.
func missingStep(mask func(string) string, tool, command string, open []model.RuleID, seen ciSeen, called project.CICalled) model.GateFinding {
	why := "no file it is looked for in is there"
	switch {
	case seen.fault != "":
		why = seen.fault
	case called.Why != "":
		why = "the call " + strconv.Quote(shownWiring(mask, called.Call)) + " is not followed: " + called.Why
	case len(seen.why) > 0:
		why = strings.Join(seen.why, "; ")
	case len(seen.read) > 0:
		why = "not run by " + strings.Join(seen.read, ", ")
	}
	shown := shownWiring(mask, command)
	add := "add the step to your CI: " + shown
	if seen.spoiled != "" && called.Why == "" {
		add = mask(seen.spoiled)
	}
	return gateFinding(model.GateWiringMissing, "the CI step of "+mask(tool), "", 0,
		mask(tool)+" holds "+joinRules(open)+", and no CI step runs "+strconv.Quote(shown)+": "+mask(why),
		add+"; or, where a script of yours runs "+mask(tool)+", write a waiver for each rule it holds, whose path is that script")
}

// noCommand says of a tool whose plugin gives no command that CI was not
// looked at for it, or that a row or a skip clears it. open are the rules of
// the row.
func (c ciTools) noCommand(ctx context.Context, in wiredProject, tool, why string, must []model.RuleID, out model.ProjectCheck) (_ model.ProjectCheck, open []model.RuleID) {
	if open = c.unwaived(ctx, in, "", must); len(open) == 0 {
		out.Exempt = append(out.Exempt, "the CI step of "+tool+": waived")
		return out, nil
	}
	out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether CI runs " + tool + ", which holds " + joinRules(open) + ", was not checked: " + why})
	return out, open
}

// joinRules is the ids as one list.
func joinRules(ids []model.RuleID) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return strings.Join(out, ", ")
}

// unheld is a tool's command that no CI file holds, with the rules open over
// it and what the look for it read.
type unheld struct {
	tool, command string
	open          []model.RuleID
	seen          ciSeen
	called        project.CICalled
}

// notHeld adds to out what is said of a tool whose step no CI file holds and no
// waiver clears, and returns the rules whose run in CI is not known. A step
// held and a waiver stand whatever the folder holds: the module is asked about
// only here, where a step would be asked for.
func (c ciTools) notHeld(ctx context.Context, in wiredProject, mask func(string) string, u unheld, out model.ProjectCheck) (model.ProjectCheck, []model.RuleID) {
	tool, command, open, seen, called := u.tool, u.command, u.open, u.seen, u.called
	if why := noGoModule(mask(tool), c.manifests[tool], in.repo, in.l.Folder); why != "" {
		return c.noCommand(ctx, in, mask(tool), why, open, out)
	}
	f := missingStep(mask, tool, command, open, seen, called)
	// with no workflow gragas reads it is printed and not failed
	f.Advisory = !slices.ContainsFunc(seen.read, isWorkflow) && len(seen.broken) == 0
	out.Findings = append(out.Findings, ruleFinding(string(open[0]), f))
	if f.Advisory {
		return out, open
	}
	return out, nil
}
