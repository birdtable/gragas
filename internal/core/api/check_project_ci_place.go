package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A run line with {table} starts a file of the installed release, so CI is held
// to where it stands and not only to that it stands there
// (project.ReadCIPlaces). A place that is not safe fails the check whatever the
// tool's rules are, and no waiver clears it. A line that is missing is a missing
// step as every other tool's is.

// checkInCI is the command of the step before such a line.
const checkInCI = "gragas check"

// tabledTool is a tool whose run line holds {table}, with the must rules it
// holds and the places its line is looked for in.
type tabledTool struct {
	name   string
	m      plugin.Tool
	must   []model.RuleID
	places []string
	mask   func(string) string
}

// unsafePlace is a place the line may not stand in, and why.
type unsafePlace struct {
	file, job, why string
	line           int
}

// tabledSeen is what the CI files say of a tool's line with {table}.
type tabledSeen struct {
	// stood is whether a step of any of them starts the line's file.
	stood bool
	// held is the file it stands in safely, "" where none does.
	held string
	// read are the files there are.
	read []string
	// unsafe is every place it may not stand in.
	unsafe []unsafePlace
	// near is why a safe place is not the line, or its failing does not count.
	near []string
	// unread is why a file, or a folder of them, was not looked at.
	unread []string
}

// plays says that a binding in play is of tool.
func (c ciTools) plays(tool string) bool {
	return slices.ContainsFunc(c.inPlay, func(b audit.Binding) bool { return b.Tool == tool })
}

// tabled adds to out what CI shows of t's line. unknown are the must rules it
// could not say a CI job holds.
func (c ciTools) tabled(ctx context.Context, in wiredProject, t tabledTool, out model.ProjectCheck) (_ model.ProjectCheck, unknown []model.RuleID) {
	command, unfilled := commandInCI(t.name, t.m, c.words, t.mask)
	if command == "" {
		why := firstSaid(unfilled, "its plugin gives no command that reads the whole tree")
		if len(c.unwaived(ctx, in, "", t.must)) > 0 {
			return c.noCommand(ctx, in, t.mask(t.name), why, t.must, out)
		}
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "where CI runs " + t.mask(t.name) + " was not checked: " + why})
		return out, nil
	}
	line := project.CILine{Text: command, Start: startIn(t.m, command), Table: c.words.Table, Check: checkInCI, Folder: path.Clean(in.l.Folder)}
	seen := seePlaces(in, t.places, line)
	for _, u := range seen.unsafe {
		out.Findings = append(out.Findings, t.unsafeStep(line, u))
	}
	if seen.held != "" {
		out.Wiring = append(out.Wiring, model.WiringSeen{Line: shownWiring(t.mask, command), File: seen.held, Present: true})
	}
	if seen.held != "" || len(seen.unsafe) > 0 || len(t.must) == 0 {
		for _, why := range seen.unread {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether another CI file runs " + t.mask(t.name) + " in an unsafe place was not checked: " + t.mask(why)})
		}
		return out, nil
	}
	open := c.unwaived(ctx, in, ownName(t.name, withRunLine(t.m, command)), t.must)
	if len(open) == 0 {
		out.Exempt = append(out.Exempt, "the CI step of "+t.mask(t.name)+": waived")
		return out, nil
	}
	f := t.missingLine(line, open, seen)
	// with no workflow gragas reads it is printed and not failed
	if f.Advisory = !slices.ContainsFunc(seen.read, isWorkflow) && len(seen.unread) == 0; f.Advisory {
		unknown = open
	}
	out.Findings = append(out.Findings, ruleFinding(string(open[0]), f))
	return out, unknown
}

// unsafeStep is the finding of a place the line may not stand in. It names no
// rule: what is wrong is the place, whichever rules the tool holds.
func (t tabledTool) unsafeStep(line project.CILine, u unsafePlace) model.GateFinding {
	in := ""
	if u.job != "" {
		in = "the job " + strconv.Quote(t.mask(u.job)) + " "
	}
	return gateFinding(model.GateWiringMissing, "the CI step of "+t.mask(t.name), u.file, u.line,
		in+"starts a file of the installed release where it may not: "+t.mask(u.why), t.asLastStep(line))
}

// missingLine is the finding of a line that stands in no place, for the rules
// no waiver clears.
func (t tabledTool) missingLine(line project.CILine, open []model.RuleID, seen tabledSeen) model.GateFinding {
	why := "no file it is looked for in is there"
	switch {
	case len(seen.near) > 0:
		why = strings.Join(seen.near, "; ")
	case len(seen.unread) > 0:
		why = strings.Join(seen.unread, "; ")
	case len(seen.read) > 0:
		why = "not run by " + strings.Join(seen.read, ", ")
	}
	return gateFinding(model.GateWiringMissing, "the CI step of "+t.mask(t.name), "", 0,
		t.mask(t.name)+" holds "+joinRules(open)+", and no CI step runs "+strconv.Quote(shownWiring(t.mask, line.Text))+": "+t.mask(why), t.asLastStep(line))
}

// asLastStep is the fix of both findings: the line, and the place it belongs in.
func (t tabledTool) asLastStep(line project.CILine) string {
	return "make it the last step of a job, directly after the step that runs " + line.Check + ", and in no script: " + shownWiring(t.mask, line.Text)
}

// startIn is the word of the filled command that names the release's file: the
// one that stands where m's run line holds {build}.
func startIn(m plugin.Tool, command string) string {
	words := strings.Fields(command)
	for i, w := range strings.Fields(*m.Wiring.RunLine) {
		if i < len(words) && strings.Contains(w, "{"+plugin.HoleBuild+"}") {
			return strings.Trim(words[i], `"'`)
		}
	}
	return ""
}

// withRunLine is m with line as its run line.
func withRunLine(m plugin.Tool, line string) plugin.Tool {
	w := *m.Wiring
	w.RunLine = &line
	m.Wiring = &w
	return m
}

// seePlaces reads every CI file places name for line: a safe place in one hides
// no unsafe place in another.
func seePlaces(in wiredProject, places []string, line project.CILine) tabledSeen {
	files, unlisted := wiredFiles(in.repo, in.l.Folder, places)
	out := tabledSeen{unread: unlisted}
	read := unlinked(in.repo)
	for _, file := range files {
		data, err := read(file)
		if errors.Is(err, fs.ErrNotExist) || err != nil && underAFile(in.repo, file) {
			continue
		}
		out.read = append(out.read, file)
		switch {
		case err != nil:
			out.unread = append(out.unread, file+": "+err.Error())
		case !isWorkflow(file):
			out.near = append(out.near, file+" is no GitHub workflow, the one kind of CI file gragas reads for the line")
		default:
			out.judge(in.ask.Readers.Words.read, file, data, line)
		}
	}
	if !out.stood {
		if file, _ := calledInCI(in.ask.Readers.Words.read, in.repo, in.l.Folder, out.read, line.Text); file != "" {
			out.unsafe = append(out.unsafe, unsafePlace{file: file, why: "a script starts it, and gragas cannot hold what runs before and after it there"})
		}
	}
	return out
}

// judge adds the places of line in the workflow data of file.
func (s *tabledSeen) judge(words project.Words, file string, data []byte, line project.CILine) {
	found, unread := words.ReadCIPlaces(data, line)
	s.stood = s.stood || len(found) > 0
	switch {
	case unread != "" && strings.Contains(string(data), line.Start):
		s.unsafe = append(s.unsafe, unsafePlace{file: file, why: "the workflow names the file, and its steps were not judged: " + unread})
	case unread != "":
		s.unread = append(s.unread, file+": "+unread)
	}
	for _, p := range found {
		at := file + ":" + strconv.Itoa(p.Line)
		switch {
		case p.Unsafe != "":
			s.unsafe = append(s.unsafe, unsafePlace{file: file, job: p.Job, why: p.Unsafe, line: p.Line})
		case p.Held():
			s.held = firstSaid(s.held, file)
		case p.Old != "":
			s.near = append(s.near, at+" holds the digest "+p.Old+", which is not that of the release's table")
		default:
			s.near = append(s.near, at+": "+p.Loose)
		}
	}
}
