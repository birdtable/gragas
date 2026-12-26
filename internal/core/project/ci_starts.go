package project

import (
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// What can start a line's file from behind a step. ReadCICalls asks whether a
// command is held, so it leaves out every call whose failing does not count;
// here such a call counts as any other, since it starts the file all the same.
//
// Not seen: a reusable workflow of another repository, an action that is not
// the project's own, a file started by a shorter path than the line's after a
// change of folder, and what a program that is no script starts by itself.

// CIStart is a file of the project that a step calls and that names the line's
// file, or a call that cannot be followed to one.
type CIStart struct {
	// Workflow, Job and Line are the first step it is called from, or the text
	// of the workflow that names the line's file.
	Workflow, Job string
	Line          int
	// File names the line's file at FileLine. Both are empty for a call whose
	// file a variable gives, and for a text of the workflow.
	File     string
	FileLine int
	// Script is the package script or the target of File that does, empty where
	// File is called whole.
	Script string
	// Unsure is why gragas cannot say that the call starts the line's file,
	// empty where it does.
	Unsure string
}

// startAt is where a text runs.
type startAt struct {
	// dir is the folder, a slash path from the tree's root, empty where gragas
	// cannot say it.
	dir string
	// here is the folder of the file that holds the text.
	here string
	// unsure is why gragas cannot say that the text runs.
	unsure string
}

// startWalk goes after the calls of every step, each file once, and once more
// where a call that is sure comes after one that is not.
type startWalk struct {
	words  Words
	read   func(string) ([]byte, error)
	folder string
	start  string
	from   CIStart
	seen   map[string]bool
	out    []CIStart
}

// ReadCIStarts is every file that a step of the workflows calls, at any depth,
// and that names start, whatever starts the workflow and whether or not the
// step's failing counts, and every other text of a workflow that names it. What
// a step's run and with name is ReadCIPlaces's to say, and so is a workflow that
// cannot be read. It runs nothing.
func (ws Words) ReadCIStarts(read func(string) ([]byte, error), folder string, workflows []string, start string) []CIStart {
	if ws.Missing() != "" || start == "" {
		return nil
	}
	w := startWalk{words: ws, read: read, folder: path.Join(".", folder), start: start, seen: map[string]bool{}}
	for _, file := range workflows {
		data, err := read(file)
		if err != nil {
			continue
		}
		v, err := ordered.ParseTextKeys(data)
		top, ok := v.(*ordered.Map)
		if err != nil || !ok {
			continue
		}
		w.from = CIStart{Workflow: file}
		w.texts("", top, "name", "jobs")
		jobs := sub(top, "jobs")
		for _, name := range jobs.Keys() {
			job := jobs.Sub(name)
			if job == nil {
				continue
			}
			w.from = CIStart{Workflow: file, Job: name}
			w.texts("", job, "name", "steps")
			for _, step := range ordered.Maps(job.List("steps")) {
				w.from = CIStart{Workflow: file, Job: name}
				w.texts("", step, "name", "run", "with")
				w.from = CIStart{Workflow: file, Job: name, Line: step.KeyLine("run")}
				w.step(top, job, step)
			}
		}
	}
	return w.once()
}

// once is what was found, one of each file or script: the first that is sure to
// be started, or else the first there is.
func (w *startWalk) once() []CIStart {
	var out []CIStart
	for _, s := range w.out {
		at := slices.IndexFunc(out, func(o CIStart) bool { return s.File != "" && o.File == s.File && o.Script == s.Script })
		switch {
		case at < 0:
			out = append(out, s)
		case out[at].Unsure != "" && s.Unsure == "":
			out[at] = s
		}
	}
	return out
}

func startKey(file, script string, sure bool) string {
	if sure {
		return "sure " + file + "\x00" + script
	}
	return "unsure " + file + "\x00" + script
}

// texts says so of each text of m, at any depth, that names the line's file: it
// starts nothing by itself, and what reads it is not followed. in is where m
// stands, and but are the keys of m to leave out.
func (w *startWalk) texts(in string, m *ordered.Map, but ...string) {
	for _, k := range m.Keys() {
		if !slices.Contains(but, k) {
			w.value(in+k, k, m.KeyLine(k))
			w.value(in+k, m.Val(k), m.KeyLine(k))
		}
	}
}

// value is texts for the one value at a place, which the key at line holds.
func (w *startWalk) value(at string, v any, line int) {
	switch t := v.(type) {
	case string:
		if strings.Contains(t, w.start) {
			w.from.Line = line
			w.add(CIStart{Unsure: at + " names the file, and gragas does not say what reads it"})
		}
	case []any:
		for i, e := range t {
			w.value(at+"["+strconv.Itoa(i)+"]", e, line)
		}
	case *ordered.Map:
		w.texts(at+".", t)
	}
}

func (w *startWalk) step(top, job, step *ordered.Map) {
	if uses := step.Str("uses"); strings.HasPrefix(uses, "./") {
		w.from.Line = step.KeyLine("uses")
		w.config(path.Join(".", uses), []string{"action.yml", "action.yaml"}, "gragas does not read which steps of a local action run")
		return
	}
	at := startAt{dir: ".", here: "."}
	if in := runSetting(top, job, step, "working-directory"); in != "" {
		if at.dir = path.Join(".", in); !nameable(in) || strings.HasPrefix(in, "/") || !fs.ValidPath(at.dir) {
			at.dir = ""
		}
	}
	if shell := strings.Fields(runSetting(top, job, step, "shell")); len(shell) > 0 && !isShell(shell[0]) {
		at.unsure = "its step's shell is one gragas does not read"
	}
	w.text(ciExpression.ReplaceAllLiteralString(step.Str("run"), "${"+ciValue+"}"), at)
}

// runSetting is what key says of a step's run: the step's own, or else the
// default of its job or of the workflow.
func runSetting(top, job, step *ordered.Map, key string) string {
	for _, m := range []*ordered.Map{step, sub(sub(job, "defaults"), "run"), sub(sub(top, "defaults"), "run")} {
		if v, ok := m.Get(key); ok {
			return stringValue(v)
		}
	}
	return ""
}

// leadWords stand before a command that the shell then starts as any other.
func leadWords() []string {
	return []string{"if", "then", "else", "elif", "while", "until", "do", "!", "{", "exec", "command", "time"}
}

// text goes after the calls of a shell text. A cd moves what comes after it.
func (w *startWalk) text(text string, at startAt) {
	for _, line := range joinedLines(text) {
		parts, whole := shellLine(line)
		if !whole {
			w.mentions(line, at, "gragas does not read the line that names it")
			continue
		}
		for _, p := range parts {
			words := shellWords(p.text)
			for len(words) > 0 && slices.Contains(leadWords(), words[0]) {
				words = words[1:]
			}
			if name, _ := program(words); slices.Contains([]string{"cd", "pushd", "popd"}, name) {
				at.dir = folderAfter(at.dir, words)
				continue
			}
			w.command(p.text, words, at)
		}
	}
}

// joinedLines are the lines of a shell text, each with those it goes on in. A
// comment goes on in none.
func joinedLines(text string) []string {
	const end = "\x00"
	var out []string
	more := false
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if more {
			line = out[len(out)-1] + line
			out = out[:len(out)-1]
		}
		bare := strings.TrimRight(line, `\`)
		if more = (len(line)-len(bare))%2 == 1; more {
			parts, whole := shellLine(line[:len(line)-1] + end)
			more = !whole || len(parts) > 0 && strings.HasSuffix(parts[len(parts)-1].text, end)
		}
		if more {
			line = line[:len(line)-1]
		}
		out = append(out, line)
	}
	return out
}

// command goes after one command: the call gragas knows, and then every other
// file its words name, of which it cannot say what becomes of them.
func (w *startWalk) command(text string, words []string, at startAt) {
	name, plain := program(words)
	base := toolName(name)
	switch {
	case name == "":
	case !plain:
		if strings.ContainsAny(words[0], "$`") && !w.mentions(words[0], at, "a variable gives its folder") {
			w.variable(at)
		}
	case strings.Contains(name, "/"):
		w.script(name, at, true)
	case isShell(name), name == ".", name == "source":
		w.handed(words[1:], at)
	case base == "make":
		w.make(text, words[1:], at)
	case slices.Contains([]string{"npm", "pnpm", "yarn", "bun"}, base):
		w.packageCall(text, words, at)
	case base == "task":
		w.unresolved(text, base, at, "gragas follows no task of a Taskfile")
	}
	w.mentions(text, at, "gragas cannot say that the command that names it runs it")
}

// handed goes after the file a shell is handed.
func (w *startWalk) handed(args []string, at startAt) {
	text := false // whether -c came before
	for _, arg := range args {
		word := unquoted(arg)
		switch {
		case strings.HasPrefix(word, "-"), strings.HasPrefix(word, "+"):
			text = text || !strings.HasPrefix(word, "--") && strings.Contains(word, "c")
		case !nameable(arg):
			given := strings.ContainsAny(arg, "$`") && (!text || strings.HasPrefix(word, "$"))
			if !w.mentions(arg, at, "a variable gives its folder") && given {
				w.variable(at)
			}
			return
		case w.script(word, at, false):
			return
		}
	}
}

// script reads the file a call names from its own folder, false where there is
// none. itself is whether it is started by itself, so that its first line says
// what reads it.
func (w *startWalk) script(word string, at startAt, itself bool) bool {
	if at.dir == "" || strings.HasPrefix(word, "/") {
		return false
	}
	return w.file(path.Join(at.dir, word), at, itself)
}

// file reads one file that a call goes to, false where there is none.
func (w *startWalk) file(file string, at startAt, itself bool) bool {
	if !fs.ValidPath(file) || strings.HasSuffix(file, path.Join(".", w.start)) {
		return false
	}
	data, err := w.read(file)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	found := CIStart{File: file, Unsure: at.unsure}
	if err != nil {
		// a word can name a folder, which is no call; one with an ending is a file
		if at.unsure != "" && path.Ext(strings.TrimPrefix(path.Base(file), ".")) == "" {
			return false
		}
		found.Unsure = "it cannot be read: " + err.Error()
		w.add(found)
		return true
	}
	body, shell := string(data), shellScript(string(data))
	if itself && !shell {
		found.Unsure = first(found.Unsure, "its first line names a program that is not a shell gragas reads")
	}
	// of a file that may only be mentioned, a page say, the words are no calls
	script := found.Unsure == "" || shell && (strings.HasPrefix(body, "#!") || strings.HasSuffix(file, ".sh"))
	w.visit(found, body, startAt{dir: at.dir, here: path.Dir(file)}, script)
	return true
}

// visit says whether text, all of found's file or one script of it, names the
// line's file, and goes on after its calls. It is false where text was read
// before.
func (w *startWalk) visit(found CIStart, text string, at startAt, goOn bool) bool {
	sure := startKey(found.File, found.Script, true)
	key := startKey(found.File, found.Script, found.Unsure == "")
	if w.seen[sure] || w.seen[key] {
		return false
	}
	w.seen[key] = true
	at.unsure = found.Unsure
	if line, plain := w.namedIn(text); line > 0 {
		if found.FileLine == 0 {
			found.FileLine = line
		}
		if !plain {
			found.Unsure = first(found.Unsure, "it may stand in a comment there")
		}
		w.add(found)
	}
	if goOn {
		w.text(text, at)
	}
	return true
}

// namedIn is the first line of text that names the line's file outside a
// comment, 0 where none does. plain is false where gragas cannot say that it is
// outside one.
func (w *startWalk) namedIn(text string) (at int, plain bool) {
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || !strings.Contains(line, w.start) {
			continue
		}
		parts, whole := shellLine(line)
		if whole && !slices.ContainsFunc(parts, func(p shellPart) bool { return strings.Contains(p.text, w.start) }) {
			continue
		}
		before, _, _ := strings.Cut(line, " #")
		if whole || strings.Contains(before, w.start) {
			return i + 1, true
		}
		if at == 0 {
			at = i + 1
		}
	}
	return at, false
}

// add keeps found with the step it was called from.
func (w *startWalk) add(found CIStart) {
	found.Workflow, found.Job, found.Line = w.from.Workflow, w.from.Job, w.from.Line
	if !slices.Contains(w.out, found) {
		w.out = append(w.out, found)
	}
}

// variable says that a call goes to a file a variable gives. What is not sure to
// run is not said so of.
func (w *startWalk) variable(at startAt) {
	if at.unsure == "" {
		w.add(CIStart{Unsure: "a variable gives the file it starts"})
	}
}

var shellVariable = regexp.MustCompile(`\$\{[^}]*\}|\$[A-Za-z0-9_]+`)

// fileWords are the pieces of a text that can be paths.
func fileWords(text string) []string {
	return strings.FieldsFunc(shellVariable.ReplaceAllLiteralString(text, " "), func(r rune) bool {
		return strings.ContainsRune(" \t\"'`;|&(){}<>=,$", r)
	})
}

// mentions reads each file of the project that text names, seen from every
// folder gragas knows of, for why not sure to be started. It is false where
// text names none.
func (w *startWalk) mentions(text string, at startAt, why string) bool {
	at.unsure = first(at.unsure, why)
	found := false
	for _, word := range fileWords(text) {
		for _, dir := range w.folders(at) {
			found = w.file(path.Join(dir, word), at, false) || found
		}
	}
	return found
}

// folders are those a path in a text may be seen from.
func (w *startWalk) folders(at startAt) []string {
	out := []string{first(at.dir, "."), ".", w.folder, at.here}
	slices.Sort(out)
	return slices.Compact(out)
}

// unresolved reads the file a call of program goes to, whole, where gragas
// cannot say which part of it runs: in every folder the call may mean.
func (w *startWalk) unresolved(text, program string, at startAt, why string) {
	dirs := w.folders(at)
	for _, word := range fileWords(text) {
		for _, dir := range w.folders(at) {
			dirs = append(dirs, path.Join(dir, strings.TrimPrefix(word, "-C")))
		}
	}
	for _, dir := range dirs {
		w.config(dir, callFiles(program), why)
	}
}

// config reads the first of names in dir, whole, for why not sure to run.
func (w *startWalk) config(dir string, names []string, why string) {
	if !fs.ValidPath(dir) {
		return
	}
	if file, data, err := calledFile(w.read, dir, names...); err == nil {
		w.visit(CIStart{File: file, Unsure: why}, string(data), startAt{here: dir}, true)
	}
}

// make goes after the targets a call names, and reads the whole Makefile where
// it names none, or in a way gragas does not read.
func (w *startWalk) make(text string, args []string, at startAt) {
	const why = "gragas cannot say which of its targets run"
	if at.dir == "" || len(args) == 0 || slices.ContainsFunc(args, func(a string) bool { return !callWord.MatchString(a) }) {
		w.unresolved(text, "make", at, why)
		return
	}
	file, data, err := calledFile(w.read, at.dir, callFiles("make")...)
	if err != nil {
		w.unresolved(text, "make", at, why)
		return
	}
	rules, _, unread := w.words.makeRules(string(data))
	for _, name := range args {
		if unread != "" || rules[name] == nil {
			w.unresolved(text, "make", at, why)
			return
		}
		w.target(file, data, rules, name, at)
	}
}

// target goes after a target and what it needs.
func (w *startWalk) target(file string, data []byte, rules map[string]*madeRule, name string, at startAt) {
	rule := rules[name]
	if rule == nil {
		return
	}
	recipe, varies := make([]string, 0, len(rule.recipe)), false
	for _, line := range rule.recipe {
		varies = varies || strings.Contains(strings.ReplaceAll(line, "$$", ""), "$")
		recipe = append(recipe, strings.ReplaceAll(strings.TrimLeft(line, "@+- \t"), "$$", "$"))
	}
	found := CIStart{File: file, FileLine: lineHolding(data, w.start), Script: name, Unsure: at.unsure}
	// each line has a shell of its own, so none of them moves the next
	if !w.visit(found, strings.Join(recipe, "\n"), at, false) {
		return
	}
	if varies {
		w.config(path.Dir(file), callFiles("make"), "a recipe takes a variable of it, which gragas does not fill in")
	}
	for _, line := range recipe {
		w.text(line, at)
	}
	for _, need := range rule.needs {
		w.target(file, data, rules, need, at)
	}
}

// installScripts are those a package manager runs by itself as it installs.
func installScripts() []string {
	return []string{"preinstall", "install", "postinstall", "preprepare", "prepare", "postprepare"}
}

// packageCall goes after the package script a call names, with those before and
// after it.
func (w *startWalk) packageCall(text string, words []string, at startAt) {
	manager := toolName(unquoted(words[0]))
	name, _, why := scriptName(words, func(word string) bool { return isFile(w.read, at.dir, word) })
	file, data, err := calledFile(w.read, first(at.dir, "."), packageJSON)
	scripts, bad := packageScripts(file, data)
	if why != "" || at.dir == "" || err != nil || bad != nil {
		w.unresolved(text, "npm", at, "gragas cannot say which of its scripts run")
		return
	}
	names := []string{"pre" + name, name, "post" + name}
	switch {
	case name == "", slices.Contains([]string{"install", "i", "add", "ci"}, name):
		names = installScripts()
		at.unsure = first(at.unsure, "gragas cannot say that "+manager+" runs it as it installs")
	case manager != "npm" && manager != "pnpm":
		at.unsure = first(at.unsure, "gragas follows no call through "+manager)
	}
	for _, n := range names {
		if script, ok := scripts[n]; ok {
			at.here = path.Dir(file)
			w.visit(CIStart{File: file, FileLine: lineHolding(data, `"`+n+`"`), Script: n, Unsure: at.unsure}, script, at, true)
		}
	}
}
