package project

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// What is followed is a closed list, not every call less some: a line that is
// one of make <target>, npm or pnpm run <script> or npm's short form, or a script of the project by its path, alone or after
// sh or bash, in plain words and with nothing else on the line. Every other
// call is named as not followed.

// CICalled is what following the calls of a workflow says of a command.
type CICalled struct {
	// Held is whether a call a job makes reaches the command, so that its
	// failing fails the job.
	Held bool
	// Call is the first call that was not followed, and Why the reason; both
	// empty where every call was followed.
	Call, Why string
}

const (
	onlyThese  = "gragas follows a line that is make or an npm or pnpm package script with one name, or a script by its path, and nothing else"
	noTaskfile = "gragas follows no task of a Taskfile: write the command in the step, or call it through make, a package script or a shell script"
	noYarn     = "gragas follows no call through yarn: write the command in the step, or call it through make, an npm or pnpm script or a shell script"
	notThere   = "its failing does not count where it stands"
	setsMake   = "the environment names a variable that changes what make, a shell or a package manager runs or where it fails"
	fromRoot   = "its path starts at the machine's root, and gragas reads the project's files alone"
)

// callWord is a word of a call that is followed: no option, variable, pattern
// or assignment.
var callWord = regexp.MustCompile(`^[A-Za-z0-9_./:@][A-Za-z0-9_./:@+-]*$`)

// callWalk follows the calls below the jobs of one workflow, each of them once.
type callWalk struct {
	words   Words
	read    func(string) ([]byte, error)
	command string
	seen    map[string]bool
	// env is set once anything names what changes how make or a shell fails.
	env bool
	// below is set where the project stands below the repository's root.
	below bool
	// moved is set where GOPATH may be the project's own, or a tool other than
	// a shell stands between the workflow and what is read.
	moved bool
	out   CICalled
}

// ReadCICalls follows what the jobs of the workflow data in file call, by the
// scripts of the root's package.json, the
// targets of the root's Makefile and the project's shell scripts, to any depth,
// for command. A call counts only where its failing fails what made it. Every
// call is made from the root, so of a project below it, in folder, no call is
// followed. It runs nothing.
func (ws Words) ReadCICalls(read func(string) ([]byte, error), folder, file string, data []byte, command string) CICalled {
	v, err := ordered.ParseTextKeys(data)
	top, ok := v.(*ordered.Map)
	if err != nil || !ok {
		return CICalled{}
	}
	jobs := sub(top, "jobs")
	if ws.Missing() != "" {
		return CICalled{Why: ws.notJudged()}
	}
	w := callWalk{words: ws, read: read, command: command, seen: map[string]bool{}, env: ws.namesShellSettings(top), below: folder != "" && folder != "."}
	for _, name := range jobs.Keys() {
		texts, err := w.words.jobTexts(model.HeldCheck{Wired: model.HeldWired{File: file, Name: name}}, data, ".")
		if err != nil {
			texts = nil // the job holds nothing
		}
		job := jobs.Sub(name)
		w.moved = job != nil && ws.movesGoPath(top, job)
		if slices.ContainsFunc(texts, w.reaches) {
			return CICalled{Held: true}
		}
		w.leftOut(job, texts)
	}
	return w.out
}

// setsAnother is a line that sets such a variable for what comes after it.
var setsAnother = regexp.MustCompile(`MAKEFLAGS|MAKEFILES|BASH_ENV|SHELLOPTS|BASHOPTS|NODE_OPTIONS|\b(SHELL|ENV)=|(?i:npm_config_)`)

// settingName is whether a variable of this name changes how make, a shell or
// a package manager runs what it is given.
func (ws Words) settingName(k string) bool {
	return slices.Contains(ws.ShellSettings, k) || strings.HasPrefix(strings.ToLower(k), "npm_config_")
}

// namesShellSettings is whether an env of the workflow, of a job or of a step
// names such a variable.
func (ws Words) namesShellSettings(top *ordered.Map) bool {
	maps := []*ordered.Map{top}
	jobs := sub(top, "jobs")
	for _, name := range jobs.Keys() {
		job := jobs.Sub(name)
		if job == nil {
			continue
		}
		maps = append(append(maps, job, job.Sub("container")), ordered.Maps(job.List("steps"))...)
	}
	return slices.ContainsFunc(maps, func(m *ordered.Map) bool {
		return m != nil && slices.ContainsFunc(sub(m, "env").Keys(), ws.settingName)
	})
}

// leftOut names the first call of a step of job that is none of held, the texts
// whose failing fails the job.
func (w *callWalk) leftOut(job *ordered.Map, held []heldText) {
	if job == nil {
		return
	}
	wrote := false
	for _, step := range ordered.Maps(job.List("steps")) {
		text, why := step.Str("run"), "its job or step can be skipped, run elsewhere or be green when it fails"
		if wrote {
			why = written
		}
		wrote = wrote || w.words.writesEnv(step, w.moved)
		if slices.ContainsFunc(held, func(t heldText) bool { return t.text == text }) {
			continue
		}
		for line := range strings.Lines(text) {
			if line = strings.TrimSpace(line); w.calls(line) {
				w.stop(line, why)
			}
		}
	}
}

// stepLine is one line of a text that says something, and whether its failing
// fails the text.
type stepLine struct {
	text   string
	counts bool
	// why a line before it keeps it from counting, empty where none does.
	why string
}

// readLines reads each line of t as runs does.
func readLines(t heldText) []stepLine {
	var out []stepLine
	ends, before, last := t.ends, "", -1
	for line := range strings.Lines(t.text) {
		line = strings.TrimRight(line, "\n")
		parts, whole := readLine(line, t.goPath)
		if whole && len(parts) == 0 {
			continue
		}
		counts := whole && before == "" && joined(parts)
		switch {
		case counts && ends && len(parts) == 1 && !turned(parts[0].text):
			last = -1
		case counts:
			counts, last = false, len(out) // only where no line follows
		default:
			last = -1
		}
		out = append(out, stepLine{text: line, counts: counts, why: before})
		var in string
		ends, in = after(parts, whole, ends)
		before = first(before, first(in, namedPath(line, t.goPath)))
	}
	if last >= 0 {
		out[last].counts = true
	}
	return out
}

// reaches is whether a line of t whose failing fails t runs the command, or
// calls what does.
func (w *callWalk) reaches(t heldText) bool {
	if noShell(t.text) != "" {
		return false
	}
	ok, why := runs(t, w.command)
	if ok {
		return true
	}
	if why != "" {
		w.stop(w.command, why)
	}
	for _, l := range readLines(t) {
		text := strings.TrimSpace(l.text)
		w.env = w.env || setsAnother.MatchString(text)
		switch {
		case !w.calls(text):
		case !l.counts:
			w.stop(text, first(l.why, notThere))
		case w.call(text):
			return true
		}
	}
	return false
}

// calls is whether a line calls, or may call, something that runs other
// commands.
func (w *callWalk) calls(line string) bool {
	parts, whole := shellLine(line)
	if !whole {
		return false
	}
	file := func(word string) bool { return isFile(w.read, ".", word) }
	return slices.ContainsFunc(parts, func(p shellPart) bool {
		words := shellWords(p.text)
		for len(words) > 0 && (words[0] == "!" || isAssignment(words[0])) {
			words = words[1:]
		}
		if len(words) == 0 {
			return false
		}
		name := unquoted(words[0])
		switch base := toolName(name); {
		case base == "npm", base == "pnpm", base == "yarn":
			script, _, why := scriptName(words, file)
			return script != "" || why != ""
		case base == "make", base == "task", base == "bun", isShell(name), name == ".", name == "source", strings.Contains(name, "MAKE"):
			return true
		case strings.Contains(name, "/"):
			return w.isThere(name)
		default:
			return through(words, file) != ""
		}
	})
}

// isThere is whether name is a file of the project.
func (w *callWalk) isThere(name string) bool {
	_, err := w.read(path.Join(".", name))
	return err == nil
}

// stop keeps the first call that was not followed. It returns false, for its
// callers to hand on.
func (w *callWalk) stop(call, why string) bool {
	if w.out.Why == "" {
		w.out.Call, w.out.Why = call, why
	}
	return false
}

// call follows the call a line makes, where the line is one that is followed.
func (w *callWalk) call(line string) bool {
	key := "call " + strconv.FormatBool(w.moved) + " " + line
	if w.seen[key] {
		return false
	}
	w.seen[key] = true
	words := strings.Fields(line)
	switch words[0] {
	case "task":
		return w.stop(line, noTaskfile)
	case "yarn":
		return w.stop(line, noYarn)
	}
	if slices.ContainsFunc(words, func(s string) bool { return !callWord.MatchString(s) }) {
		return w.stop(line, onlyThese)
	}
	switch {
	case w.below:
		return w.stop(line, "the project stands below the repository's root, and gragas follows calls of a project at the root alone")
	case w.env:
		return w.stop(line, setsMake)
	}
	defer func(moved bool) { w.moved = moved }(w.moved)
	w.moved = w.moved || slices.Contains([]string{"make", "npm", "pnpm"}, words[0])
	switch name := words[0]; {
	case name == "make" && len(words) == 2:
		return w.make(line, words[1])
	case name == "npm" || name == "pnpm":
		return w.packageScript(line, words)
	case (name == "sh" || name == "bash") && len(words) == 2:
		return w.script(line, words[1], false)
	case len(words) == 1 && strings.Contains(name, "/") && w.isThere(name):
		return w.script(line, name, true)
	default:
		return w.stop(line, onlyThese)
	}
}

// script reads a shell script of the project. The options on its first line
// count only where it is started by itself: a shell that is handed the file
// reads that line as a comment.
func (w *callWalk) script(call, file string, itself bool) bool {
	if strings.HasPrefix(file, "/") {
		return w.stop(call, fromRoot)
	}
	file = path.Join(".", file)
	data, err := w.read(file)
	if err != nil {
		return w.stop(call, unread(file, err).Error())
	}
	body := string(data)
	if why := noShell(body); why != "" {
		return w.stop(call, "in "+file+", "+why)
	}
	head, _, _ := strings.Cut(body, "\n")
	if itself && !strings.HasPrefix(head, "#!") {
		return w.stop(call, file+" is started by itself and its first line names no shell")
	}
	// noShell has held the options of that line to e, u and x
	ends := itself && slices.ContainsFunc(strings.Fields(head)[1:], func(s string) bool { return s[0] == '-' && strings.Contains(s, "e") })
	w.moved = w.moved || goMoved.MatchString(body)
	return w.reaches(heldText{text: body, ends: ends, goPath: w.words.goPath(!w.moved)})
}

// packageScript follows a script of the root's package.json: npm runs the ones
// before and after it, and of the others gragas does not say.
func (w *callWalk) packageScript(call string, words []string) bool {
	name, must, why := scriptName(words, func(word string) bool { return isFile(w.read, ".", word) })
	if why != "" {
		return w.stop(call, "it "+why)
	}
	// a manager's own command wins over a script of its name, so but for
	// npm's two a script is followed only as run <script>
	named := len(words) == 3 && words[1] == "run" && words[2] == name
	short := len(words) == 2 && words[0] == "npm" && words[1] == name && (name == "test" || name == "start")
	if !named && !short {
		return w.stop(call, onlyThese)
	}
	scripts, why := w.scripts(words[0])
	if why != "" {
		return w.stop(call, why)
	}
	if _, ok := scripts[name]; !ok {
		if must {
			return w.stop(call, packageJSON+" has no script "+name)
		}
		return false
	}
	_, pre := scripts["pre"+name]
	_, post := scripts["post"+name]
	if words[0] != "npm" && (pre || post) {
		return w.stop(call, "gragas does not say whether "+words[0]+" runs the scripts before and after "+name)
	}
	for _, n := range []string{"pre" + name, name, "post" + name} {
		if s := scripts[n]; s != "" && w.reaches(heldText{text: s}) {
			return true
		}
	}
	return false
}

// scripts are the scripts of the root's package.json as manager runs them, and
// why none of them is followed.
func (w *callWalk) scripts(manager string) (map[string]string, string) {
	if why := scriptSettings(w.read); why != "" {
		return nil, why
	}
	data, err := w.read(packageJSON)
	if err != nil {
		return nil, unread(packageJSON, err).Error()
	}
	if v, err := ordered.ParseTextKeys(data); err == nil {
		if key := writtenTwice(v); key != "" {
			return nil, packageJSON + " holds the key " + key + " twice"
		}
	}
	out, err := packageScripts(packageJSON, data)
	if err != nil {
		return nil, err.Error()
	}
	return out, ""
}

// scriptSettings is why a manager's config keeps every script from being
// followed: it holds a word that names another shell or folder for the scripts,
// or leaves some of them out.
func scriptSettings(read func(string) ([]byte, error)) string {
	for _, config := range []struct {
		name  string
		words []string
	}{
		{".npmrc", []string{"script-shell", "ignore-scripts", "workspace", "prefix", "node-options"}},
		{"pnpm-workspace.yaml", []string{"script-shell", "scriptShell", "ignore-scripts", "ignoreScripts", "node-options", "nodeOptions"}},
	} {
		text, err := read(config.name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		// one gragas cannot read may still be one the manager reads
		if err != nil {
			return unread(config.name, err).Error()
		}
		if i := slices.IndexFunc(config.words, func(w string) bool { return strings.Contains(string(text), w) }); i >= 0 {
			return config.name + " holds " + config.words[i] + ", which can change which scripts run, or how"
		}
	}
	return ""
}
