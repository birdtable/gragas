package project

import (
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// CIRun is what one workflow, or one job of it, says of a command.
type CIRun struct {
	// Held is whether a job runs the command for every change, so that its
	// failing fails the job.
	Held bool
	// Fault is why the first job that names the command does not, empty where
	// none names it.
	Fault string
	// After is the step of that job that writes the PATH or the environment,
	// with the job's name, where the command stands after it and Fault is that
	// alone.
	After string
	// Unread is what of the workflow gragas cannot read and may run the
	// command, empty where it read it all.
	Unread string
	// Plain is the source line of the first call of the command that leaves its
	// last option out (gragas check, of gragas check --ci), whatever starts its
	// job, 0 where there is none.
	Plain int
	// Unjudged is why gragas cannot say whether there is such a call: the
	// workflow cannot be read, or a text names one in a way it does not judge.
	Unjudged string
	// OverLimit is the refusal of a workflow past a YAML limit, empty otherwise.
	OverLimit string
}

// ReadCIRun reads the workflow data in file for a job that runs command, by the
// conditions a project's own check in a job is held to. It runs nothing, and
// what the command itself calls is not read. The command has to run in folder,
// a slash path from the tree's root, "." the root itself.
func (ws Words) ReadCIRun(file string, data []byte, command, folder string) CIRun {
	if ws.Missing() != "" {
		return CIRun{Unread: ws.notJudged(), Unjudged: ws.notJudged()}
	}
	v, err := ordered.ParseTextKeys(data)
	top, ok := v.(*ordered.Map)
	if errors.Is(err, ordered.ErrOverLimit) {
		why := file + " is not read: " + err.Error()
		return CIRun{OverLimit: why, Unjudged: why}
	}
	if err != nil || !ok {
		why := file + " cannot be read as a mapping"
		return CIRun{Unread: why, Unjudged: why}
	}
	out := plainCalls(file, top, data, command)
	// a workflow no change starts runs nothing before main, whatever it calls
	started := startedByAChange(top.Val("on"))
	jobs := sub(top, "jobs")
	for _, name := range jobs.Keys() {
		job := jobs.Sub(name)
		if job == nil {
			continue
		}
		if what := callsUnread(job); started && what != "" {
			out.Unread = first(out.Unread, fmt.Sprintf("the job %s in %s runs %s, which gragas does not read", name, file, what))
		}
		if !namedInAStep(job, command) {
			continue
		}
		why, after := ws.jobRuns(model.HeldCheck{Command: command, Wired: model.HeldWired{File: file, Name: name}}, data, folder)
		if why == "" {
			return CIRun{Held: true, Plain: out.Plain, Unjudged: out.Unjudged}
		}
		if out.Fault == "" {
			out.Fault = why
			if after != "" {
				out.After = after + " of the job " + ownLine(name)
			}
		}
	}
	return out
}

// plainCalls is what the workflow top and its jobs say of calls of command that
// leave its option out.
func plainCalls(file string, top *ordered.Map, data []byte, command string) CIRun {
	var out CIRun
	call, ok := withoutOption(command)
	if !ok {
		return out
	}
	out.Unjudged = call.handedOn(file, "the workflow", top, data, "env")
	jobs := sub(top, "jobs")
	for _, name := range jobs.Keys() {
		if job := jobs.Sub(name); job != nil {
			line, unjudged := call.in(file, name, job, data)
			if out.Plain == 0 {
				out.Plain = line
			}
			out.Unjudged = first(out.Unjudged, unjudged)
		}
	}
	return out
}

// jobRuns is why the job h names does not run its command so that the
// command's failing fails the job, empty where it does, and the step that
// writes where that alone is why.
func (ws Words) jobRuns(h model.HeldCheck, data []byte, folder string) (why, after string) {
	texts, err := ws.jobTexts(h, data, folder)
	if err != nil {
		if w, ok := errors.AsType[*writtenError](err); ok {
			after = w.after
		}
		return err.Error(), after
	}
	fault := ""
	for _, t := range texts {
		held, why := runs(t, h.Command)
		if held {
			return "", ""
		}
		fault = first(fault, why)
	}
	return fmt.Sprintf("%s in %s does not run %q so that its failing counts: %s", h.Wired.Name, h.Wired.File, h.Command, fault), ""
}

// callsUnread is what job calls that may run any command of the project and
// that gragas does not read, empty where there is none: another workflow, or an
// action the project holds itself. An action of another repository is let by,
// since every job has one that checks the tree out.
func callsUnread(job *ordered.Map) string {
	if job.Str("uses") != "" {
		return "another workflow"
	}
	for _, step := range ordered.Maps(job.List("steps")) {
		if uses := step.Str("uses"); strings.HasPrefix(uses, "./") {
			return "the project's own action " + uses
		}
	}
	return ""
}

// CICallsUnread is callsUnread for the workflow data, whatever starts it: the
// first thing a job of it calls that may start any file and that gragas does not
// read, empty where there is none, and for data that is no workflow, which
// ReadCIPlaces says.
func CICallsUnread(data []byte) string {
	v, err := ordered.ParseTextKeys(data)
	top, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return ""
	}
	jobs := sub(top, "jobs")
	for _, name := range jobs.Keys() {
		if job := jobs.Sub(name); job != nil {
			if what := callsUnread(job); what != "" {
				return what
			}
		}
	}
	return ""
}

// namedInAStep is whether the text of a step of job holds command.
func namedInAStep(job *ordered.Map, command string) bool {
	for _, step := range ordered.Maps(job.List("steps")) {
		if strings.Contains(plugin.SameQuotes(step.Str("run"), command), command) {
			return true
		}
	}
	return false
}
