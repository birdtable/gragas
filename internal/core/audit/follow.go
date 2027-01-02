package audit

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// The follower goes from the text a gate runs to every command it reaches, by
// task and make targets, package scripts and shell scripts, to any depth. It
// runs nothing. What it cannot follow it names, so that a check never takes a
// part it did not read for a pass.

// GateText is one text a gate runs.
type GateText struct {
	File, Text string
	// Line is the line of File the text starts at, 0 where it is not known.
	Line int
	// Errexit says the shell stops at a failed line.
	Errexit bool
	// Forgiven says a failure of the whole text stops nothing.
	Forgiven bool
	// Hook is the git hook the text is of, "" for a workflow.
	Hook string
	// Vars are the variables set for the text, each NAME=value.
	Vars []string
	// Away says the text runs in a folder that is not the root, and by what.
	Away string
}

// Target is a task or a make target: the targets it calls, then its commands.
type Target struct {
	File  string
	Calls []string
	Runs  []TargetRun
}

// TargetRun is one command of a target.
type TargetRun struct {
	Text     string
	Forgiven bool
	// Loose says the shell of the command goes on after a failed line, and
	// Pipefail that a pipeline fails when any command of it does.
	Loose, Pipefail bool
	Vars            []string
	// Away says the command runs in a folder that is not the root, and by what.
	Away string
}

// FollowInput is what the follower reads.
type FollowInput struct {
	Gates []GateText
	Read  func(name string) (string, error)
	// Target is the target name of tool, task or make, and why it is not read.
	Target func(tool, name string) (Target, string)
	// GoCheckers is Words' list of the programs go may start unfollowed.
	GoCheckers []string
	// Interpreters is Words' list of the programs whose scripts are not read.
	Interpreters []string
	// Tracked are the files git tracks.
	Tracked []string
}

// GateStep is one command a gate reaches.
type GateStep struct {
	Words, Vars []string
	// May are the assignments that may or may not hold at the step.
	May []string
	// Away says the step runs in a folder that is not the root, and by what.
	Away string
	// Counts says its failing fails the gate.
	Counts bool
	// Hook is the git hook that reaches it, "" for a workflow.
	Hook string
	// File and Line are where the gate's own text reaches it, and Chain the
	// way from there: the file, then each call.
	File  string
	Line  int
	Chain []string
}

// GateLost is a step that was not followed.
type GateLost struct {
	File  string
	Line  int
	Chain []string
	Why   string
	// Foreign says the step is a script in a language gragas does not read.
	Foreign bool
	// Hook is the git hook that reaches it, "" for a workflow. AnyHook says the
	// part not read may belong to any hook.
	Hook    string
	AnyHook bool
}

// Followed is what the gates reach.
type Followed struct {
	// Scripts are the shell scripts that were followed, each with its path as
	// its one word.
	Scripts []GateStep
	Steps   []GateStep
	Lost    []GateLost
	// Over says the bound was passed, so that part of the gates was not read.
	Over bool
	// Parsed counts the parses of go.mod and package.json: one of each a run.
	Parsed int
}

// followDepth ends a chain of calls that never repeats a name.
const followDepth = 32

// followWork ends a run whose calls multiply: each call costs callCost, and
// each text read its length.
const (
	followWork = 4 << 20
	callCost   = 256
)

type follower struct {
	in  FollowInput
	out Followed
	// at is the step in hand: its gate, line and the calls down to it.
	at GateStep
	// spent is the work done, and over says its bound is passed and said.
	spent         int
	over          bool
	read          map[string]readFile
	made          map[string]madeTarget
	parsedScripts *scriptsRead
	goModule      *string
	// ownHusky says a husky.sh is tracked, once it was asked.
	ownHusky *bool
	// folded are the tracked paths by their lower case, once they were asked.
	folded map[string]string
	// programs are the tracked files of any installed folder by their name, and
	// link is a tracked file that may be a link to one: both read with folded.
	programs map[string]string
	link     string
}

type readFile struct {
	text string
	err  error
}

type scriptsRead struct {
	scripts map[string]string
	why     string
}

type madeTarget struct {
	t   Target
	why string
}

// spend counts work, and says whether there is any left.
func (f *follower) spend(cost int) bool {
	f.spent += cost
	if f.spent <= followWork {
		return true
	}
	if !f.over {
		f.over, f.out.Over = true, true
		f.lose("the calls are more than gragas follows")
		// what is not read after this may be any gate's
		f.out.Lost[len(f.out.Lost)-1].AnyHook = true
	}
	return false
}

func (f *follower) file(name string) (string, error) {
	r, ok := f.read[name]
	if !ok {
		r.text, r.err = f.in.Read(name)
		f.read[name] = r
	}
	return r.text, r.err
}

// Follow follows each of the gates.
func Follow(in FollowInput) Followed {
	f := &follower{in: in, read: map[string]readFile{}, made: map[string]madeTarget{}}
	for _, g := range in.Gates {
		f.at = GateStep{File: g.File, Hook: g.Hook, Line: g.Line, Chain: []string{g.File}}
		f.shell(g.File, g.Text, shellState{errexit: g.Errexit, counts: !g.Forgiven, last: true, vars: g.Vars, away: g.Away})
	}
	return f.out
}

func (f *follower) lose(why string) {
	f.out.Lost = append(f.out.Lost, GateLost{File: f.at.File, Line: f.at.Line, Chain: slices.Clone(f.at.Chain), Why: why, Hook: f.at.Hook})
}

// into runs read with call added to the chain, unless the chain holds it.
func (f *follower) into(call string, read func()) {
	if i := slices.Index(f.at.Chain, call); i >= 0 {
		ring := slices.Clone(f.at.Chain[i:])
		for j := range ring {
			ring[j] = "`" + ring[j] + "`"
		}
		if len(ring) == 1 {
			f.lose(ring[0] + " calls itself")
			return
		}
		f.lose(strings.Join(ring, " and ") + " call each other")
		return
	}
	if len(f.at.Chain) > followDepth {
		f.lose("the calls go deeper than gragas follows")
		return
	}
	if !f.spend(callCost) {
		return
	}
	f.at.Chain = append(f.at.Chain, call)
	defer func() { f.at.Chain = f.at.Chain[:len(f.at.Chain)-1] }()
	read()
}

// pathOfProject says a program is written by a path, not from the root: the file
// there is what runs, whatever name it has.
func pathOfProject(word string) bool {
	return strings.Contains(word, "/") && !strings.HasPrefix(word, "/")
}

// The programs call hands on to, by what reads them.
func isTargetRunner(name string) bool { return name == "task" || name == "make" }

func isPackageManager(name string) bool { return name == "npm" || name == "pnpm" || name == "yarn" }

func isHandedShell(name string) bool {
	return slices.Contains([]string{"sh", "bash", "dash", "ksh"}, name)
}

func isXargs(name string) bool { return name == "xargs" }

// handsOn says call follows or loses a program of this name.
func handsOn(name string) bool {
	return isTargetRunner(name) || isPackageManager(name) || isHandedShell(name) || isXargs(name)
}

// call follows what the command of words hands on to, and says whether it does
// hand on: a command that does not is a step of its own.
func (f *follower) call(words []string, s shellState) bool {
	name := path.Base(words[0])
	switch {
	case strings.Contains(words[0], unknownWord):
		f.lose("the program's name holds a variable")
	// a file of the project is what runs, whatever program its name is; xargs
	// only ever ends what is followed
	case pathOfProject(words[0]) && !isXargs(name):
		f.script(words[0], true, s)
	case isTargetRunner(name):
		f.targets(name, words[1:], s)
	case isPackageManager(name):
		return f.packageScript(name, words[1:], s)
	case isHandedShell(name):
		return f.handed(words[1:], s)
	case isXargs(name):
		f.lose("xargs runs what it is given, which is not followed")
	default:
		return false
	}
	return true
}

// quiet says an option of task or make changes neither what runs nor whether
// its failing counts.
func quiet(flag string) bool {
	return slices.Contains([]string{"-s", "--silent", "--quiet", "--no-print-directory", "--output-sync", "-v", "--verbose"}, flag)
}

// elsewhere names what is looked up in the project from another folder, and
// says whether it is.
func (f *follower) elsewhere(what string, s shellState) bool {
	if s.away == "" {
		return false
	}
	f.lose(what + " is run " + s.away + ", in another folder, which is not followed")
	return true
}

func (f *follower) targets(tool string, args []string, s shellState) {
	if f.elsewhere(tool, s) {
		return
	}
	var names []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case tool == "task" && a == "--":
			i = len(args)
		case quiet(a):
		case strings.HasPrefix(a, "-"):
			f.lose(tool + " is given " + a + ", which gragas does not follow")
			return
		case strings.Contains(a, "="):
			s.set1(a)
			if !f.copied(s) {
				return
			}
		case strings.Contains(a, unknownWord):
			f.lose("the name of a " + tool + " target holds a variable")
			return
		default:
			names = append(names, a)
		}
	}
	if len(names) == 0 {
		names = []string{"default"}
	}
	for _, n := range names {
		f.target(tool, n, s)
	}
}

func (f *follower) target(tool, name string, s shellState) {
	f.into(tool+" "+name, func() {
		// what is read of a target is followed, whatever else of it is not
		key := tool + " " + name
		f.spend(callCost)
		made, ok := f.made[key]
		if !ok {
			made.t, made.why = f.in.Target(tool, name)
			f.made[key] = made
		}
		t, why := made.t, made.why
		if why != "" {
			f.lose(why)
		}
		for _, call := range t.Calls {
			f.target(tool, call, s)
		}
		// a failed command ends a target, so each one counts
		for _, run := range t.Runs {
			f.spend(len(s.vars))
			inner := shellState{errexit: !run.Loose, pipefail: run.Pipefail, last: true, counts: s.counts && !run.Forgiven, vars: slices.Concat(s.vars, run.Vars), may: s.may, away: run.Away}
			f.shell(t.File, run.Text, inner)
		}
	})
}

// handed follows what a shell is given: a script by its path, or after -c its
// text.
func (f *follower) handed(args []string, s shellState) bool {
	inner := shellState{counts: s.counts, last: true, vars: s.vars, may: s.may, away: s.away}
	text := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--rcfile" || a == "--init-file":
			i++
		case strings.HasPrefix(a, "--"):
		case strings.HasPrefix(a, "-") || strings.HasPrefix(a, "+"):
			on := a[0] == '-'
			valued := strings.HasSuffix(a, "o") && i+1 < len(args)
			// it reads the commands and runs none
			if on && (strings.Contains(a, "n") || valued && args[i+1] == "noexec") {
				return false
			}
			text = text || on && strings.Contains(a, "c")
			if valued {
				inner.set([]string{a, args[i+1]})
				i++
				continue
			}
			inner.set([]string{a})
		case text:
			f.shell("sh -c", a, inner)
			return true
		default:
			f.script(a, false, inner)
			return true
		}
	}
	f.lose("a shell reads its commands from elsewhere")
	return true
}

// open reads a script of the project for s, and says whether it did.
func (f *follower) open(file string, s shellState) (p, text string, ok bool) {
	if strings.Contains(file, unknownWord) {
		f.lose("the script's path holds a variable")
		return "", "", false
	}
	if f.elsewhere(file, s) {
		return "", "", false
	}
	p = path.Join(file)
	if p == ".." || strings.HasPrefix(p, "../") || strings.HasPrefix(p, "/") {
		f.lose(file + " is outside the project")
		return "", "", false
	}
	text, err := f.file(p)
	if err != nil {
		f.lose(p + " is not a file of the project")
		return "", "", false
	}
	return p, text, true
}

// reached notes that the script p is reached.
func (f *follower) reached(p string, counts bool) {
	called := f.at
	called.Words, called.Counts = []string{p}, counts
	f.out.Scripts = append(f.out.Scripts, called)
}

// script follows a shell script of the project. itself says it is started by
// its path, so its first line names the shell and its options.
func (f *follower) script(file string, itself bool, s shellState) {
	p, text, ok := f.open(file, s)
	if !ok {
		return
	}
	head, _, _ := strings.Cut(text, "\n")
	line := shebang.FindString(head)
	if itself && (line == "" || !shellReads(p, head, f.in.Interpreters)) {
		f.lose(p + " is not a shell script")
		f.out.Lost[len(f.out.Lost)-1].Foreign = otherLanguage(p, head, f.in.Interpreters)
		return
	}
	errexit := s.errexit && !itself
	if fields := strings.Fields(line); itself && len(fields) > 1 {
		errexit = slices.ContainsFunc(fields[1:], func(w string) bool { return strings.HasPrefix(w, "-") && strings.Contains(w, "e") })
	}
	f.reached(p, s.counts)
	f.into(p, func() {
		f.shell(p, text, shellState{errexit: errexit, pipefail: s.pipefail && !itself, counts: s.counts, last: true, vars: s.vars, may: s.may})
	})
}

// otherLanguage says a file's first line or ending names a language that is not
// a shell's.
func otherLanguage(p, head string, interpreters []string) bool {
	return strings.HasPrefix(head, "#!") && !shellReads(p, head, interpreters) ||
		slices.Contains([]string{".js", ".mjs", ".cjs", ".ts", ".py", ".rb", ".pl", ".php"}, path.Ext(p))
}

// sourced follows a file read into the shell at hand: what it sets is kept in s.
func (f *follower) sourced(args []string, s *shellState, counts bool) {
	if len(args) == 0 {
		f.lose("a shell reads its commands from elsewhere")
		return
	}
	// husky 8 starts its hooks with a file of its own, which git does not
	// track; one the project tracks may set anything
	if strings.HasSuffix(args[0], "/_/husky.sh") {
		if f.tracksHusky() {
			f.lose("the project's own husky.sh is read into the shell, which is not followed")
		}
		return
	}
	p, text, ok := f.open(args[0], *s)
	if !ok {
		return
	}
	f.reached(p, counts)
	f.into(p, func() {
		inner := *s
		inner.counts = counts
		end := f.shell(p, text, inner)
		end.counts, end.last = s.counts, s.last
		*s = end
	})
}

func (f *follower) tracksHusky() bool {
	if f.ownHusky == nil {
		found := slices.ContainsFunc(f.in.Tracked, func(p string) bool { return strings.HasSuffix("/"+p, "/_/husky.sh") })
		f.ownHusky = &found
	}
	return *f.ownHusky
}

// packageScript follows a script of the root's package.json. It returns false
// for a command of the manager's own.
func (f *follower) packageScript(manager string, args []string, s shellState) bool {
	if len(args) == 0 || slices.Contains([]string{"ci", "install", "i", "add", "exec", "dlx"}, args[0]) {
		return false
	}
	if strings.HasPrefix(args[0], "-") {
		f.lose(manager + " is given an option before the script's name")
		return true
	}
	name, rest, run := args[0], args[1:], false
	if (name == "run" || name == "run-script") && len(rest) > 0 {
		name, rest, run = rest[0], rest[1:], true
	}
	if name == "t" {
		name = "test"
	}
	if f.elsewhere(manager+" "+name, s) {
		return true
	}
	scripts, why := f.scripts()
	if why != "" {
		f.lose(why)
		return true
	}
	// npm runs a script by its bare name for test and start alone
	if _, ok := scripts[name]; !ok || !run && manager == "npm" && name != "test" && name != "start" {
		switch {
		case run || manager == "npm" && name == "test":
			f.lose("package.json has no script " + name)
		case manager == "npm":
			return false
		default:
			f.lose(manager + " " + name + " names no script of package.json, so what it starts is not followed")
		}
		return true
	}
	f.ran(manager, name, len(rest) > 0, scripts, s)
	return true
}

// ran follows the script name of scripts, with what the manager runs beside it.
func (f *follower) ran(manager, name string, handed bool, scripts map[string]string, s shellState) {
	if handed {
		f.lose("arguments are handed to the script " + name + ", which are not followed")
	}
	all := []string{"pre" + name, name, "post" + name}
	if manager != "npm" && (scripts[all[0]] != "" || scripts[all[2]] != "") {
		f.lose(manager + " may not run the scripts before and after " + name)
		all = []string{name}
	}
	f.into(manager+" run "+name, func() {
		for _, n := range all {
			if scripts[n] != "" {
				f.shell("package.json", scripts[n], shellState{counts: s.counts, last: true, vars: s.vars, may: s.may})
			}
		}
	})
}

// scripts are the scripts of the root's package.json, parsed once a run.
func (f *follower) scripts() (map[string]string, string) {
	if f.parsedScripts == nil {
		out, why := f.parseScripts()
		f.parsedScripts = &scriptsRead{out, why}
	}
	return f.parsedScripts.scripts, f.parsedScripts.why
}

func (f *follower) parseScripts() (map[string]string, string) {
	text, err := f.file("package.json")
	if err != nil {
		return nil, "there is no package.json to read"
	}
	f.out.Parsed++
	v, err := ordered.ParseTextKeys([]byte(text))
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return nil, noMapping("package.json", err)
	}
	out := map[string]string{}
	if s := doc.Sub("scripts"); s != nil {
		for _, k := range s.Keys() {
			out[k] = s.Str(k)
		}
	}
	return out, ""
}
