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
const checkInCI = "gragas check --ci"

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
	// held is the file it stands in safely, "" where none does.
	held string
	// starts says that a place is sure to start the line's file, safe or not.
	starts bool
	// read are the files there are.
	read []string
	// unsafe is every place it may not stand in.
	unsafe []unsafePlace
	// near is why a safe place is not the line, or its failing does not count.
	near []string
	// unread is why a file, or a folder of them, was not looked at.
	unread []string
	// open is why a call of a step was not judged that may start the line's file.
	open []string
	// blind is what else keeps gragas from saying that nothing starts it: a CI
	// file of another kind, another workflow or an action of the project's own,
	// and a file a call goes to that is there and could not be read. No row says
	// it; only nowhere asks.
	blind []string
}

// nowhere says that gragas saw no CI file start the line's file: there is one,
// all there is was read, and no call it follows gave a doubt. With none, what
// runs the check is a CI that gragas does not know. A call it does not follow and
// does not know for one gives none, so mayName is asked too before a tool is
// free.
func (s tabledSeen) nowhere() bool {
	return len(s.read) > 0 && !s.starts && len(s.unsafe) == 0 && len(s.unread) == 0 && len(s.open) == 0 && len(s.blind) == 0
}

// noting is read, and keeps in blind each file of repo that is there and could
// not be read. A folder is none: a word of a call may name one.
func (s *tabledSeen) noting(repo fs.FS, read func(string) ([]byte, error)) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		data, err := read(name)
		if err == nil || errors.Is(err, fs.ErrNotExist) || !fs.ValidPath(name) || underAFile(repo, name) {
			return data, err
		}
		if info, unseen := fs.Stat(repo, name); unseen != nil || !info.IsDir() {
			s.blind = append(s.blind, name+": "+err.Error())
		}
		return data, err
	}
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
		if !c.plays(t.name) && !c.others[t.name] || !anyCI(in, t.places) {
			return out, nil
		}
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "where CI runs " + t.mask(t.name) + " was not checked: " + why})
		return out, nil
	}
	line := c.lineOf(in, t.m, command)
	seen := seePlaces(in, t.places, line)
	for _, u := range seen.unsafe {
		out.Findings = append(out.Findings, t.unsafeStep(line, u))
	}
	if seen.starts && !c.plays(t.name) {
		// for a tool in play it is said wherever its line stands
		out.Findings = append(out.Findings, c.notHeldRuns([]string{t.name})...)
	}
	if seen.held != "" {
		out.Wiring = append(out.Wiring, model.WiringSeen{Line: shownWiring(t.mask, command), File: seen.held, Present: true})
	}
	out.NotChecked = append(out.NotChecked, t.notJudged(seen.open)...)
	if seen.held != "" || len(t.must) == 0 {
		out.NotChecked = append(out.NotChecked, t.notJudged(seen.unread)...)
		return out, nil
	}
	open := c.unwaived(ctx, in, ownName(t.name, withRunLine(t.m, command)), t.must)
	if len(seen.unsafe) > 0 {
		// that finding names no rule, so the ones the line should hold are counted
		out.NotChecked = append(out.NotChecked, t.notJudged(seen.unread)...)
		return out, open
	}
	if len(open) == 0 {
		// the waiver is for the missing step, not for what was not looked at
		out.NotChecked = append(out.NotChecked, t.notJudged(seen.unread)...)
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

// lineOf is command, the filled run line of m, as it is looked for in CI.
func (c ciTools) lineOf(in wiredProject, m plugin.Tool, command string) project.CILine {
	return project.CILine{Text: command, Start: startIn(m, command), Table: c.words.Table, Check: checkInCI, Folder: path.Join(".", in.l.Folder)}
}

// notJudged is a row for each of whys, a place that may be unsafe and was not
// judged.
func (t tabledTool) notJudged(whys []string) []model.NotChecked {
	var out []model.NotChecked
	for _, why := range whys {
		out = append(out, model.NotChecked{Msg: "whether CI also runs " + t.mask(t.name) + " in an unsafe place was not checked: " + t.mask(why)})
	}
	return out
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

// anyCI is whether one of the CI files places name is there, read or not, or a
// folder of them cannot be listed.
func anyCI(in wiredProject, places []string) bool {
	files, unlisted := wiredFiles(in.repo, in.l.Folder, places)
	return len(unlisted) > 0 || slices.ContainsFunc(files, func(file string) bool {
		_, err := unlinked(in.repo)(file)
		return err == nil || !errors.Is(err, fs.ErrNotExist) && !underAFile(in.repo, file)
	})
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
			const other = "is no GitHub workflow, the one kind of CI file gragas reads for the line"
			out.near, out.blind = append(out.near, file+" "+other), append(out.blind, file+" "+other)
			if strings.Contains(string(data), line.Start) {
				out.open = append(out.open, file+" names the file it starts, and "+other)
			}
		default:
			out.judge(in.ask.Readers.Words.read, file, data, line)
			if what := project.CICallsUnread(data); what != "" {
				out.blind = append(out.blind, file+" runs "+what)
			}
		}
	}
	flows := slices.DeleteFunc(slices.Clone(out.read), func(file string) bool { return !isWorkflow(file) })
	for _, s := range in.ask.Readers.Words.read.ReadCIStarts(out.noting(in.repo, read), line.Folder, flows, line.Start) {
		out.behind(s)
	}
	return out
}

// behind adds a file that a step calls and that names the line's file: an
// unsafe place where the call is sure to start it, and else one not judged.
func (s *tabledSeen) behind(c project.CIStart) {
	from := c.Workflow + ":" + strconv.Itoa(c.Line)
	switch {
	case c.Unsure == "":
		s.starts = true
		s.unsafe = append(s.unsafe, unsafePlace{file: c.File, line: c.FileLine,
			why: "a script starts it, called at " + from + ", and gragas cannot hold what runs before and after it there"})
	case c.File == "":
		s.open = append(s.open, from+": "+c.Unsure)
	default:
		at := c.File
		if c.FileLine > 0 {
			at += ":" + strconv.Itoa(c.FileLine) + " names the file it starts"
		}
		s.open = append(s.open, from+" calls or names "+at+": "+c.Unsure)
	}
}

// judge adds the places of line in the workflow data of file.
func (s *tabledSeen) judge(words project.Words, file string, data []byte, line project.CILine) {
	found, unread := words.ReadCIPlaces(data, line)
	switch {
	case unread != "" && strings.Contains(string(data), line.Start):
		s.unsafe = append(s.unsafe, unsafePlace{file: file, why: "the workflow names the file, and its steps were not judged: " + unread})
	case unread != "":
		s.unread = append(s.unread, file+": "+unread)
	}
	for _, p := range found {
		s.starts = true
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
