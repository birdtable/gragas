package coreapi

import (
	"context"
	"io/fs"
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

// missingStep are the rules of a tool whose command no step of a workflow runs,
// each with why none was found and what adds it.
func missingStep(mask func(string) string, tool, command string, open []model.RuleID, seen ciSeen, called project.CICalled) []unjudgedRule {
	shown, why, add := noStep(mask, tool, command, seen, called)
	said, waiver := "no CI step runs ", "; or, "+scriptWaiver(mask(tool))
	if len(seen.shared) > 0 {
		said = "no CI step check can read runs "
		for _, call := range seen.shared {
			why += "; " + sharedWords(mask, tool, call)
			if len(call.Tasks) > 0 {
				waiver = "; or write a waiver for each rule it holds, whose path is " + mask(call.Taskfile)
			}
		}
	}
	rows := make([]unjudgedRule, 0, len(open))
	for _, id := range open {
		rows = append(rows, unjudgedRule{id, said + strconv.Quote(shown) + " (" + mask(why) + ")", add + waiver})
	}
	return rows
}

// missingStepFinding is the finding of a tool whose command no CI step runs,
// where no workflow is there to read. It is printed and not failed.
func missingStepFinding(mask func(string) string, tool, command string, open []model.RuleID, seen ciSeen, called project.CICalled) model.GateFinding {
	shown, why, add := noStep(mask, tool, command, seen, called)
	f := gateFinding(model.GateWiringMissing, "the CI step of "+mask(tool), "", 0,
		mask(tool)+" holds "+joinRules(open)+", and no CI step runs "+strconv.Quote(shown)+": "+mask(why), add+"; or, "+scriptWaiver(mask(tool)))
	f.Advisory = true
	return ruleFinding(string(open[0]), f)
}

// noStep is the command as shown, why no CI step was found to run it, and what
// adds one.
func noStep(mask func(string) string, tool, command string, seen ciSeen, called project.CICalled) (shown, why, add string) {
	why = "no file it is looked for in is there"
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
	shown = shownWiring(mask, command)
	add = "add the step to your CI: " + shown
	if seen.spoiled != "" && called.Why == "" {
		add = mask(seen.spoiled)
	}
	return shown, why, add
}

// scriptWaiver is what clears a step that is missing where a script runs tool.
func scriptWaiver(tool string) string {
	return "where a script of yours runs " + tool + ", write a waiver for each rule it holds, whose path is that script"
}

// sharedWords are what is said of a job that calls a workflow by its
// repository's name. Each word of the project's files goes through mask, on one line.
func sharedWords(mask func(string) string, tool string, call project.SharedCall) string {
	word := func(text string) string {
		return model.Shown(shownWiring(mask, strings.Join(strings.Fields(text), " ")))
	}
	words := func(list []string) string {
		out := make([]string, len(list))
		for i, text := range list {
			out[i] = word(text)
		}
		return strings.Join(out, ", ")
	}
	out := "the job " + word(call.Job) + " in " + word(call.Workflow)
	switch len(call.Tasks) {
	case 0:
		out += " calls " + word(call.Uses)
	case 1:
		out += " hands the task " + words(call.Tasks) + ", which names " + mask(tool) + ", to " + word(call.Uses)
	default:
		out += " hands the tasks " + words(call.Tasks) + ", which name " + mask(tool) + ", to " + word(call.Uses)
	}
	if len(call.Events) > 0 {
		out += ", on " + words(call.Events)
	}
	if call.If != "" {
		out += ", and only if " + word(call.If)
	}
	return out + ", and check can't see inside it"
}

// sharedCalls are the jobs of the workflows of files that call a workflow by
// its repository's name, in file and job order.
func sharedCalls(repo fs.FS, folder string, files []string, word string) []project.SharedCall {
	read := unlinked(repo)
	var out []project.SharedCall
	for _, file := range files {
		if !isWorkflow(file) {
			continue
		}
		if data, err := read(file); err == nil {
			out = append(out, project.ReadSharedCalls(read, folder, file, data, word)...)
		}
	}
	return out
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
// it, what the look for it read and the places it looked in.
type unheld struct {
	tool, command string
	open          []model.RuleID
	seen          ciSeen
	called        project.CICalled
	places        []string
}

// noWorkflow says what a missing step is where no workflow is there to read.
// Where a workflow of the merge base ran the command and is gone, it is not
// judged, and gone says so. Else, beside a CI system gragas cannot follow, the
// rules are listed as not checked (followed is false), and with none the step
// is advice.
func noWorkflow(ctx context.Context, in wiredProject, mask func(string) string, u unheld, out model.ProjectCheck) (_ model.ProjectCheck, gone string, followed bool) {
	ran, why := ranAtBase(ctx, in, u.places, u.command)
	file := unreadCI(in.repo)
	if ran != "" {
		gone = "at the merge base " + ran + " ran it"
		if file != "" {
			gone = "check cannot follow " + file + ", and " + gone
		}
		return out, gone, true
	}
	if file != "" {
		return unfollowed(mask, u, file, why, out), "", false
	}
	if why != "" {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether a step ran " + mask(u.tool) + " at the merge base was not checked: " + mask(why)})
	}
	return out, "", true
}

// notHeld says of a tool whose step no CI file holds and no waiver clears
// either what that is: its rules are not judged where a workflow was there to
// hold the step, one that could not be read and one of the merge base that ran
// the command included, and advice or not checked where none was. unknown are
// the rules whose run in CI is not known. A step held and a waiver stand
// whatever the folder holds: the module is asked about only here, where a step
// would be asked for.
func (c ciTools) notHeld(ctx context.Context, in wiredProject, mask func(string) string, u unheld, out model.ProjectCheck) (_ model.ProjectCheck, unknown []model.RuleID, unjudged []unjudgedRule) {
	tool, command, open, seen, called := u.tool, u.command, u.open, u.seen, u.called
	if why := noGoModule(mask(tool), c.manifests[tool], in.repo, in.l.Folder); why != "" {
		out, unknown = c.noCommand(ctx, in, mask(tool), why, open, out)
		return out, unknown, nil
	}
	if !slices.ContainsFunc(seen.read, isWorkflow) && len(seen.broken) == 0 {
		var gone string
		var followed bool
		out, gone, followed = noWorkflow(ctx, in, mask, u, out)
		if !followed {
			return out, open, nil
		}
		if gone == "" {
			out.Findings = append(out.Findings, missingStepFinding(mask, tool, command, open, seen, called))
			return out, open, nil
		}
		seen.fault = gone
	}
	seen.shared = sharedCalls(in.repo, in.l.Folder, seen.read, ownName(tool, c.manifests[tool]))
	return out, nil, missingStep(mask, tool, command, open, seen, called)
}
