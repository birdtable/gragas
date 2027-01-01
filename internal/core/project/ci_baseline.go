package project

// Whether CI runs gragas baseline --check for a tool of the record. The line
// names a report of the project's own, so it is known by its words and not held
// to one text, as a command gragas writes is.

import (
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// BaselineCI is what a workflow says of gragas baseline --check for a tool.
type BaselineCI struct {
	// Runs is whether a step runs it, so that its failing fails the job.
	Runs bool
	// Unread is a call that may run it and that gragas does not read, "" where
	// there is none.
	Unread string
	// Why is why a step that names it does not run it so that its failing
	// counts, "" where no step names it.
	Why string
}

// ReadCIBaseline is what the workflow data in file says of gragas baseline
// --check for tool. A workflow no change starts runs nothing before main. A
// script of the project that names the line is not followed.
func (ws Words) ReadCIBaseline(read func(string) ([]byte, error), folder, file string, data []byte, tool string) BaselineCI {
	if ws.Missing() != "" {
		return BaselineCI{Unread: ws.notJudged()}
	}
	v, err := ordered.ParseTextKeys(data)
	top, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return BaselineCI{Unread: file + " cannot be read as a mapping"}
	}
	var out BaselineCI
	started := startedByAChange(top.Val("on"))
	jobs := sub(top, "jobs")
	for _, name := range jobs.Keys() {
		job := jobs.Sub(name)
		if job == nil {
			continue
		}
		where := "the job " + ownLine(name) + " in " + file
		jobWhy := jobPasses(top, jobs, job, folder)
		if !started {
			jobWhy = "no push, pull request or merge queue starts the workflow whatever files changed"
		}
		steps, _ := ws.jobSteps(top, job, folder)
		for _, step := range steps {
			got := baselineStep(step, jobWhy, tool)
			if got.Runs {
				return got
			}
			out.add(got, "a step of "+where)
		}
		if started {
			out.Unread = first(out.Unread, mayRunBaseline(read, folder, job, where))
		}
	}
	return out
}

// add keeps the first reason of each kind, said of the step.
func (b *BaselineCI) add(got BaselineCI, step string) {
	if got.Unread != "" {
		b.Unread = first(b.Unread, step+" "+got.Unread)
	}
	if got.Why != "" {
		b.Why = first(b.Why, step+" names it, but "+got.Why)
	}
}

// mayRunBaseline is the first call of job that may run gragas baseline and that
// gragas does not follow, "" where there is none.
func mayRunBaseline(read func(string) ([]byte, error), folder string, job *ordered.Map, where string) string {
	if what := callsUnread(job); what != "" {
		return where + " runs " + what
	}
	for _, step := range ordered.Maps(job.List("steps")) {
		if called := namingBaseline(read, folder, step.Str("run")); called != "" {
			return "a step of " + where + " calls " + called + ", which names gragas baseline"
		}
	}
	return ""
}

// baselineNamed is a line that names gragas baseline, whatever stands around it.
var baselineNamed = regexp.MustCompile(`(^|[^.A-Za-z0-9_-])gragas(\.exe)?["']?([ \t]+-\S+)*[ \t]+["']?baseline\b`)

// baselineStep is what step says of gragas baseline --check for tool, in a job
// whose failing jobWhy says may not count.
func baselineStep(step jobStep, jobWhy, tool string) BaselineCI {
	var named, unreadable []string
	for _, line := range joinedLines(step.text) {
		parts, whole := shellLine(line)
		if whole {
			line = uncommented(line, parts, whole)
		} else if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if !baselineNamed.MatchString(line) || !forTool(shellWords(line), tool) {
			continue
		}
		named = append(named, line)
		if !whole {
			unreadable = append(unreadable, line)
		}
	}
	switch why := first(jobWhy, step.why); {
	case len(named) == 0:
		return BaselineCI{}
	case why != "":
		return BaselineCI{Why: why}
	case step.filled:
		return BaselineCI{Unread: "holds a ${{ }} and names gragas baseline"}
	}
	why := "gragas reads no call of it with --check there"
	// runs reads a line at a time, so it takes the lines as the calls were
	// found in them
	read := step.heldText
	read.text = strings.Join(joinedLines(step.text), "\n")
	for _, call := range baselineCalls(step.text, tool) {
		ok, not := runs(read, call)
		if ok {
			return BaselineCI{Runs: true}
		}
		why = first(not, why)
	}
	if len(unreadable) > 0 {
		return BaselineCI{Unread: "names gragas baseline in a line gragas cannot read"}
	}
	return BaselineCI{Why: why}
}

// commandsOf are the words of each command of a shell text that gragas reads.
func commandsOf(text string) (out [][]string) {
	for _, line := range joinedLines(text) {
		parts, whole := shellLine(line)
		if !whole {
			continue
		}
		for _, p := range parts {
			out = append(out, shellWords(p.text))
		}
	}
	return out
}

// baselineCalls are the calls of gragas baseline --check for tool in text, each
// from its program on: one with no --tool is for whichever tool wrote the
// report.
func baselineCalls(text, tool string) (out []string) {
	call := plainCall{program: "gragas", verb: "baseline", option: "--check"}
	for _, line := range joinedLines(text) {
		parts, whole := shellLine(line)
		if !whole {
			continue
		}
		for _, p := range parts {
			from := 0
			for i, w := range shellWords(p.text) {
				at := from + max(0, strings.Index(p.text[from:], w))
				from = at + len(w)
				args := shellWords(p.text)[i+1:]
				if call.starts(w) && call.hasVerb(args) && slices.ContainsFunc(args, call.turnsOn) && forTool(args, tool) {
					out = append(out, p.text[at:])
					break
				}
			}
		}
	}
	return out
}

func forTool(args []string, tool string) bool {
	for i, a := range args {
		named, joined := strings.CutPrefix(unquoted(a), "--tool=")
		if !joined {
			if unquoted(a) != "--tool" || i+1 == len(args) {
				continue
			}
			named = unquoted(args[i+1])
		}
		return named == tool || strings.Contains(named, "$")
	}
	return true
}

// namingBaseline is the first file of the project that a command of text calls
// and that names gragas baseline, "" where there is none.
func namingBaseline(read func(string) ([]byte, error), folder, text string) string {
	for _, words := range commandsOf(text) {
		name, _ := program(words)
		files := callFiles(toolName(name))
		for _, w := range words {
			if w = unquoted(w); strings.HasSuffix(w, ".sh") || strings.HasPrefix(w, "./") {
				files = append(files, strings.TrimPrefix(w, "./"))
			}
		}
		for _, f := range files {
			file, data, err := calledFile(read, folder, f)
			if err == nil && strings.Contains(string(data), "gragas") && strings.Contains(string(data), "baseline") {
				return file
			}
		}
	}
	return ""
}
