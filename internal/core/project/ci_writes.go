package project

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// A step can set the environment and the PATH of every step after it by
// writing to the file GITHUB_ENV or GITHUB_PATH names, so no command after
// such a step is read as run. An action a step uses may write there too, and
// no reader of the workflow sees that.

// ownWrite is whether line is one init's own workflow writes there, word for
// word.
func (ws Words) ownWrite(line string) bool {
	return slices.Contains(ws.OwnWrites, line)
}

// writtenBy is why no command is read as run after the step that writes: at
// says which line of it or which value, and the way out follows.
func writtenBy(step, at string) string {
	return "its " + step + " writes to GITHUB_ENV or GITHUB_PATH " + at + ", which can change what a later step runs: " +
		`install the program into $RUNNER_TEMP/gragas-bin and write the line echo "$RUNNER_TEMP/gragas-bin" >> "$GITHUB_PATH" word for word, which gragas reads as its own, ` +
		"or put the step in a job of its own, or after the steps that run a check"
}

// stepCalled is a step as a finding names it: by its name, or else by its
// number in the job, from 1.
func stepCalled(step *ordered.Map, i int) string {
	if name := ownLine(step.Str("name")); name != "" {
		return `step "` + name + `"`
	}
	return "step " + strconv.Itoa(i+1)
}

// ownLine is a project's own words on one line, with nothing a screen hides.
func ownLine(text string) string {
	return model.Shown(strings.Join(strings.Fields(text), " "))
}

// wrote is the first of a job's steps that writes: its place among them, what a
// finding calls it, and why nothing after it is read as run.
type wrote struct {
	at        int
	step, why string
}

// stops is why the step at i is not read, "" for the step that writes and each
// before it.
func (w wrote) stops(i int) string {
	if i <= w.at {
		return ""
	}
	return w.why
}

// firstWrite is that step of steps. Where none writes, why is "" and no step
// comes after at.
func (ws Words) firstWrite(steps []*ordered.Map, moved bool) wrote {
	for i, step := range steps {
		if at := ws.writesEnv(step, moved); at != "" {
			name := stepCalled(step, i)
			return wrote{i, name, writtenBy(name, at)}
		}
	}
	return wrote{at: len(steps)}
}

// writesEnv says where step names one of those files, by its variable or by
// the expression for it: on a line of its run that is none of init's or in a
// value of its env, and "" where it does neither. Where moved, init's line that
// names GOPATH is a write too.
func (ws Words) writesEnv(step *ordered.Map, moved bool) string {
	for line := range strings.Lines(step.Str("run")) {
		line = strings.TrimSpace(line)
		if envFile.MatchString(line) && (!ws.ownWrite(line) || moved && strings.Contains(line, "GOPATH")) {
			return "on the line `" + ownLine(line) + "`"
		}
	}
	env := sub(step, "env")
	for _, k := range env.Keys() {
		if envFile.MatchString(env.Str(k)) {
			return "in its env " + ownLine(k)
		}
	}
	return ""
}

// goMoved is a line that says where GOPATH is, or the home or the settings
// folder it is found under.
var goMoved = regexp.MustCompile(`\b(GOPATH|GOENV|HOME|XDG_CONFIG_HOME)\+?=|\bgo\s+env\s+(-\S+\s+)*-w\b`)

// movesGoPath is whether the workflow, the job or a step of it says where
// GOPATH is: its folder of programs can then be one of the project's own.
func (ws Words) movesGoPath(top, job *ordered.Map) bool {
	steps := ordered.Maps(job.List("steps"))
	maps := append([]*ordered.Map{top, job, job.Sub("container")}, steps...)
	named := func(k string) bool { return slices.Contains(ws.GoPathPlaces, k) }
	return slices.ContainsFunc(maps, func(m *ordered.Map) bool { return m != nil && slices.ContainsFunc(sub(m, "env").Keys(), named) }) ||
		slices.ContainsFunc(steps, func(step *ordered.Map) bool { return goMoved.MatchString(step.Str("run")) })
}

var envFile = regexp.MustCompile(`GITHUB_(ENV|PATH)|(?i:github\.(env|path))\b|(?i:github)\s*\[`)
