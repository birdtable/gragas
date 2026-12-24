package project

import (
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// A step can set the environment and the PATH of every step after it by
// writing to the file GITHUB_ENV or GITHUB_PATH names, so no command after
// such a step is read as run. An action a step uses may write there too, and
// no reader of the workflow sees that.

// ownWrite is whether line is one init's own workflow writes there, word for
// word.
func ownWrite(line string) bool {
	switch line {
	case `echo "$(go env GOPATH)/bin" >> "$GITHUB_PATH"`,
		`echo "$RUNNER_TEMP/gragas-bin" >> "$GITHUB_PATH"`,
		`echo "XDG_STATE_HOME=$RUNNER_TEMP/gragas-state" >> "$GITHUB_ENV"`:
		return true
	}
	return false
}

const written = "a step before it writes to GITHUB_ENV or GITHUB_PATH, which can change what a later step runs: put the step in a job of its own, or before the step that writes"

// writesEnv is whether step names one of those files, by its variable or by
// the expression for it, on a line of its run that is none of init's or in a
// value of its env. Where moved, init's line that names GOPATH is a write too.
func writesEnv(step *ordered.Map, moved bool) bool {
	for line := range strings.Lines(step.Str("run")) {
		line = strings.TrimSpace(line)
		if envFile.MatchString(line) && (!ownWrite(line) || moved && strings.Contains(line, "GOPATH")) {
			return true
		}
	}
	env := sub(step, "env")
	return slices.ContainsFunc(env.Keys(), func(k string) bool { return envFile.MatchString(env.Str(k)) })
}

// goMoved is a line that says where GOPATH is, or the home or the settings
// folder it is found under.
var goMoved = regexp.MustCompile(`\b(GOPATH|GOENV|HOME|XDG_CONFIG_HOME)\+?=|\bgo\s+env\s+(-\S+\s+)*-w\b`)

// movesGoPath is whether the workflow, the job or a step of it says where
// GOPATH is: its folder of programs can then be one of the project's own.
func movesGoPath(top, job *ordered.Map) bool {
	steps := ordered.Maps(job.List("steps"))
	maps := append([]*ordered.Map{top, job, job.Sub("container")}, steps...)
	named := func(k string) bool { return slices.Contains([]string{"GOPATH", "GOENV", "HOME", "XDG_CONFIG_HOME"}, k) }
	return slices.ContainsFunc(maps, func(m *ordered.Map) bool { return m != nil && slices.ContainsFunc(sub(m, "env").Keys(), named) }) ||
		slices.ContainsFunc(steps, func(step *ordered.Map) bool { return goMoved.MatchString(step.Str("run")) })
}

var envFile = regexp.MustCompile(`GITHUB_(ENV|PATH)|(?i:github\.(env|path))\b|(?i:github)\s*\[`)
