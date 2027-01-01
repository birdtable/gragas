package audit

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// GateTexts reads the texts the gates of the tracked files run: lefthook, the
// hook files and the workflows with their actions. The second result names
// what of them is not read.
func GateTexts(tracked []string, read func(string) (string, error), interpreters []string) ([]GateText, []GateLost) {
	g := &gateRead{read: read, interpreters: interpreters}
	for _, p := range slices.Sorted(slices.Values(tracked)) {
		dir, name := path.Dir(p), path.Base(p)
		switch {
		case isWorkflow(p):
			g.workflow(p)
		case isAction(p):
			g.action(p)
		case isHookConfig(p) && name != ".pre-commit-config.yaml":
			g.lefthook(p)
		case (dir == "hooks" || dir == ".husky" || dir == ".githooks") && gitHook(name):
			g.hookFile(p, dir == ".husky")
		}
	}
	return g.out, g.lost
}

type gateRead struct {
	read         func(string) (string, error)
	interpreters []string
	out          []GateText
	lost         []GateLost
}

// gitHook says a file of a hooks folder is one git runs.
func gitHook(name string) bool {
	return slices.Contains([]string{
		"applypatch-msg", "pre-applypatch", "post-applypatch", "pre-commit", "pre-merge-commit",
		"prepare-commit-msg", "commit-msg", "post-commit", "pre-rebase", "post-checkout", "post-merge", "pre-push",
	}, name)
}

// commitHook says a hook runs when a commit is made, before it is pushed.
func commitHook(hook string) bool {
	return slices.Contains([]string{"pre-commit", "prepare-commit-msg", "commit-msg"}, hook)
}

func isAction(p string) bool {
	name := path.Base(p)
	return strings.HasPrefix(p, ".github/actions/") && (name == "action.yml" || name == "action.yaml")
}

func (g *gateRead) lose(file, why string) {
	g.lost = append(g.lost, GateLost{File: file, Chain: []string{file}, Why: why})
}

// loseIn is lose for a part of one hook.
func (g *gateRead) loseIn(hook, file, why string) {
	g.lose(file, why)
	g.lost[len(g.lost)-1].Hook = hook
}

func (g *gateRead) document(p string) *ordered.Map {
	text, err := g.read(p)
	if err != nil {
		g.lose(p, p+" cannot be read")
		return nil
	}
	v, err := ordered.ParseTextKeys([]byte(text))
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		g.lose(p, noMapping(p, err))
		return nil
	}
	return doc
}

func (g *gateRead) hookFile(p string, husky bool) {
	text, err := g.read(p)
	if err != nil {
		g.loseIn(path.Base(p), p, p+" cannot be read")
		return
	}
	line := shebang.FindString(text)
	if line != "" && !shellReads(p, text, g.interpreters) {
		g.loseIn(path.Base(p), p, p+" is not a shell script")
		return
	}
	fields := strings.Fields(line)
	// husky runs its hooks with sh -e
	errexit := husky || len(fields) > 1 && slices.ContainsFunc(fields[1:], func(w string) bool {
		return strings.HasPrefix(w, "-") && strings.Contains(w, "e")
	})
	g.out = append(g.out, GateText{File: p, Text: text, Line: 1, Errexit: errexit, Hook: path.Base(p)})
}

func (g *gateRead) lefthook(p string) {
	lost := len(g.lost)
	doc := g.document(p)
	if doc == nil {
		for i := lost; i < len(g.lost); i++ {
			g.lost[i].AnyHook = true
		}
		return
	}
	for _, k := range []string{"extends", "remotes"} {
		if _, ok := doc.Get(k); ok {
			g.lose(p, p+" takes hooks from another file ("+k+")")
			g.lost[len(g.lost)-1].AnyHook = true
		}
	}
	for _, hook := range doc.Keys() {
		h := doc.Sub(hook)
		if h == nil || !gitHook(hook) {
			continue
		}
		if commands := h.Sub("commands"); commands != nil {
			for _, n := range commands.Keys() {
				g.lefthookJob(p, hook, commands.Sub(n), nil, "")
			}
		}
		g.lefthookJobs(p, hook, h.List("jobs"), nil, "")
		if _, ok := h.Get("scripts"); ok {
			g.loseIn(hook, p, p+" runs scripts: of "+hook+", which are not followed")
		}
	}
}

// lefthookJobs reads the jobs of a hook, with the env: and root: their group
// hands on.
func (g *gateRead) lefthookJobs(p, hook string, jobs []any, vars []string, away string) {
	for _, v := range jobs {
		job, ok := v.(*ordered.Map)
		if !ok {
			continue
		}
		if group := job.Sub("group"); group != nil {
			g.lefthookJobs(p, hook, group.List("jobs"), slices.Concat(vars, envOf(job)), rootOf(job, away))
		}
		g.lefthookJob(p, hook, job, vars, away)
	}
}

// rootOf is where a job runs: the folder its root: names, else its group's.
func rootOf(job *ordered.Map, away string) string {
	if root := job.Str("root"); root != "" && root != "." && root != "./" {
		return "in the root: " + root
	}
	return away
}

func (g *gateRead) lefthookJob(p, hook string, job *ordered.Map, vars []string, away string) {
	if job == nil {
		return
	}
	if _, ok := job.Get("script"); ok {
		g.loseIn(hook, p, p+" runs a script: of "+hook+", which is not followed")
	}
	if run := job.Str("run"); run != "" {
		g.out = append(g.out, GateText{File: p, Text: run, Line: job.KeyLine("run"), Hook: hook, Vars: slices.Concat(vars, envOf(job)), Away: rootOf(job, away)})
	}
}

func (g *gateRead) workflow(p string) {
	doc := g.document(p)
	if doc == nil {
		return
	}
	jobs := doc.Sub("jobs")
	if jobs == nil {
		return
	}
	for _, id := range jobs.Keys() {
		job := jobs.Sub(id)
		if job == nil {
			continue
		}
		if uses := job.Str("uses"); uses != "" {
			g.lose(p, p+" calls the workflow "+uses+", which is not followed")
		}
		var defaults runDefaults
		defaults.read(doc)
		defaults.read(job)
		g.steps(p, job.List("steps"), slices.Concat(envOf(doc), envOf(job)), forgiving(job), defaults)
	}
}

func (g *gateRead) action(p string) {
	doc := g.document(p)
	if doc == nil {
		return
	}
	if runs := doc.Sub("runs"); runs != nil {
		g.steps(p, runs.List("steps"), nil, false, runDefaults{})
	}
}

// forgiving says a job or step goes on to green when it fails.
func forgiving(m *ordered.Map) bool {
	v, ok := m.Get("continue-on-error")
	return ok && v != false && v != "false"
}

// runDefaults are the defaults.run of a workflow or job.
type runDefaults struct{ shell, folder string }

// read takes over what m sets.
func (d *runDefaults) read(m *ordered.Map) {
	if defaults := m.Sub("defaults"); defaults != nil {
		if run := defaults.Sub("run"); run != nil {
			d.shell = cmp.Or(run.Str("shell"), d.shell)
			d.folder = cmp.Or(run.Str("working-directory"), d.folder)
		}
	}
}

func (g *gateRead) steps(p string, steps []any, vars []string, forgiven bool, d runDefaults) {
	for _, v := range steps {
		step, ok := v.(*ordered.Map)
		if !ok || step.Str("run") == "" {
			continue
		}
		folder := cmp.Or(step.Str("working-directory"), d.folder)
		switch shell := cmp.Or(step.Str("shell"), d.shell); {
		case folder != "" && folder != ".":
			g.lose(p, p+" runs a step in another folder, which is not followed")
		case shell != "" && !strings.HasPrefix(shell, "bash") && !strings.HasPrefix(shell, "sh"):
			g.lose(p, p+" runs a step in "+shell+", which is not read")
		default:
			g.out = append(g.out, GateText{
				File: p, Text: step.Str("run"), Line: step.KeyLine("run"), Errexit: true,
				Forgiven: forgiven || forgiving(step), Vars: slices.Concat(vars, envOf(step)),
			})
		}
	}
}
