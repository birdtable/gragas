package project

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// A line that runs a file of the installed release is safe in one place alone:
// directly after the step that held that release to the lock, as the last step
// of a job that has nothing to take. A step between the two could change what
// was held, and one after it would run in a folder the release's own code has
// written to.

// CILine is the line looked for, with every word filled.
type CILine struct {
	// Text is the whole line.
	Text string
	// Start is the word of Text that names the file it starts. A step whose
	// text holds it is a place of the line, however the rest is written.
	Start string
	// Table is the digest in Text.
	Table string
	// Check is the command that has to run in the step before.
	Check string
	// Folder is the project's, a slash path from the tree's root, "." the root.
	Folder string
}

// CIPlace is one step of a workflow that starts the line's file.
type CIPlace struct {
	Job string
	// Line is the source line of the step's run.
	Line int
	// Stands is whether the step's text is the line and nothing else.
	Stands bool
	// Old is the digest that stands where the line's own belongs, empty where
	// the step's text differs in more than that, or not at all.
	Old string
	// Unsafe is why the file may not be started there, empty where it may.
	Unsafe string
	// Loose is why a failing of it does not count, empty where it does.
	Loose string
}

// names is whether text names the line's file.
func (l CILine) names(text string) bool { return strings.Contains(text, l.Start) }

// Held is whether the line stands there, safely, and its failing counts.
func (p CIPlace) Held() bool { return p.Stands && p.Unsafe == "" && p.Loose == "" }

// ReadCIPlaces is every place of the line in the workflow data, in the file's
// order: a safe one hides no unsafe one. unread is why the workflow could not
// be read. It runs nothing, and what a step calls is not read.
func (ws Words) ReadCIPlaces(data []byte, line CILine) (places []CIPlace, unread string) {
	if ws.Missing() != "" {
		return nil, ws.notJudged()
	}
	if line.Text == "" || line.Start == "" || line.Check == "" {
		return nil, "there is no line to look for"
	}
	v, err := ordered.ParseTextKeys(data)
	top, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return nil, "it cannot be read as a mapping"
	}
	jobs := sub(top, "jobs")
	for _, name := range jobs.Keys() {
		job := jobs.Sub(name)
		if job == nil {
			continue
		}
		steps := ordered.Maps(job.List("steps"))
		for i, step := range steps {
			if line.names(step.Str("run")) {
				p := ws.place(top, job, steps, i, line)
				p.Job, p.Loose = name, first(p.Loose, jobPasses(top, jobs, job, line.Folder))
				places = append(places, p)
			}
			if holds(step.Val("with"), line.names) {
				places = append(places, CIPlace{Job: name, Line: step.KeyLine("with"),
					Unsafe: "its step hands the file to an action, and gragas cannot hold what that runs: write the line in a run of its own"})
			}
		}
	}
	return places, ""
}

// place is what the step at i of job, which names the line's file, says of it.
func (ws Words) place(top, job *ordered.Map, steps []*ordered.Map, i int, line CILine) CIPlace {
	text := plugin.SameQuotes(strings.TrimSpace(steps[i].Str("run")), line.Text)
	p := CIPlace{Line: steps[i].KeyLine("run"), Stands: text == line.Text, Old: line.oldTable(text)}
	p.Unsafe = first(jobUnsafe(top, job), ws.stepUnsafe(top, job, steps, i, line))
	if p.Unsafe == "" && !p.Stands && p.Old == "" {
		p.Unsafe = "its step holds something else than the line gragas prints: write that line alone, word for word"
	}
	if !startedByAChange(top.Val("on")) {
		p.Loose = "no push, pull request or merge queue starts its workflow whatever files changed"
	}
	return p
}

// oldTable is the digest text holds in the place of the line's own, empty where
// text is not the line with another digest.
func (l CILine) oldTable(text string) string {
	before, after, ok := strings.Cut(l.Text, l.Table)
	if !ok || l.Table == "" {
		return ""
	}
	rest, isLine := strings.CutPrefix(text, before)
	old, ends := strings.CutSuffix(rest, after)
	if !isLine || !ends || old == l.Table || !tableDigest.MatchString(old) {
		return ""
	}
	return old
}

var tableDigest = regexp.MustCompile(`^[a-z0-9]+:[0-9a-f]+$`)

// stepUnsafe is why the step at i may not start the line's file: the step
// directly before it is not a check that ends the job where it fails, or
// another comes after it.
func (ws Words) stepUnsafe(top, job *ordered.Map, steps []*ordered.Map, i int, line CILine) string {
	if i == 0 {
		return fmt.Sprintf("no step comes before it: it stands directly after the step that runs %q", line.Check)
	}
	before, moved := steps[i-1], ws.movesGoPath(top, job)
	if why := checkStep(before, line.Check, ws.goPath(!moved)); why != "" {
		return fmt.Sprintf("the step before it is not one that runs %q alone and ends the job where it fails: %s", line.Check, why)
	}
	for _, step := range []*ordered.Map{before, steps[i]} {
		why := first(carried(step, "it has ", "if", "continue-on-error"), elsewhere(top, job, step, line.Folder))
		why = first(why, first(stepShell(top, job, step), shellEnv(step)))
		if why == "" && strings.Contains(step.Str("run"), "${{") {
			why = "its text holds a ${{ }}, which the CI fills in before a shell reads it"
		}
		if why != "" {
			return fmt.Sprintf("the step at line %d can be skipped, pass where it fails or run something else: %s", step.KeyLine("run"), why)
		}
	}
	if why := ws.firstWrite(steps[:i], moved).why; why != "" {
		return why
	}
	if i != len(steps)-1 {
		return "a step comes after it, and would run what the release's code left behind: make it the job's last step"
	}
	return ""
}

// checkStep is why step does not run check as the last thing it does, so that
// its failing ends the step.
func checkStep(step *ordered.Map, check string, goPath []string) string {
	text := step.Str("run")
	_, rest, found := strings.Cut(text, check)
	if !found {
		return "it does not run it"
	}
	if rest = strings.TrimRight(rest, " \t\r\n"); rest != "" && !addsToCheck(check, rest) {
		return "it holds something after it"
	}
	if leavesRunning(text) {
		return "it leaves a program running in the background, which could change what check held: take the & or &> out"
	}
	if held, why := runs(heldText{text: text, ends: true, goPath: goPath}, check); !held {
		return first(why, "its failing does not end the step")
	}
	return ""
}

// leavesRunning is whether a command of text goes on beside those after it: one
// that & ends, one with &>, which sh reads as an & and a redirection, or one
// with an & in a command it fills in. A line that cannot be read is runs's to
// refuse.
func leavesRunning(text string) bool {
	for line := range strings.Lines(text) {
		parts, _ := shellLine(strings.TrimRight(line, "\n"))
		if slices.ContainsFunc(parts, func(p shellPart) bool {
			return p.end == "&" || strings.Contains(p.text, "&>") || leavesInside(p.text)
		}) {
			return true
		}
	}
	return false
}

// leavesInside is whether part, one command that fills in another by a $( ) or
// backticks, holds an & that is no && and no redirection. One in quotes counts
// too: gragas does not tell the two apart there.
func leavesInside(part string) bool {
	if !strings.Contains(part, "$(") && !strings.Contains(part, "`") {
		return false
	}
	for i := 0; i < len(part); i++ {
		switch operatorAt(part, i) {
		case "&":
			return true
		case "&&":
			i++
		}
	}
	return false
}

// jobUnsafe is why job has something the line's file could take, or runs
// another tree or program than the one its steps name, empty where it does not.
func jobUnsafe(top, job *ordered.Map) string {
	if key := writtenTwice(top); key != "" {
		return "its workflow holds the key " + key + " twice in one mapping"
	}
	if name := foreignTrigger(top.Val("on")); name != "" {
		return "its workflow is started by " + name + ", which runs with the project's own rights for a change of anyone's"
	}
	for _, m := range []*ordered.Map{top, job, sub(job, "container")} {
		if why := shellEnv(m); why != "" {
			return why
		}
	}
	why := first(otherTree(job), jobRights(top, job))
	if why == "" && (holdsSecret(top.Val("env")) || holdsSecret(job)) {
		why = "its job can read a secret or the job's own token: keep both out of the job and of the workflow's env"
	}
	why = first(why, carried(job, "its job has ", "outputs"))
	for _, step := range ordered.Maps(job.List("steps")) {
		why = first(why, first(keepsLogin(step), restoresCache(step)))
	}
	return why
}

// foreignTrigger is the first event of a workflow's on that starts it with the
// project's rights for a change from a fork, empty where there is none.
func foreignTrigger(on any) string {
	var names []string
	switch t := on.(type) {
	case string:
		names = []string{t}
	case []any:
		names = ordered.Strings(t)
	case *ordered.Map:
		names = t.Keys()
	}
	for _, name := range names {
		if name == "pull_request_target" || name == "workflow_run" {
			return name
		}
	}
	return ""
}

// jobRights is why the job's token may do more than read the tree. A job's own
// permissions stand in the place of the workflow's, and with none written the
// repository's settings decide, which no file says.
func jobRights(top, job *ordered.Map) string {
	const want = "write permissions with contents: read and nothing else"
	v, ok := job.Get("permissions")
	if !ok {
		v, ok = top.Get("permissions")
	}
	if !ok {
		return "its job names no permissions: " + want
	}
	rights, ok := v.(*ordered.Map)
	if !ok {
		return "its job's permissions are no list of rights: " + want
	}
	for _, k := range rights.Keys() {
		if may := rights.Str(k); may != "none" && (k != "contents" || may != "read") {
			return "its job has the right " + k + ": " + want
		}
	}
	return ""
}

// secretWord is a way an expression reaches a secret or the job's token: the
// secrets by any name, and the github context by its token, by an index or
// whole, since the whole of it holds the token.
var secretWord = regexp.MustCompile(`(?i)\bsecrets\b|\bgithub\s*(\.\s*(token\b|\*)|[^\s.\w/-]|$)|\bgithub\s+[^\s.]`)

// holdsSecret is whether a text in v, a key or a value, names one in an
// expression. All that follows the first ${{ is read as one, since a }} in a
// quoted text ends none.
func holdsSecret(v any) bool {
	return holds(v, func(text string) bool {
		_, in, ok := strings.Cut(text, "${{")
		return ok && secretWord.MatchString(in)
	})
}

// holds is whether is says yes to a text in v, a key or a value.
func holds(v any, is func(string) bool) bool {
	switch t := v.(type) {
	case string:
		return is(t)
	case []any:
		return slices.ContainsFunc(t, func(e any) bool { return holds(e, is) })
	case *ordered.Map:
		return slices.ContainsFunc(t.Keys(), func(k string) bool { return is(k) || holds(t.Val(k), is) })
	default:
		return false
	}
}

// inputs are the names in with, what a step hands its action, that is says are
// meant. The CI reads them in any case, so one can stand there twice.
func inputs(with *ordered.Map, is func(string) bool) []string {
	var out []string
	for _, k := range with.Keys() {
		if is(strings.ToLower(k)) {
			out = append(out, k)
		}
	}
	return out
}

// reads is whether v is the truth value want, plain or as a text.
func reads(v any, want bool) bool { return v == want || v == strconv.FormatBool(want) }

// keepsLogin is why step leaves the job's token in the checked out tree, which
// a checkout does unless it is told not to.
func keepsLogin(step *ordered.Map) string {
	action, _, _ := strings.Cut(step.Str("uses"), "@")
	if !strings.EqualFold(action, "actions/checkout") {
		return ""
	}
	with := sub(step, "with")
	names := inputs(with, func(k string) bool { return k == "persist-credentials" })
	if len(names) == 0 || slices.ContainsFunc(names, func(k string) bool { return !reads(with.Val(k), false) }) {
		return "its checkout keeps the job's login in the tree: write persist-credentials: false"
	}
	return ""
}

// restoresCache is why step can put files of an earlier run in the job, or save
// some for a later one: by its action's name, or by an input that turns a cache
// on, or that would turn it off and does not. One an action uses unasked is not
// seen here.
func restoresCache(step *ordered.Map) string {
	action, _, _ := strings.Cut(step.Str("uses"), "@")
	if strings.Contains(strings.ToLower(action), "cache") {
		return "its job uses a saved cache, by " + action
	}
	with := sub(step, "with")
	for _, name := range inputs(with, func(k string) bool { return k == "cache" || strings.HasSuffix(k, "-cache") }) {
		switch off := turnsOff(name); {
		case reads(with.Val(name), off):
		case off:
			return "its job uses a saved cache, by the input " + name + ": write " + name + ": true"
		default:
			return "its job uses a saved cache, by the input " + name + ": take it out, or write " + name + ": false"
		}
	}
	return ""
}

// turnsOff is whether the input name, by how it begins, turns off what the rest
// of it says where it is true.
func turnsOff(name string) bool {
	return slices.ContainsFunc([]string{"skip-", "no-", "disable-"}, func(p string) bool {
		return strings.HasPrefix(strings.ToLower(name), p)
	})
}
