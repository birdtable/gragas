package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"strconv"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// "Cannot be told" is no answer for a command a followed step ran at the merge
// base: the change took a run that gragas saw and left one that it cannot see.

// untold is a tool whose command a call that is not followed may run: the
// rules it holds that no waiver clears, and the call.
type untold struct {
	tool, command string
	rules         []model.RuleID
	places        []string
	at            unknownCall
}

// cannotTell adds u to out: a finding where a followed step ran the command at
// the merge base, and else the line that says it cannot be told. A merge base
// that is not found is said by baseFound.
func cannotTell(ctx context.Context, in wiredProject, mask func(string) string, u untold, out model.ProjectCheck) model.ProjectCheck {
	row := u.at.notChecked(mask, u.tool, u.rules)
	file, why := ranAtBase(ctx, in, u.places, u.command)
	if file == "" {
		out.NotChecked = append(out.NotChecked, row)
		if why != "" {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether a step ran " + mask(u.tool) + " at the merge base was not checked: " + mask(why)})
		}
		return out
	}
	shown := shownWiring(mask, u.command)
	f := gateFinding(model.GateWiringMissing, "the CI step of "+mask(u.tool), "", 0,
		"at the merge base "+mask(file)+" ran "+strconv.Quote(shown)+" in a way gragas follows, and now "+row.Msg,
		"add the step to your CI: "+shown+"; or, where a script of yours runs "+mask(u.tool)+", write a waiver of the rule whose path is that script")
	out.Findings = append(out.Findings, ruleFinding(string(u.rules[0]), f))
	return out
}

// ranAtBase is the workflow of the merge base that ran command, in a step or by
// calls gragas follows, "" where none did. why says what of the base could not
// be read, and is empty where no merge base is found.
func ranAtBase(ctx context.Context, in wiredProject, places []string, command string) (file, why string) {
	h, base, none := mergeBase(ctx, in.l, in.ask)
	if none != "" {
		return "", ""
	}
	files, err := heldAt(ctx, h, in.l, base, places)
	if err != nil {
		return "", err.Error()
	}
	read := func(name string) ([]byte, error) {
		data, err := h.Blob(ctx, in.l.Root, base, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			why = firstSaid(why, name+": "+err.Error())
		case len(data) > maxRead:
			// a called file is read by the reader, which gives no error back
			why = firstSaid(why, name+": "+errPastCap.Error())
			return nil, errPastCap
		}
		return data, err
	}
	for _, f := range files {
		if !isWorkflow(f) {
			continue
		}
		data, err := read(f)
		if err != nil {
			why = firstSaid(why, f+": "+err.Error())
			continue
		}
		run := project.ReadCIRun(f, data, command, in.l.Folder)
		if run.Held || project.ReadCICalls(read, in.l.Folder, f, data, command).Held {
			return f, ""
		}
		why = firstSaid(why, run.Unread)
	}
	return "", why
}
