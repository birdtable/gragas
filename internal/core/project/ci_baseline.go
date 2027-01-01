package project

// Whether CI runs gragas baseline --check for a tool of the record. The line
// names a report of the project's own, so it is known by its words and not held
// to one text, as a command gragas writes is.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// BaselineCI is what a workflow says of gragas baseline --check for a tool.
type BaselineCI struct {
	// Runs is whether a step runs it, so that its failing fails the job.
	Runs bool
	// Unread is a call that may run it and that gragas does not read, "" where
	// there is none.
	Unread string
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
	if !startedByAChange(top.Val("on")) {
		return out
	}
	jobs := sub(top, "jobs")
	for _, name := range jobs.Keys() {
		job := jobs.Sub(name)
		if job == nil {
			continue
		}
		if what := callsUnread(job); what != "" {
			out.Unread = first(out.Unread, "the job "+ownLine(name)+" in "+file+" runs "+what)
		}
		texts, err := ws.jobTexts(model.HeldCheck{Wired: model.HeldWired{File: file, Name: name}}, data, folder)
		if err == nil && slices.ContainsFunc(texts, func(t heldText) bool { return checksBaseline(t.text, tool) }) {
			return BaselineCI{Runs: true}
		}
		for _, step := range ordered.Maps(job.List("steps")) {
			if called := namingBaseline(read, folder, step.Str("run")); called != "" {
				out.Unread = first(out.Unread, "a step of the job "+ownLine(name)+" in "+file+" calls "+called+", which names gragas baseline")
			}
		}
	}
	return out
}

// commandsOf are the words of each command of a shell text that gragas reads,
// and whether its failing is lost: to a ||, into a pipe or behind a &.
func commandsOf(text string) (out [][]string, caught []bool) {
	for _, line := range joinedLines(text) {
		parts, whole := shellLine(line)
		if !whole {
			continue
		}
		for _, p := range parts {
			lost := p.end == "|" || p.end == "&" || strings.Contains(line, "||")
			out, caught = append(out, shellWords(p.text)), append(caught, lost)
		}
	}
	return out, caught
}

// checksBaseline says whether a command of text is gragas baseline --check for
// tool: one with no --tool is for whichever tool wrote the report.
func checksBaseline(text, tool string) bool {
	call := plainCall{program: "gragas", verb: "baseline", option: "--check"}
	commands, caught := commandsOf(text)
	for at, words := range commands {
		for i, w := range words {
			args := words[i+1:]
			if !call.starts(w) || !call.hasVerb(args) {
				continue
			}
			if name, _ := program(words); i > 0 && onlyNames(name) || caught[at] {
				break
			}
			if slices.ContainsFunc(args, call.turnsOn) && forTool(args, tool) {
				return true
			}
		}
	}
	return false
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
	commands, _ := commandsOf(text)
	for _, words := range commands {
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
