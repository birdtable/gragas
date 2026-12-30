package audit

import (
	"cmp"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pathglob"
)

// The script check asks that each tracked file of the folders a project names
// is reached from a hook file, a tier task or a workflow, through task calls,
// called package scripts, a Makefile and called scripts. It reads and runs
// nothing: a path, a glob or the folder named in a command or in a value a
// command may be given counts, so a name in an echo counts too. Where one of the ways cannot be followed there
// is no finding, only the row that says what was not read.

// ScriptInput is what the script check reads.
type ScriptInput struct {
	// Folders are the ones the project names for its check scripts, Uncalled
	// those of their files that only people or another system call.
	Folders  []string
	Uncalled []model.UncalledScript
	Src      fs.FS
	Tracked  []string
	Read     func(name string) (string, error)
	// TaskFiles are the names the task runner looks for, Tiers the tasks that
	// hold the tiers and Hooks the files a hook or a CI line may be in.
	TaskFiles, Tiers, Hooks []string
	Today                   string
	// NewCI says .gitlab-ci.yml is new in the change: the scripts are judged by
	// the other files, and one it alone calls or names is a row. So they are too
	// where it was there before and another file that calls is there.
	NewCI bool
}

type reach struct {
	in      ScriptInput
	tracked map[string]bool
	dirs    map[string][]string
	seen    map[string]bool
	scripts map[string]string
	tasks   *tierRun
	unread  []string
	// beside says .gitlab-ci.yml is read after the other files have judged.
	beside bool
	// hooks are the files a hook runs, each from the root.
	hooks map[string]bool
	// at is the file being read, which each row names.
	at string
	// kept is each text that was read, for the names that stand in it.
	kept []readText
}

// CheckScripts is the script check's findings and rows.
func CheckScripts(rules RepoRules, in ScriptInput) ([]Finding, []NotChecked) {
	if len(in.Folders) == 0 {
		return nil, []NotChecked{Unjudged(KeyScripts, noFolders)}
	}
	r := &reach{in: in, tracked: map[string]bool{}, dirs: map[string][]string{}, seen: map[string]bool{}, hooks: map[string]bool{}}
	for _, p := range in.Tracked {
		r.tracked[p] = true
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			r.dirs[d] = append(r.dirs[d], p)
		}
	}
	if len(in.TaskFiles) == 0 {
		r.cannot(noTierTable)
	}
	r.packageScripts()
	r.taskFile()
	r.entries()
	r.beside = r.in.NewCI || r.tracked[GitLabCI] && r.called()
	if r.tracked[GitLabCI] && !r.beside {
		r.cannot(gitlabUnread)
	}

	var out []Finding
	var rows []NotChecked
	held := map[string]bool{}
	for _, e := range in.Uncalled {
		if e.Until < in.Today {
			out = append(out, found(rules, KeyScripts, e.Path, 0, "its row in uncalled ended on "+e.Until+": call the script, delete it or give the row a new date"))
		}
		held[e.Path] = true
		if e.Until >= in.Today && r.tracked[e.Path] && !r.seen[e.Path] {
			rows = append(rows, Unjudged(KeyScripts, e.Path+" is exempt until "+e.Until+" and was asked for no caller"))
		}
	}
	if len(r.unread) > 0 {
		slices.Sort(r.unread)
		for _, why := range slices.Compact(r.unread) {
			rows = append(rows, Unjudged(KeyScripts, noScript+why))
		}
		return out, rows
	}
	found, named := r.uncalledOf(rules, held)
	found, added := r.newCI(found)
	return append(out, found...), slices.Concat(rows, named, added)
}

// called says a file that can call a script, other than .gitlab-ci.yml, is
// there to be read: a workflow, a task file, a package script or a hook.
func (r *reach) called() bool {
	return len(r.hooks) > 0 || len(r.scripts) > 0 || slices.ContainsFunc(r.in.Tracked, func(p string) bool {
		return isWorkflow(p) || isHookConfig(p) || slices.Contains(r.in.TaskFiles, p)
	})
}

func isWorkflow(p string) bool {
	return path.Dir(p) == ".github/workflows" && (strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml"))
}

func isHookConfig(p string) bool {
	return slices.Contains([]string{"lefthook.yml", "lefthook.yaml", ".lefthook.yml", ".lefthook.yaml", ".pre-commit-config.yaml"}, p)
}

// uncalledOf is each script nothing reaches: a finding, or a row where what was
// read names it.
func (r *reach) uncalledOf(rules RepoRules, held map[string]bool) (out []Finding, rows []NotChecked) {
	for _, p := range r.in.Tracked {
		if !r.checked(p) || r.seen[p] || held[p] {
			continue
		}
		if at := namedIn(r.kept, p); at != "" {
			rows = append(rows, Unjudged(KeyScripts, p+" is named in "+at+" in a way that is not followed"))
		} else {
			out = append(out, found(rules, KeyScripts, p, 0, "no hook file, tier task or workflow run line reaches it "+
				"(a script people alone call has a row in uncalled of the checks file, with a reason and a date)"))
		}
	}
	return out, rows
}

// checked says whether p is at or below a folder the project names. A Go test
// file is run by its package's test command, so it is not asked.
func (r *reach) checked(p string) bool {
	if strings.HasSuffix(p, "_test.go") {
		return false
	}
	return slices.ContainsFunc(r.in.Folders, func(f string) bool {
		f = path.Join(f)
		return p == f || strings.HasPrefix(p, f+"/")
	})
}

func (r *reach) cannot(why string) {
	if r.at != "" && !strings.Contains(why, r.at) {
		named := why + " (in " + r.at + ")"
		for _, start := range []string{"a line", "a command", "a path", "a call", "a task"} {
			if rest, ok := strings.CutPrefix(why, start+" "); ok {
				named = start + " in " + r.at + " " + rest
				break
			}
		}
		why = named
	}
	r.unread = append(r.unread, why)
}

// reading names p as the file being read, until the call it returns.
func (r *reach) reading(p string) func() {
	was := r.at
	r.at = p
	return func() { r.at = was }
}

// entries reads the hook files and the workflows, and the tier tasks.
func (r *reach) entries() {
	for _, p := range r.in.Tracked {
		top, _, _ := strings.Cut(p, "/")
		switch {
		case isWorkflow(p):
			r.workflow(p)
		case isHookConfig(p):
			r.hookConfig(p)
		case p == GitLabCI:
			// newCI reads it, after the files that are judged
		case top == ".husky" || top == ".githooks" || top == ".lefthook" || slices.Contains(r.in.Hooks, p):
			r.hooks[p] = true
			r.file(p)
		}
	}
	if r.tasks != nil {
		defer r.reading(r.tasks.file)()
	}
	for _, name := range r.in.Tiers {
		if r.tasks == nil {
			break
		}
		if key, task, in := r.tasks.taskOf("", name); task != nil {
			r.task(key, task, in)
		} else if tasks := r.tasks.doc.Sub("tasks"); tasks != nil {
			if _, short := tasks.Get(name); short {
				r.cannot("a task of a tier is written short, which is not read")
			}
		}
	}
}

func (r *reach) document(p string) *ordered.Map {
	return r.parsed(p, ordered.ParseAliasedTextKeys)
}

func (r *reach) parsed(p string, parse func([]byte) (any, error)) *ordered.Map {
	text, err := r.in.Read(p)
	if err != nil {
		r.cannot(p + " could not be read")
		return nil
	}
	v, err := parse([]byte(text))
	doc, ok := v.(*ordered.Map)
	if err != nil || !ok {
		r.cannot(noMapping(p, err))
		return nil
	}
	return doc
}

func (r *reach) workflow(p string) {
	defer r.reading(p)()
	doc := r.document(p)
	if doc == nil || doc.Sub("jobs") == nil {
		return
	}
	local := func(m *ordered.Map) {
		if strings.HasPrefix(m.Str("uses"), "./") {
			r.cannot(p + " uses a local action or workflow, which is not followed")
		}
	}
	jobs := doc.Sub("jobs")
	r.all(doc.Sub("env"), "")
	for _, id := range jobs.Keys() {
		job := jobs.Sub(id)
		if job == nil {
			continue
		}
		local(job)
		dir := cmp.Or(runFolder(job), runFolder(doc))
		for _, k := range []string{"env", "with", "strategy"} {
			r.all(job.Sub(k), "")
		}
		for _, v := range job.List("steps") {
			step, ok := v.(*ordered.Map)
			if !ok {
				continue
			}
			local(step)
			from := r.folder(cmp.Or(step.Str("working-directory"), dir))
			r.all(step.Sub("env"), from)
			r.all(step.Sub("with"), from)
			r.text(step.Str("run"), from)
		}
	}
}

// runFolder is the folder a workflow's or a job's defaults give its run lines.
func runFolder(m *ordered.Map) string {
	if d := m.Sub("defaults"); d != nil && d.Sub("run") != nil {
		return d.Sub("run").Str("working-directory")
	}
	return ""
}

// rootForm is a way to write the repository's root at the start of a folder.
var rootForm = regexp.MustCompile(`^(\{\{\s*\.ROOT_DIR\s*\}\}|\$\{\{\s*github\.workspace\s*\}\}|\$GITHUB_WORKSPACE|\$\{GITHUB_WORKSPACE\})(/|$)`)

// folder is the folder dir names, "" for the root or none, and a row where it
// is computed.
func (r *reach) folder(dir string) string {
	dir = rootForm.ReplaceAllString(dir, "")
	if strings.Contains(dir, "$") || strings.Contains(dir, "{{") {
		r.cannot("a command runs in a folder that is computed")
		return ""
	}
	if dir = path.Join(dir); dir == "." {
		return ""
	}
	return dir
}

// all reads every string below v as a command run in the folder from.
func (r *reach) all(v any, from string) {
	switch v := v.(type) {
	case string:
		r.text(v, from)
	case []any:
		for _, e := range v {
			r.all(e, from)
		}
	case *ordered.Map:
		if v == nil {
			return
		}
		// a hook runner's command names its folder under root
		if root := v.Str("root"); root != "" {
			from = r.folder(root)
		}
		for _, k := range v.Keys() {
			e, _ := v.Get(k)
			r.all(e, from)
		}
	}
}

// hookConfig reads every string a hook runner's file holds.
func (r *reach) hookConfig(p string) {
	defer r.reading(p)()
	doc := r.document(p)
	if doc == nil {
		return
	}
	for _, k := range []string{"extends", "remotes"} {
		if _, ok := doc.Get(k); ok {
			r.cannot(p + " takes hooks from another file (" + k + ")")
		}
	}
	r.all(doc, "")
}

func (r *reach) taskFile() {
	i := slices.IndexFunc(r.in.TaskFiles, func(n string) bool { return r.tracked[n] })
	if i < 0 {
		return
	}
	file := r.in.TaskFiles[i]
	doc := r.parsed(file, ordered.ParseTaskfileTextKeys)
	if doc == nil {
		return
	}
	// its findings are only counted here, so they quote nothing
	quiet := func(string) string { return "" }
	t := &tierRun{in: TierInput{Repo: r.in.Src, Tiers: Tiers{Taskfiles: r.in.TaskFiles}, Say: quiet}, file: file, doc: doc, res: &Result{}}
	t.loadScopes()
	// A local include that is not there is a finding of the tier read.
	if len(t.res.Findings) > 0 {
		r.cannot("an include of " + file + " cannot be read")
	}
	r.tasks = t
}

// task walks one task: its deps, its cmds and the calls among them.
func (r *reach) task(key string, task *ordered.Map, scopeName string) {
	id := "task " + key
	if r.seen[id] {
		return
	}
	r.seen[id] = true
	if sc := r.tasks.scopes[scopeName]; sc != nil {
		defer r.reading(sc.file)()
	}
	prefix := scopeName
	if prefix != "" {
		prefix += ":"
	}
	call := func(name string) {
		if key, task, in := r.tasks.taskOf(prefix, name); task != nil {
			r.task(key, task, in)
			return
		}
		r.cannot("a task calls another that is not read")
	}
	from := r.scopeFolder(scopeName)
	if dir := task.Str("dir"); dir != "" {
		if rootForm.MatchString(dir) {
			from = r.folder(dir)
		} else {
			from = path.Join(from, r.folder(dir))
		}
	}
	// a command may be given what a variable of the file holds
	if sc := r.tasks.scopes[scopeName]; sc != nil && !r.seen["values "+scopeName] {
		r.seen["values "+scopeName] = true
		r.all(sc.doc.Sub("vars"), from)
		r.all(sc.doc.Sub("env"), from)
	}
	r.all(task.Sub("vars"), from)
	r.all(task.Sub("env"), from)
	for _, k := range []string{"deps", "cmds", "cmd"} {
		v, ok := task.Get(k)
		if !ok {
			continue
		}
		list, isList := v.([]any)
		if !isList {
			list = []any{v}
		}
		for _, e := range list {
			r.entry(e, k == "deps", from, call)
		}
	}
	r.all(task.List("status"), from)
	r.all(task.List("preconditions"), from)
}

// scopeFolder is the folder an include gives the tasks of the scope ns.
func (r *reach) scopeFolder(ns string) string {
	if ns == "" {
		return ""
	}
	parent, last := "", ns
	if before, after, ok := strings.CutLast(ns, ":"); ok {
		parent, last = before, after
	}
	if sc := r.tasks.scopes[parent]; sc != nil && sc.doc.Sub("includes") != nil {
		if inc := sc.doc.Sub("includes").Sub(last); inc != nil && inc.Str("dir") != "" {
			return path.Join(path.Dir(sc.file), r.folder(inc.Str("dir")))
		}
	}
	return r.scopeFolder(parent)
}

// entry is one dep or command of a task, run in the folder from.
func (r *reach) entry(e any, dep bool, from string, call func(string)) {
	switch e := e.(type) {
	case string:
		if dep {
			call(e)
			return
		}
		r.text(e, from)
	case *ordered.Map:
		if name := e.Str("task"); name != "" {
			call(name)
		}
		for _, k := range []string{"cmd", "defer", "for", "vars", "env"} {
			v, _ := e.Get(k)
			r.all(v, from)
		}
	}
}

func (r *reach) packageScripts() {
	if !r.tracked["package.json"] {
		return
	}
	doc := r.document("package.json")
	if doc == nil || doc.Sub("scripts") == nil {
		return
	}
	r.scripts = map[string]string{}
	for _, k := range doc.Sub("scripts").Keys() {
		r.scripts[k] = doc.Sub("scripts").Str(k)
	}
}

// file reaches a tracked file and reads what it calls in turn.
func (r *reach) file(p string) {
	if r.seen[p] {
		return
	}
	r.seen[p] = true
	defer r.reading(p)()
	text, err := r.in.Read(p)
	if err != nil {
		// a large data file below a named folder calls nothing
		if !r.checked(p) || isScript(p) {
			r.cannot(p + " could not be read")
		}
		return
	}
	if strings.ContainsRune(text, 0) {
		return
	}
	from := path.Dir(p)
	at := from
	if r.hooks[p] {
		at = ""
	}
	shell := isShell(p, text)
	if !shell {
		r.quoted(text, at)
	}
	r.scan(text, from, at, shell)
}

var (
	// whereAt is a variable or a substitution that only says where a path
	// starts.
	whereAt    = regexp.MustCompile(`(^|[\s=(;|&<>])(?:\{\{[^{}]*\}\}|\$\{\{[^{}]*\}\}|\$\{[A-Za-z_]\w*\}|\$[A-Za-z_]\w*|\$\([^()]*(?:\([^()]*\))?[^()]*\))/`)
	expression = regexp.MustCompile(`\$?\{\{[^{}]*\}\}`)
	taskExe    = regexp.MustCompile(`\{\{\s*\.TASK_EXE\s*\}\}`)
)

// scriptExt is the endings a computed path is held to be a script by.
func scriptExt() []string {
	return []string{".sh", ".bash", ".js", ".mjs", ".cjs", ".ts", ".py", ".rb", ".ps1"}
}

// text reads one command, run in the folder from, for what it reaches.
func (r *reach) text(s, from string) { r.scan(s, from, from, true) }

// scan reads a command or a file for what it reaches: its words from the root
// and from the folder from, and in a shell the calls of a runner, run in at.
func (r *reach) scan(s, from, at string, shell bool) {
	r.kept = append(r.kept, readText{r.at, s})
	s = strings.NewReplacer(`"`, "", `'`, "", "\\\n", " ").Replace(taskExe.ReplaceAllString(s, "task"))
	s = strings.ReplaceAll(s, atTop, ".")
	s = expression.ReplaceAllString(whereAt.ReplaceAllString(s, "${1}"+started), "$$T")
	moved, outer := false, []bool{}
	makefile := isMakefile(r.at)
	for _, c := range signedCommands(s) {
		words := c.words(makefile)
		if to, ok := cd(words); shell && ok {
			moved = cdLeaves(to, from)
		} else if moved && r.calls(words) {
			r.cannot("a line calls something after a cd, which is not followed")
		}
		for i, w := range words {
			if shell {
				r.runner(words[:i], path.Base(strings.ReplaceAll(w, started, "")), words[i+1:], at)
			}
			for _, part := range strings.FieldsFunc(w, func(c rune) bool { return c == '=' || c == ',' }) {
				r.word(strings.TrimRight(part, ":"), from)
			}
		}
		// a cd in a subshell ends with it
		moved, outer = subshell(c.end, moved, outer)
	}
}

// runner follows a call of the task runner, of a package script or of make.
func (r *reach) runner(before []string, name string, after []string, from string) {
	if !starts(before) {
		if isRunner(name) && wrapped(before) {
			r.cannot("a line calls " + name + " through another command, which is not followed")
		}
		return
	}
	switch name {
	case "task":
		r.taskCall(after)
	case "npm", "pnpm", "yarn", "bun":
		r.scriptCall(after, from)
	case "make":
		r.makeCall(after, from)
	}
}

// makeCall reads the root's Makefile whole: each target's commands count.
func (r *reach) makeCall(after []string, from string) {
	if slices.ContainsFunc(after, func(a string) bool { return hasAnyPrefix(a, "-C", "-f", "--directory", "--file", "--makefile") }) || from != "" && from != "." {
		r.cannot("a line runs make for another file or folder, which is not read")
		return
	}
	for _, name := range []string{"GNUmakefile", "makefile", "Makefile"} {
		if r.tracked[name] {
			r.file(name)
		}
	}
}

// starts says whether the word after these is a command.
func starts(before []string) bool {
	if !slices.ContainsFunc(before, func(w string) bool { return !strings.Contains(w, "=") }) {
		return true
	}
	return slices.Contains([]string{"--", "tool", "exec", "then", "do", "else", "!", "if"}, before[len(before)-1])
}

func (r *reach) taskCall(after []string) {
	for _, a := range after {
		switch {
		case a == "--":
			return
		case hasAnyPrefix(a, "-t", "-d", "--taskfile", "--dir"):
			r.cannot("a call of the task runner names another Taskfile or folder")
			return
		case strings.HasPrefix(a, "-") || strings.Contains(a, "="):
			continue
		}
		if r.tasks != nil {
			if key, task, in := r.tasks.taskOf("", a); task != nil {
				r.task(key, task, in)
				continue
			}
		}
		r.cannot("a line calls a task that is not read")
	}
}

func (r *reach) scriptCall(after []string, from string) {
	if len(after) == 0 {
		return
	}
	if optioned(after) {
		r.cannot("a line gives the package manager an option before the script's name, which is not followed")
		return
	}
	script, run := after[0], false
	if (script == "run" || script == "run-script") && len(after) > 1 {
		script, run = after[1], true
	}
	if script == "t" {
		script = "test"
	}
	if _, ok := r.scripts[script]; (ok || run) && from != "" && from != "." && r.tracked[path.Join(from, "package.json")] {
		r.cannot("a line runs a package script of another folder, which is not read")
		return
	}
	if _, ok := r.scripts[script]; !ok {
		if run || script == "test" {
			r.cannot("a line runs a package script that the root's package.json does not have")
		}
		return
	}
	if r.seen["script "+script] {
		return
	}
	r.seen["script "+script] = true
	defer r.reading("package.json")()
	for _, k := range []string{"pre" + script, script, "post" + script} {
		r.text(r.scripts[k], "")
	}
}

// word reaches what one word of a command names, from the root or from the
// folder of the file that holds it.
func (r *reach) word(w, from string) {
	// a Go pattern names the folder it starts at
	w = strings.TrimSuffix(w, "/...")
	marked := strings.Contains(w, started)
	w = strings.ReplaceAll(w, started, "")
	if strings.Contains(w, "$") {
		beside := !strings.HasPrefix(w, "/") && r.checked(path.Join(from, w))
		if (marked || strings.Contains(w, "/")) && (isScript(w) || r.checked(path.Join(w)) || beside) {
			r.cannot("a path is computed, and what it names is not known")
		}
		return
	}
	at := []string{path.Join(w)}
	if from != "" && from != "." {
		at = append(at, path.Join(from, w))
	}
	for _, c := range at {
		if c != "" && c != "." && !strings.HasPrefix(c, "..") && !strings.HasPrefix(c, "/") {
			r.named(c, w)
		}
	}
}

// named reaches what the path c, written as w, names.
func (r *reach) named(c, w string) {
	switch {
	case isGlob(c, w):
		r.glob(c, w)
	case r.tracked[c]:
		r.file(c)
	case r.dirs[c] != nil:
		// A folder below a named one counts whole; any other is read for
		// what its own files call.
		for _, p := range r.dirs[c] {
			if r.checked(c) || path.Dir(p) == c && strings.Contains(w, "/") {
				r.file(p)
			}
		}
	case strings.HasPrefix(w, "./") || strings.HasPrefix(w, "../"):
		// An import may leave the ending out.
		for _, ext := range scriptExt() {
			if r.tracked[c+ext] {
				r.file(c + ext)
			}
		}
	}
}

func isScript(w string) bool { return slices.Contains(scriptExt(), path.Ext(w)) }

// isGlob says whether c, written as w, is a glob: stars and slashes alone are a
// case's branch or a comment's mark.
func isGlob(c, w string) bool {
	return strings.ContainsAny(c, "*?") && strings.Trim(w, "*/") != "" && (strings.Contains(w, "/") || path.Ext(w) != "")
}

// glob reaches the files the glob c names, written as w, once. A word of more
// bytes than a file set's glob may have is not followed.
func (r *reach) glob(c, w string) {
	if r.seen["glob "+c] {
		return
	}
	r.seen["glob "+c] = true
	// a word outside the grammar is no glob and names nothing
	g, err := pathglob.Parse(c)
	if err != nil {
		return
	}
	if len(w) > maxGlobBytes {
		r.cannot(fmt.Sprintf("a line names a glob of more than %d bytes, which is not followed", maxGlobBytes))
		return
	}
	for _, p := range r.in.Tracked {
		if g.Match(p) {
			r.file(p)
		}
	}
}
