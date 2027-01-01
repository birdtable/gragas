package project

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// heldText is one text of a wired entry. ends is whether a failing command
// ends it from its first line on, with no set -e of its own.
type heldText struct {
	text string
	ends bool
	// goPath is the usual PATH lines where a shell reads the text and nothing says where GOPATH
	// is, so that a Go project's own PATH line changes nothing gragas reads.
	goPath []string
}

// wiredTexts are the texts of the entry h is wired in, and apart from them
// those git runs only under a condition.
func (ws Words) wiredTexts(h model.HeldCheck, data []byte) ([]heldText, []conditioned, error) {
	if kindOfWired(h.Wired.File) == wiredWorkflow {
		texts, err := ws.jobTexts(h, data, "")
		return texts, nil, err
	}
	r, err := entryTexts(h.Wired, data)
	if err != nil {
		return nil, nil, err
	}
	out := make([]heldText, 0, len(r.texts))
	hook := kindOfWired(h.Wired.File) == wiredHook
	for _, t := range r.texts {
		out = append(out, heldText{text: t, ends: hook && shebangEnds(t)})
	}
	return out, r.under, nil
}

// jobTexts are the run texts of the job h names in a CI workflow: of each step
// that every run of the job runs, in the root's folder, or, where folder is not
// empty, in that folder of the tree and no other. The error says why the
// job holds nothing: no change starts it, it can be skipped, or it can be
// green when a step fails. Whether the forge asks for the job before a merge
// is no fact of the file, and is not read.
func (ws Words) jobTexts(h model.HeldCheck, data []byte, folder string) ([]heldText, error) {
	file, name := h.Wired.File, h.Wired.Name
	v, err := ordered.ParseTextKeys(data)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", file, err)
	}
	top, ok := v.(*ordered.Map)
	if !ok {
		return nil, fmt.Errorf("%s is not a mapping", file)
	}
	if key := writtenTwice(top); key != "" {
		return nil, fmt.Errorf("%s holds the key %s twice in one mapping, so the CI refuses it", file, key)
	}
	jobs := sub(top, "jobs")
	job := jobs.Sub(name)
	if job == nil {
		return nil, fmt.Errorf("%s has no job %s", file, name)
	}
	if !startedByAChange(top.Val("on")) {
		return nil, fmt.Errorf("%s holds nothing: no push, pull request or merge queue starts it whatever files changed", file)
	}
	fault := func(why string) error {
		return fmt.Errorf("%s in %s does not run %q so that its failing counts: %s", name, file, h.Command, why)
	}
	if why := jobPasses(top, jobs, job, folder); why != "" {
		return nil, fault(why)
	}
	var out []heldText
	skipped, named := "", false
	steps, write := ws.jobSteps(top, job, folder)
	for _, step := range steps {
		why := step.why
		if why == "" && step.filled {
			why = "its step's text holds a ${{ }}, which the CI fills in before a shell reads it, with whatever stands there: hand the value over in env"
		}
		switch holds := strings.Contains(step.text, h.Command); {
		case why == "":
			out = append(out, step.heldText)
			named = named || holds
		case holds:
			skipped = first(skipped, why)
		}
	}
	if skipped != "" && !named {
		// the step holds the command and nothing but the write spoils it
		if skipped == write.why {
			return nil, &writtenError{fault(skipped), write.step}
		}
		return nil, fault(skipped)
	}
	return out, nil
}

// jobStep is a step of a job that runs a text: why its failing may not count,
// "" where nothing says so, and whether the CI fills a part of the text in.
type jobStep struct {
	heldText
	why    string
	filled bool
}

// jobSteps are the steps of job that run a text, and the step that writes what
// a later one reads.
func (ws Words) jobSteps(top, job *ordered.Map, folder string) ([]jobStep, wrote) {
	var out []jobStep
	moved, steps := ws.movesGoPath(top, job), ordered.Maps(job.List("steps"))
	write := ws.firstWrite(steps, moved)
	for i, step := range steps {
		text, ok := step.Val("run").(string)
		if !ok {
			continue
		}
		why := first(onCondition(step), carried(step, "its step has ", "continue-on-error"))
		why = first(why, first(elsewhere(top, job, step, folder), stepShell(top, job, step)))
		why = first(why, first(write.stops(i), shellEnv(step)))
		out = append(out, jobStep{heldText{text: text, ends: true, goPath: ws.goPath(!moved)}, why, strings.Contains(text, "${{")})
	}
	return out, write
}

// writtenError is the fault of a job whose command stands in a step, and only
// an earlier step, after, that writes the PATH or the environment spoils it.
type writtenError struct {
	error
	after string
}

// writtenTwice is a key some mapping in v holds twice, empty where none does.
func writtenTwice(v any) string {
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			if key := writtenTwice(x); key != "" {
				return key
			}
		}
	case *ordered.Map:
		if r := t.Repeats(); len(r) > 0 {
			return r[0].Key
		}
		for _, k := range t.Keys() {
			if key := writtenTwice(t.Val(k)); key != "" {
				return key
			}
		}
	}
	return ""
}

// startedByAChange is whether one event at least of a workflow's on starts it
// for a change, whatever files the change touches.
func startedByAChange(on any) bool {
	switch t := on.(type) {
	case string:
		return changeEvent(t, nil)
	case []any:
		return slices.ContainsFunc(ordered.Strings(t), func(name string) bool { return changeEvent(name, nil) })
	case *ordered.Map:
		return slices.ContainsFunc(t.Keys(), func(name string) bool { return changeEvent(name, t.Sub(name)) })
	default:
		return false
	}
}

// changeEvent is whether the event name, narrowed by with, starts a workflow
// for a change whatever files it touches. The branches it names are the
// project's to choose, and are not judged.
func changeEvent(name string, with *ordered.Map) bool {
	if with == nil {
		with = ordered.NewMap(0)
	}
	has := func(keys ...string) bool {
		return slices.ContainsFunc(keys, func(k string) bool { _, ok := with.Get(k); return ok })
	}
	if has("paths", "paths-ignore") {
		return false
	}
	switch name {
	case "merge_group":
		return true
	case "push":
		return !has("tags", "tags-ignore") || has("branches", "branches-ignore")
	case "pull_request":
		// one never pushed to again is opened alone, and a later commit is synchronize
		types := ordered.Strings(with.List("types"))
		return !has("types") || slices.Contains(types, "opened") && slices.Contains(types, "synchronize")
	default:
		return false
	}
}

// jobPasses is why a run of the workflow can skip job, run it in another
// folder or call it green when a step fails, empty where it cannot.
func jobPasses(top, jobs, job *ordered.Map, folder string) string {
	if why := carried(job, "the job has ", "if", "continue-on-error"); why != "" {
		return why
	}
	for _, m := range []*ordered.Map{top, job} {
		if folder != "" {
			break // each step is held to the folder itself
		}
		if why := carried(sub(sub(m, "defaults"), "run"), "its defaults have ", "working-directory"); why != "" {
			return why
		}
	}
	for _, m := range []*ordered.Map{top, job, sub(job, "container")} {
		if why := shellEnv(m); why != "" {
			return why
		}
	}
	if why := otherTree(job); why != "" {
		return why
	}
	// a job that needs a skipped one is skipped, and a skipped job is green
	next, seen := needs(job), map[string]bool{}
	for len(next) > 0 {
		name := next[0]
		next = next[1:]
		if seen[name] {
			continue
		}
		seen[name] = true
		needed := jobs.Sub(name)
		if needed == nil {
			return fmt.Sprintf("it needs the job %s, which is not there", name)
		}
		if why := carried(needed, fmt.Sprintf("it needs the job %s, which has ", name), "if"); why != "" {
			return why
		}
		next = append(next, needs(needed)...)
	}
	return ""
}

// stringValue is v where it is a text, and empty where it is anything else.
func stringValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// onCondition is why a step may be skipped, empty where it has no if, or one
// that only runs it in more cases.
func onCondition(step *ordered.Map) string {
	v, ok := step.Get("if")
	if !ok {
		return ""
	}
	text := stringValue(v)
	if in, ok := strings.CutPrefix(strings.TrimSpace(text), "${{"); ok {
		text, _ = strings.CutSuffix(in, "}}")
	}
	if text = strings.TrimSpace(text); text == "!cancelled()" || text == "always()" {
		return ""
	}
	return "its step has if"
}

// elsewhere is why a step does not run in folder, a slash path from the tree's
// root and "." the root itself, empty where it does. With no folder given a
// step that names one at all is refused.
func elsewhere(top, job, step *ordered.Map, folder string) string {
	if folder == "" {
		return carried(step, "its step has ", "working-directory")
	}
	for _, at := range []struct {
		m    *ordered.Map
		lead string
	}{
		{step, "its step has"},
		{sub(sub(job, "defaults"), "run"), "its defaults have"},
		{sub(sub(top, "defaults"), "run"), "its defaults have"},
	} {
		v, ok := at.m.Get("working-directory")
		if !ok {
			continue
		}
		// only a text names a folder: a number or a list is not the project's
		named := stringValue(v)
		dir := strings.TrimSuffix(strings.TrimPrefix(named, "./"), "/")
		if named != "" && (dir == folder || folder == "." && dir == "") {
			return ""
		}
		return at.lead + " a working-directory that is not the project's folder, " + folder
	}
	if folder != "." {
		return "its step runs at the tree's root and the project is in " + folder + ": write working-directory: " + folder
	}
	return ""
}

// shellEnv is why the env of m can run a file before a step's text, turn the
// shell's options or name another program, empty where it does none of these.
// A Windows runner takes the names in any case.
func shellEnv(m *ordered.Map) string {
	v, ok := m.Get("env")
	if !ok || v == nil {
		return ""
	}
	env, ok := v.(*ordered.Map)
	if !ok {
		return "an env of it is no list of names, so gragas cannot say what it sets"
	}
	for _, k := range env.Keys() {
		if slices.Contains([]string{"BASH_ENV", "SHELLOPTS", "BASHOPTS", "PATH"}, strings.ToUpper(k)) {
			return "an env of it sets " + k
		}
	}
	return ""
}

// changeRef is whether a checkout's ref is an expression that names the change
// itself. github.head_ref is none: a fork's branch may be named as one here.
func changeRef(ref string) bool {
	return slices.Contains([]string{"${{github.sha}}", "${{github.ref}}", "${{github.event.pull_request.head.sha}}"},
		strings.ToLower(strings.Join(strings.Fields(ref), "")))
}

// otherTree is why a checkout of the job can put another tree than the
// change's at the root, or the change somewhere else, empty where none says so.
// The CI reads an action's name and its inputs in any case.
func otherTree(job *ordered.Map) string {
	for _, step := range ordered.Maps(job.List("steps")) {
		action, _, _ := strings.Cut(step.Str("uses"), "@")
		if !strings.EqualFold(action, "actions/checkout") {
			continue
		}
		with := sub(step, "with")
		for _, k := range with.Keys() {
			switch strings.ToLower(k) {
			case "repository", "path":
				return "its checkout has " + k
			case "ref":
				if !changeRef(with.Str(k)) {
					return "its checkout has a ref that may name a tree without the change: take it out, or write ${{ github.sha }}"
				}
			}
		}
	}
	return ""
}

func needs(job *ordered.Map) []string {
	if one := job.Str("needs"); one != "" {
		return []string{one}
	}
	return ordered.Strings(job.List("needs"))
}

// carried is lead and the first of keys that m holds, whatever its value,
// empty where it holds none.
func carried(m *ordered.Map, lead string, keys ...string) string {
	if k := firstKey(m, keys); k != "" {
		return lead + k
	}
	return ""
}

// stepShell is why gragas cannot read the text of a step, empty where its shell
// is bash or sh: the CI starts both with -e, so they end at the first command
// that fails. Where no shell is named it takes PowerShell on a Windows runner,
// and only a runner of the CI's own says by its label that it is none.
func stepShell(top, job, step *ordered.Map) string {
	for _, at := range []struct {
		m    *ordered.Map
		lead string
	}{
		{step, "its step has"},
		{sub(sub(job, "defaults"), "run"), "its defaults have"},
		{sub(sub(top, "defaults"), "run"), "its defaults have"},
	} {
		v, ok := at.m.Get("shell")
		if !ok {
			continue
		}
		if v == "bash" || v == "sh" {
			return ""
		}
		return at.lead + " a shell that is neither bash nor sh, and gragas reads no other"
	}
	labels := sub(job, "runs-on")
	runners := slices.Concat(ordered.Strings(job.List("runs-on")), ordered.Strings(labels.List("labels")),
		[]string{job.Str("runs-on"), labels.Str("labels")})
	known := func(r string) bool { return strings.HasPrefix(r, "ubuntu-") || strings.HasPrefix(r, "macos-") }
	windows := func(r string) bool { return strings.Contains(strings.ToLower(r), "windows") }
	if !slices.ContainsFunc(runners, known) || slices.ContainsFunc(runners, windows) {
		return "its step names no shell, and a Windows runner then takes another than bash: write shell: bash"
	}
	return ""
}
