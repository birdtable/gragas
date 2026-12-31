package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// The CI line is read as a step a workflow runs (project.ReadCIRun), not as
// text: a step's name, a comment or a command whose failing does not count is
// not the line. The merge base is read the same way (S40).

// ciSeen is what the CI files of a project's places say of the line.
type ciSeen struct {
	// held is the file whose job runs it, "" where none does.
	held string
	// shared are the jobs that call a workflow by its repository's name, set
	// where the step is missing.
	shared []project.SharedCall
	// read are the files there are.
	read []string
	// fault is why the first job that names it does not run it so that its
	// failing counts.
	fault string
	// spoiled is what mends a command that stands after a step that writes the
	// PATH or the environment, "" where fault is not that.
	spoiled string
	// broken are the files that could not be read, as paths, and why all that
	// leaves the answer unknown.
	broken, why []string
	// plain are the calls of the command without its option.
	plain []model.WiringPlain
	// unjudged is why it is not known whether there is another: a file that
	// could not be read, a call that could not be judged, and, where no file
	// holds the line, what a job runs that gragas does not read. A CI file of a
	// kind gragas does not read is none of them.
	unjudged []string
}

// isWorkflow says whether GitHub runs file: the one kind of CI file gragas
// reads for the line.
func isWorkflow(file string) bool {
	return path.Dir(file) == workflowsFolder && slices.Contains([]string{".yml", ".yaml"}, path.Ext(file))
}

// seeCI reads the CI files places name for command, every one of them: a file
// that holds the line hides no call without its option in another.
func seeCI(words project.Words, repo fs.FS, folder string, places []string, command string) ciSeen {
	files, unlisted := wiredFiles(repo, folder, places)
	out := ciSeen{why: unlisted, unjudged: slices.Clone(unlisted)}
	var unread []string // what the jobs run that gragas does not read
	if len(unlisted) > 0 {
		out.broken = []string{workflowsFolder}
	}
	for _, file := range files {
		text, err := readCapped(repo, file)
		switch {
		case errors.Is(err, fs.ErrNotExist) || err != nil && underAFile(repo, file):
			continue
		case err != nil:
			out = out.unreadable(file, err)
		case !isWorkflow(file):
			out.why = append(out.why, file+" is no GitHub workflow, the one kind of CI file gragas reads for the line")
		default:
			out, unread = out.with(file, words.ReadCIRun(file, []byte(text), command, folder), unread)
		}
		out.read = append(out.read, file)
	}
	if out.held == "" {
		out.unjudged = append(out.unjudged, unread...)
	}
	return out
}

// with is s and what the workflow file says, and unread with what its jobs run
// that gragas does not read.
func (s ciSeen) with(file string, run project.CIRun, unread []string) (ciSeen, []string) {
	if run.Held && s.held == "" {
		s.held = file
	}
	if run.Plain > 0 {
		s.plain = append(s.plain, model.WiringPlain{File: file, Line: run.Plain})
	}
	if run.Unjudged != "" {
		s.unjudged = append(s.unjudged, run.Unjudged)
	}
	if run.Unread != "" {
		s.why = append(s.why, run.Unread)
		if run.Unread != run.Unjudged {
			unread = append(unread, run.Unread)
		}
	}
	if s.fault == "" && run.After != "" {
		s.spoiled = "in " + file + ", change " + run.After + ", which comes before the line; the line is there already, so add no other"
	}
	s.fault = firstSaid(s.fault, run.Fault)
	return s, unread
}

// unreadable is s with one more file that could not be read, as err says.
func (s ciSeen) unreadable(file string, err error) ciSeen {
	why := err.Error()
	if errors.Is(err, errPastCap) {
		why = file + " is larger than the read cap"
	}
	s.broken, s.why, s.unjudged = append(s.broken, file), append(s.why, why), append(s.unjudged, why)
	return s
}

func firstSaid(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// addLine says where line goes: the place wl names, or, where gragas has no
// file to name, a sentence of its own with why and what to do byHand.
func addLine(wl model.WiringLine, byHand, line string) string {
	if why := wl.Place.Unknown; why != "" {
		return "gragas can name no file for this line, since " + why + "; " + byHand + ": " + line
	}
	return "add to " + wl.Where + ": " + line
}

// ciLine looks for the CI line and adds what it saw: held, missing or not
// known, and whether it was held at the merge base.
func ciLine(ctx context.Context, in wiredProject, sought soughtLine, out model.ProjectCheck) model.ProjectCheck {
	wl, what, mask := sought.line, sought.what, sought.mask
	seen := seeCI(in.ask.Readers.Words.read, in.repo, in.l.Folder, sought.places, wl.Text)
	if seen.held != "" {
		out.Wiring = append(out.Wiring, model.WiringSeen{Line: wl.Text, File: seen.held, Present: true})
		return out
	}
	was, err := lineAtBase(ctx, in.l, in.ask, sought.places, wl.Text)
	if err != nil {
		seen.why = append(seen.why, "at the merge base, "+err.Error())
	}
	paste := wholeWorkflow(in.ask.Readers.Words.read, in.l.Folder, seen) + addLine(wl, "run it as a step of your CI, after the install", shownWiring(mask, wl.Text))
	if seen.spoiled != "" {
		paste = mask(seen.spoiled)
	}
	line := "the line " + strconv.Quote(shownWiring(mask, wl.Text))
	since := ""
	if was {
		since = " was there at the merge base and"
	}
	if len(seen.why) > 0 {
		why := seen.why
		// a job that names the line and does not count is said beside what was not read
		if seen.fault != "" {
			why = append(slices.Clone(why), seen.fault)
		}
		msg := "whether " + line + " is run is not known: " + mask(strings.Join(why, "; "))
		if !was && !tracked(ctx, in, seen.broken) {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: msg})
			return out
		}
		if was {
			msg = line + since + " is not found now: " + mask(strings.Join(why, "; "))
		}
		fix := "make the CI file readable to gragas"
		if wl.Place.Unknown == "" || seen.spoiled != "" {
			fix += ", or " + paste
		}
		out.Findings = append(out.Findings, gateFinding(model.GateWiringMissing, what, "", 0, msg, fix))
		return out
	}
	first, msg := "", "no file it is looked for in is there"
	if len(seen.read) > 0 {
		first, msg = seen.read[0], "not run by "+strings.Join(seen.read, ", ")
	}
	if seen.fault != "" {
		msg = mask(seen.fault)
	}
	out.Wiring = append(out.Wiring, model.WiringSeen{Line: wl.Text, File: first})
	// a CI gragas reads no file of is not looked for: printed, never green,
	// unless the line was there at the merge base
	unsought := len(seen.read) == 0 && !was
	said := since + " is missing: "
	if unsought {
		said = " was not looked for: "
	}
	f := gateFinding(model.GateWiringMissing, what, first, 0, line+said+msg, paste)
	f.Advisory = unsought
	out.Findings = append(out.Findings, f)
	return out
}

// tracked says whether git tracks one of the CI files that could not be read,
// or a file under a folder that could not be listed: it may then be the one
// that runs the line. A history that cannot be asked says no.
func tracked(ctx context.Context, in wiredProject, broken []string) bool {
	if len(broken) == 0 || in.ask.OpenHistory == nil {
		return false
	}
	h, err := in.ask.OpenHistory()
	if err != nil {
		return false
	}
	entries, err := h.Files(ctx, in.l.Root, "")
	return err == nil && slices.ContainsFunc(entries, func(e model.Entry) bool {
		return slices.Contains(broken, e.Path) || slices.Contains(broken, path.Dir(e.Path))
	})
}
