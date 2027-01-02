package audit

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/ordered"
)

// TaskTargets reads the Taskfile once and answers for a task of it with the
// commands go-task runs for it, and why they are not all read. What the tier
// audit finds on the way is thrown away.
func TaskTargets(in TierInput) func(name string) (Target, string) {
	none := func(why string) func(string) (Target, string) {
		return func(string) (Target, string) { return Target{}, why }
	}
	i := slices.IndexFunc(in.Sources, func(s Source) bool { return s.Tool == TaskTool })
	if i < 0 {
		return none(noTaskRunner)
	}
	c := find(in.Repo, in.Sources[i])
	if !c.Present {
		return none("there is no " + c.File)
	}
	v, err := ordered.ParseTaskfile(c.Data)
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return none(noMapping(c.File, err))
	}
	t := &tierRun{in: in, file: c.File, data: c.Data, doc: doc, res: &Result{}}
	if v, ok := doc.Get("set"); ok && noexec(v) {
		return none(c.File + " sets noexec, so no command of it runs")
	}
	t.loadScopes()
	t.forceVars()
	root := envOf(doc)
	_, dotenv := doc.Get("dotenv")
	return func(name string) (Target, string) {
		if _, task, _ := t.taskOf("", name); task == nil {
			return Target{}, c.File + " has no task " + name
		}
		t.varCall, t.dotenv, t.missing, t.ring, t.stack = false, dotenv, "", "", nil
		out := Target{File: c.File}
		for _, cmd := range t.call("", name, 0, map[string]bool{}) {
			out.Runs = append(out.Runs, TargetRun{
				Text: taskExe.ReplaceAllString(cmd.text, "task"), Forgiven: cmd.skip != "",
				Pipefail: cmd.pipefail, Vars: slices.Concat(root, cmd.env), Away: cmd.away,
			})
		}
		switch {
		case t.ring != "":
			return out, t.ring
		case t.missing != "":
			return out, c.File + " has no task " + t.missing
		case t.dotenv:
			return out, c.File + " sets variables from dotenv files, which are not read"
		case t.varCall:
			return out, "a task is called by a name that holds a variable, which is not expanded"
		case t.unseen:
			return out, "an include of " + c.File + " is not read"
		}
		return out, ""
	}
}

// envOf is the env: of a Taskfile or of a task, each NAME=value.
func envOf(m *ordered.Map) []string {
	env := m.Sub("env")
	if env == nil {
		return nil
	}
	var out []string
	for _, k := range env.Keys() {
		v, _ := env.Get(k)
		switch v.(type) {
		case *ordered.Map, []any:
			out = append(out, k+"="+unknownWord)
		default:
			out = append(out, k+"="+template.ReplaceAllLiteralString(fmt.Sprint(v), unknownWord))
		}
	}
	return out
}
