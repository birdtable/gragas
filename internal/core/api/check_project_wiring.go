package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// wiringChecks adds to out which lines of the project's printed wiring its
// files hold (spec 16.8's wiring). The wiring is the one value the
// project form of init prints (ProjectWiringOf), made with the lock's agent
// opt-in and the run's line maker, so the check reads for the lines init
// prints and invents none. Only a line that names its files is read for, and
// each named file is read for that line alone: never parsed, never run, and
// nothing of it is said. A file that holds the line makes it present; when no
// named file holds it, the line is a wiring-missing finding whose fix is the
// line to paste. A named file that is not there holds nothing. One that
// cannot be read (not a regular file, past the read cap, refused) is a row
// naming no tool, and the line is not said to be missing. The pre-commit,
// pre-push and CI lines name no file, nor does the agent's hook when the lock
// allows a folder and names no file for it: those are not read for, since
// gragas does not guess where a person keeps them, and one row naming no tool
// says they were not checked.
func wiringChecks(ctx context.Context, p port.Ports, repo fs.FS, l project.Loaded, line LineMaker, out model.ProjectCheck) model.ProjectCheck {
	agents := l.Records.Lock.AgentOptIn()
	if line == nil {
		line = inWords
	}
	w, err := ProjectWiringOf(ctx, p, ProjectWiringAsk{Root: l.Root, Line: line, Agents: agents})
	if err != nil {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the wiring was not checked: " + err.Error()})
		return out
	}
	var unnamed []string
	for _, wl := range w.Lines {
		switch {
		case len(wl.Files) > 0 && wl.Text != "":
			out = wiringLine(repo, l.Folder, wl, out)
		case wl.Kind == model.WiringHook && wl.Tier == model.TierAgent:
			if len(agents.Folders) > 0 {
				unnamed = append(unnamed, wiringEntity(wl))
			}
		case wl.Kind == model.WiringHook, wl.Kind == model.WiringCI:
			unnamed = append(unnamed, wiringEntity(wl))
		}
	}
	if len(unnamed) > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{
			Msg: "wiring not checked: " + joinNames(unnamed) + ", as the wiring names no file for them"})
	}
	return out
}

// wiringLine reads each file wl names, under the folder that holds .gragas/,
// for wl's text, and adds its rows to out, and the finding when none holds it.
func wiringLine(repo fs.FS, folder string, wl model.WiringLine, out model.ProjectCheck) model.ProjectCheck {
	present, unread := false, false
	var files []string
	for _, f := range wl.Files {
		file := path.Join(folder, f)
		text, err := readCapped(repo, file)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			files = append(files, file)
			out.Wiring = append(out.Wiring, model.WiringSeen{Line: wl.Text, File: file})
		case err != nil:
			unread = true
			out.NotChecked = append(out.NotChecked, model.NotChecked{
				Msg: "whether " + file + " holds the wiring line of " + wiringEntity(wl) + " was not checked: " + unreadWhy(err)})
		default:
			has := holdsLine(text, wl.Text)
			present = present || has
			files = append(files, file)
			out.Wiring = append(out.Wiring, model.WiringSeen{Line: wl.Text, File: file, Present: has})
		}
	}
	if present || unread {
		return out
	}
	out.Findings = append(out.Findings, gateFinding(model.GateWiringMissing, wiringEntity(wl), files[0], 0,
		"wiring missing: "+strings.Join(files, " and ")+" does not hold the line "+strconv.Quote(wl.Text),
		"add to "+wl.Where+": "+wl.Text))
	return out
}

// holdsLine says whether a line of text holds want, as written.
func holdsLine(text, want string) bool {
	for l := range strings.SplitSeq(text, "\n") {
		if strings.Contains(l, want) {
			return true
		}
	}
	return false
}

// wiringEntity names the line a finding or a row is about.
func wiringEntity(wl model.WiringLine) string {
	if wl.Kind == model.WiringHook {
		return "the " + wl.Tier + " hook"
	}
	if wl.Kind == model.WiringCI {
		return "the CI line"
	}
	return "the " + string(wl.Kind) + " line"
}

// unreadWhy says why a named file was not read, in the check's words: the
// read cap by its size, anything else by its error.
func unreadWhy(err error) string {
	if errors.Is(err, errPastCap) {
		return "it is larger than the read cap"
	}
	return err.Error()
}

// inWords is the line maker of a check asked with none: every command is
// said in words (model.ErrInWords), as lineOrWords writes it. The agent's
// hook line, the one a check reads for, is gragas's own text and no command
// line, so it is the same whatever the maker.
func inWords([]string) (string, error) { return "", model.ErrInWords }
