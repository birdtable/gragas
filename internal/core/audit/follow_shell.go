package audit

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// shellState is how the shell stands where a statement is read.
type shellState struct {
	errexit, pipefail bool
	// counts says a failure of the whole text fails the gate.
	counts bool
	// last says the text ends with the statement, so its status is the text's.
	last bool
	// vars are the variables handed on to what runs, and locals those the shell
	// alone holds. exporting says set -a is on.
	vars, locals []string
	exporting    bool
	// may are the values a variable may or may not have, and mayLocals those the
	// shell alone holds. Each counts for what can go red, and never for what
	// passes. mayExporting says set -a may be on.
	may, mayLocals []string
	mayExporting   bool
	// away says the shell has left the root, and by what.
	away string
}

// keep takes over what a statement left behind.
func (s *shellState) keep(o shellState) {
	s.errexit, s.pipefail, s.exporting = o.errexit, o.pipefail, o.exporting
	s.vars, s.locals, s.away = o.vars, o.locals, o.away
	s.may, s.mayLocals, s.mayExporting = o.may, o.mayLocals, o.mayExporting
}

// assign notes an assignment that stands alone: it is handed on where the name
// already is.
func (s *shellState) assign(a string) {
	name, _, _ := strings.Cut(a, "=")
	maybe := s.mayExporting || slices.ContainsFunc(s.may, named(name))
	if s.exporting || slices.ContainsFunc(s.vars, named(name)) {
		s.set1(a)
		return
	}
	s.may, s.mayLocals = without(s.may, name), without(s.mayLocals, name)
	s.locals = append(slices.Clone(s.locals), a)
	if maybe {
		s.may = union(s.may, a)
	}
}

// set1 hands on an assignment that surely holds: it ends what its name may
// have held before.
func (s *shellState) set1(a string) {
	name, _, _ := strings.Cut(a, "=")
	s.may, s.mayLocals = without(s.may, name), without(s.mayLocals, name)
	s.vars = append(slices.Clone(s.vars), a)
}

func named(name string) func(string) bool {
	return func(a string) bool { return strings.HasPrefix(a, name+"=") }
}

// without is list without the assignments of name, copied only where it has one.
func without(list []string, name string) []string {
	if !slices.ContainsFunc(list, named(name)) {
		return list
	}
	return slices.DeleteFunc(slices.Clone(list), named(name))
}

// union is list with those of more it does not hold, copied only where it grows.
func union(list []string, more ...string) []string {
	if len(more) == 0 {
		return list
	}
	held := map[string]bool{}
	for _, a := range list {
		held[a] = true
	}
	list = slices.Clip(list)
	for _, a := range more {
		if !held[a] {
			held[a] = true
			list = append(list, a)
		}
	}
	return list
}

// added are those of now that before did not hold.
func added(before, now []string) []string {
	if len(now) == 0 {
		return nil
	}
	held := map[string]bool{}
	for _, a := range before {
		held[a] = true
	}
	return slices.DeleteFunc(slices.Clone(now), func(a string) bool { return held[a] })
}

// branch takes over what a statement that may not have run left behind: o
// started from the state from. What it may set, turn off or move to is taken;
// what it may set or turn on passes nothing.
func (s *shellState) branch(from, o shellState) {
	s.errexit, s.pipefail = s.errexit && o.errexit, s.pipefail && o.pipefail
	s.mayExporting = s.mayExporting || s.exporting || o.mayExporting || o.exporting
	s.exporting = s.exporting && o.exporting
	s.may = union(s.may, slices.Concat(added(from.may, o.may), o.vars[len(from.vars):])...)
	s.mayLocals = union(s.mayLocals, slices.Concat(added(from.mayLocals, o.mayLocals), o.locals[len(from.locals):])...)
	if o.away != from.away {
		s.away = unknownFolder(cmp.Or(o.away, s.away))
	}
}

// notKnown starts the words for a folder gragas does not know.
const notKnown = "in a folder that is not known, "

func unknownFolder(away string) string {
	if strings.HasPrefix(away, notKnown) {
		return away
	}
	return notKnown + away
}

// knownFolder says where a step runs is known.
func knownFolder(away string) bool {
	return !strings.HasPrefix(away, notKnown) && !strings.Contains(away, unknownWord) &&
		strings.Count(away, "{{") == strings.Count(away, "{{.ROOT_DIR}}")
}

// tidy is a folder's path without the "./" before it and the "/" after it.
func tidy(dir string) string {
	for strings.HasPrefix(dir, "./") {
		dir = dir[2:]
	}
	return strings.TrimRight(dir, "/")
}

// moved is the folder after a move to dir from away: known for one plain path
// from the root.
func moved(away, dir string) string {
	if dir != "" && !strings.HasPrefix(dir, "/") && (tidy(dir) == "" || tidy(dir) == ".") {
		return away
	}
	plain := dir != "" && !strings.ContainsAny(dir, "$`*?[{\\") && !strings.Contains(dir, "..") &&
		!strings.HasPrefix(dir, "/") && !strings.HasPrefix(dir, "~") && !strings.HasPrefix(dir, "-") && !strings.Contains(dir, unknownWord)
	dir = tidy(dir)
	to := "after `cd " + dir + "`"
	if away != "" || !plain {
		return unknownFolder(to)
	}
	return to
}

// aWord is a word of a gate's text with its templates, and the cd or pushd it
// is the folder of.
var aWord = regexp.MustCompile(`(\b(?:cd|pushd)(?:[ \t]|\\\n)+)?(?:\{\{[^{}]*\}\}|[^\s;&|()<>{}]|[{}])+`)

// toolless takes off the templates that only say where a tool is. One in the
// folder of a cd, or in the path of an installed program, stays: what it stands
// for is not known, so neither is the file that is run.
func toolless(text string) string {
	return aWord.ReplaceAllStringFunc(text, func(w string) string {
		if aWord.FindStringSubmatch(w)[1] != "" || strings.Contains(w, "node_modules") && strings.Contains(w, ".bin") {
			return w
		}
		return toolPrefix.ReplaceAllString(w, "")
	})
}

// export hands on the value the shell holds for name.
func (s *shellState) export(name string) {
	var maybe []string
	for _, a := range s.mayLocals {
		if named(name)(a) {
			maybe = append(maybe, a)
		}
	}
	for _, a := range slices.Backward(s.locals) {
		if named(name)(a) {
			s.vars = append(slices.Clone(s.vars), a)
			s.may = union(without(s.may, name), maybe...)
			return
		}
	}
	// no value yet: the name is handed on, so a later assignment is too
	if !slices.ContainsFunc(s.vars, named(name)) {
		s.vars = append(slices.Clone(s.vars), name+"=")
	}
	s.may = union(s.may, maybe...)
}

// shell reads text, the content of file, and follows each command of it. A
// failing counts only where it surely fails the text: in a form that is not
// listed here a command is still read, and marked as not counting.
func (f *follower) shell(file, text string, s shellState) shellState {
	if !f.spend(len(text) + callCost) {
		return s
	}
	text = template.ReplaceAllLiteralString(toolless(exeExt.ReplaceAllString(text, "$1")), unknownWord)
	parsed, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil {
		f.lose(file + " does not parse as shell")
		return s
	}
	// a line of the gate's own text is where its steps are reported
	own := len(f.at.Chain) == 1
	start := f.at.Line
	defer func() { f.at.Line = start }()
	for i, stmt := range parsed.Stmts {
		if f.over {
			break
		}
		if own && (start > 0 || file == f.at.File) {
			f.at.Line = max(start, 1) + int(stmt.Pos().Line()) - 1
		}
		inner := s
		inner.last = s.last && i == len(parsed.Stmts)-1
		f.statement(stmt, &inner)
		s.keep(inner)
	}
	return s
}

func (f *follower) statements(stmts []*syntax.Stmt, s *shellState) {
	last := s.last
	for i, stmt := range stmts {
		if f.over {
			break
		}
		s.last = last && i == len(stmts)-1
		f.statement(stmt, s)
	}
	s.last = last
}

// statement reads one statement. What set and export change is kept in s.
func (f *follower) statement(stmt *syntax.Stmt, s *shellState) {
	if f.over {
		return
	}
	counts := s.counts && (s.errexit || s.last) && !stmt.Background && !stmt.Negated
	switch c := stmt.Cmd.(type) {
	case *syntax.CallExpr:
		f.command(c, s, counts)
	case *syntax.DeclClause:
		f.declare(c, s)
	case *syntax.BinaryCmd:
		f.binary(c, s, stmt.Background || stmt.Negated)
	case *syntax.Block:
		if !stmt.Background && !stmt.Negated {
			f.statements(c.Stmts, s)
			return
		}
		inner := *s
		inner.counts = false
		f.statements(c.Stmts, &inner)
	case *syntax.Subshell:
		inner := *s
		inner.counts = counts
		f.statements(c.Stmts, &inner)
	case nil:
	default:
		f.compound(c, s)
	}
}

// compound reads a condition, a loop, a case or a function. Each body starts
// from the state before it, is not counted, and is joined by branch.
func (f *follower) compound(c syntax.Command, s *shellState) {
	switch c := c.(type) {
	case *syntax.IfClause:
		f.choose(c, s)
	case *syntax.CaseClause:
		f.substituted(c.Word, *s)
		from := *s
		for _, item := range c.Items {
			for _, p := range item.Patterns {
				f.substituted(p, from)
			}
			f.body(item.Stmts, from, s)
		}
	case *syntax.WhileClause:
		f.always(c.Cond, s)
		f.body(c.Do, *s, s)
	case *syntax.ForClause:
		f.substituted(c.Loop, *s)
		f.body(c.Do, *s, s)
	case *syntax.FuncDecl:
		f.body([]*syntax.Stmt{c.Body}, *s, s)
	default:
		inner := *s
		inner.counts = false
		syntax.Walk(c, func(n syntax.Node) bool {
			stmt, ok := n.(*syntax.Stmt)
			if ok {
				f.statement(stmt, &inner)
			}
			return !ok
		})
		f.join(s, *s, inner)
	}
}

// choose reads an if with its other arms.
func (f *follower) choose(c *syntax.IfClause, s *shellState) {
	f.always(c.Cond, s)
	from := *s
	f.body(c.Then, from, s)
	switch {
	case c.Else == nil:
	case len(c.Else.Cond) == 0:
		f.body(c.Else.Then, from, s)
	default:
		inner := from
		inner.counts = false
		f.choose(c.Else, &inner)
		f.join(s, from, inner)
	}
}

// always reads the commands of a condition, which run and are not counted.
func (f *follower) always(stmts []*syntax.Stmt, s *shellState) {
	inner := *s
	inner.counts = false
	f.statements(stmts, &inner)
	s.keep(inner)
}

func (f *follower) body(stmts []*syntax.Stmt, from shellState, s *shellState) {
	inner := from
	inner.counts = false
	f.statements(stmts, &inner)
	f.join(s, from, inner)
}

// join is branch, with what it copies counted in the bound.
func (f *follower) join(s *shellState, from, o shellState) {
	if f.over {
		return
	}
	s.branch(from, o)
	f.spend(len(s.may) + len(s.mayLocals))
}

// declare reads export, declare and their like. What each assignment copies is
// counted in the bound.
func (f *follower) declare(c *syntax.DeclClause, s *shellState) {
	exported := c.Variant.Value == "export"
	for _, a := range c.Args {
		if f.over {
			return
		}
		f.substituted(a, *s)
		switch {
		case a.Name == nil:
			flags := ""
			if a.Value != nil {
				flags = wordText(a.Value)
			}
			exported = exported || strings.HasPrefix(flags, "-") && strings.Contains(flags, "x")
			continue
		case !a.Naked && a.Value != nil && exported:
			s.set1(a.Name.Value + "=" + wordText(a.Value))
		case !a.Naked && a.Value != nil:
			s.assign(a.Name.Value + "=" + wordText(a.Value))
		case exported:
			s.export(a.Name.Value)
		}
		f.copied(*s)
	}
}

// copied counts the variables a change has copied.
func (f *follower) copied(s shellState) bool {
	return f.spend(len(s.vars) + len(s.locals) + len(s.may) + len(s.mayLocals))
}

// binary reads a && b, a || b and a | b. loose says the statement is in the
// background or negated, so no failing of it counts.
func (f *follower) binary(c *syntax.BinaryCmd, s *shellState, loose bool) {
	held := s.counts && !loose
	counts := held && (s.errexit || s.last)
	left, right := *s, *s
	switch c.Op {
	case syntax.AndStmt:
		// a failed left side stops no shell: it is the status of the text alone
		left.counts, right.counts = counts && s.last, counts
		f.statement(c.X, &left)
		right.keep(left)
		from := right
		f.statement(c.Y, &right)
		s.keep(left)
		f.join(s, from, right)
	case syntax.OrStmt:
		// an exit on the right stops the shell whether or not errexit is on
		left.counts = held && (exits(c.Y) || counts && fails(c.Y))
		left.last = left.last || left.counts
		f.statement(c.X, &left)
		right.keep(left)
		right.counts = false
		from := right
		f.statement(c.Y, &right)
		s.keep(left)
		f.join(s, from, right)
	default:
		left.counts, right.counts = counts && s.pipefail, counts
		left.last, right.last = true, true
		f.statement(c.X, &left)
		f.statement(c.Y, &right)
	}
}

// exits says a statement ends the shell with a failure, errexit or not.
func exits(stmt *syntax.Stmt) bool {
	if stmt.Background || stmt.Negated {
		return false
	}
	switch c := stmt.Cmd.(type) {
	case *syntax.Block:
		// in a block a bare exit takes the status of the line before it
		last := c.Stmts[len(c.Stmts)-1]
		return !bareExit(last) && exits(last)
	case *syntax.CallExpr:
		_, words := callWords(c)
		if bareExit(stmt) {
			return true
		}
		if len(words) != 2 || words[0] != "exit" && words[0] != "return" {
			return false
		}
		status, err := strconv.Atoi(words[1])
		return err == nil && status != 0
	}
	return false
}

func bareExit(stmt *syntax.Stmt) bool {
	c, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Args) == 0 || c.Args[0].Lit() != "exit" {
		return false
	}
	return len(c.Args) == 1 || len(c.Args) == 2 && slices.Contains([]string{"$?", `"$?"`, "${?}"}, printed(c.Args[1]))
}

// printed is a word as it is written.
func printed(w *syntax.Word) string {
	var b strings.Builder
	if err := syntax.NewPrinter().Print(&b, w); err != nil {
		return ""
	}
	return b.String()
}

// fails says a statement ends with a failure, whatever ran before.
func fails(stmt *syntax.Stmt) bool {
	c, ok := stmt.Cmd.(*syntax.CallExpr)
	return exits(stmt) || ok && len(c.Args) == 1 && c.Args[0].Lit() == "false"
}

// substituted reads the commands inside $( ) and “ of a node, none of which
// counts.
func (f *follower) substituted(node syntax.Node, s shellState) {
	s.counts = false
	syntax.Walk(node, func(n syntax.Node) bool {
		if sub, ok := n.(*syntax.CmdSubst); ok {
			f.statements(sub.Stmts, &s)
			return false
		}
		return true
	})
}

// changeDir notes where the steps after a cd run.
func (s *shellState) changeDir(c *syntax.CallExpr, words []string) {
	if words[0] == "popd" {
		s.away = unknownFolder("after `popd`")
		return
	}
	to := ""
	if len(words) == 2 {
		to = printed(c.Args[len(c.Args)-1])
	}
	switch {
	case slices.Contains([]string{"$(git rev-parse --show-toplevel)", `"$(git rev-parse --show-toplevel)"`}, to):
		s.away = ""
	case !slices.Contains([]string{".", "./", "$PWD", `"$PWD"`}, to):
		s.away = moved(s.away, strings.Join(words[1:], " "))
	}
}

// command reads one simple command.
func (f *follower) command(c *syntax.CallExpr, s *shellState, counts bool) {
	if f.over {
		return
	}
	words, assigns := f.written(c, *s)
	words, assigns, hidden := unwrapped(words, assigns)
	if hidden != "" {
		f.lose(hidden)
		return
	}
	if len(words) == 0 {
		f.alone(assigns, s)
		return
	}
	switch words[0] {
	case "unset":
		f.unset(words[1:], s)
	case "set":
		// set runs nothing: what it changes is kept
		s.set(words[1:])
		return
	case "cd", "pushd", "popd":
		s.changeDir(c, words)
	case ".", "source":
		f.sourced(words[1:], s, counts)
		return
	}
	inner := *s
	inner.counts = counts
	// shared where nothing is added: a copy for each command grows by the square
	inner.vars = slices.Clip(s.vars)
	if len(assigns) > 0 {
		f.copied(*s)
		inner.vars = slices.Concat(s.vars, assigns)
		for _, a := range assigns {
			name, _, _ := strings.Cut(a, "=")
			inner.may = without(inner.may, name)
			if !f.spend(len(inner.may)) {
				return
			}
		}
	}
	// after the switch above: a program named set or cd is no builtin
	name, script, why := f.installed(words[0], inner)
	switch {
	case why != "":
		f.lose(why)
		return
	case script:
		f.script(words[0], true, inner)
		return
	// unwrapped has run, so nothing would take it off and read what it runs
	case isWrapper(name):
		f.lose(notPlain(words[0], name))
		return
	case name != "":
		words[0] = name
	}
	if f.unread(words) {
		return
	}
	if why := f.behindRunner(words); why != "" {
		f.lose(why)
		return
	}
	// what is not read when it stands alone is not read behind a runner either
	if run := unwrappedRunner(words); len(run) > 0 && len(run) < len(words) && !pathOfProject(words[0]) && f.unread(run) {
		return
	}
	if f.call(words, inner) {
		return
	}
	f.step(words, inner)
}

// written are the words and the assignments of a command, once what it
// substitutes is read.
func (f *follower) written(c *syntax.CallExpr, s shellState) (words, assigns []string) {
	for _, a := range c.Args {
		f.substituted(a, s)
		words = append(words, wordText(a))
	}
	for _, a := range c.Assigns {
		f.substituted(a, s)
		if a.Name != nil {
			assigns = append(assigns, a.Name.Value+"="+wordText(a.Value))
		}
	}
	return words, assigns
}

// alone holds assignments that stand alone for the lines below.
func (f *follower) alone(assigns []string, s *shellState) {
	for _, a := range assigns {
		s.assign(a)
		if !f.copied(*s) {
			return
		}
	}
}

func (f *follower) unset(names []string, s *shellState) {
	for _, name := range names {
		if !strings.HasPrefix(name, "-") && f.copied(*s) {
			s.assign(name + "=")
		}
	}
}

// step adds the command the shell runs.
func (f *follower) step(words []string, s shellState) {
	step := f.at
	step.Words, step.Vars, step.May, step.Counts, step.Away = words, s.vars, s.may, s.counts, s.away
	// a step holds its variables, and the rules read them for each run
	// and read its words again for each value a variable they ask may have, and
	// the text of each GOFLAGS
	if !f.spend(1 + len(step.Vars) + len(step.May) + len(words)*asked(step.May) + flagsLength(step)) {
		return
	}
	step.Chain = slices.Clone(f.at.Chain)
	if dir := goDir(words); dir != "" {
		step.Away = moved(step.Away, dir)
	}
	f.out.Steps = append(f.out.Steps, step)
	if hidesFlags(step) {
		f.lose("a test run's flags hold a variable, which may leave tests out or write files")
	}
}

// asked counts the values of the variables a run's rules ask.
func asked(may []string) (n int) {
	for _, a := range may {
		if name, _, _ := strings.Cut(a, "="); slices.Contains([]string{"GOFLAGS", "TURBO_FORCE", "NX_SKIP_NX_CACHE"}, name) {
			n++
		}
	}
	return n
}

// flagsLength is the length of the GOFLAGS a run's rules read: the one that
// surely holds, and each it may have.
func flagsLength(s GateStep) int {
	sure, _ := variableOf(s, "GOFLAGS")
	n := len(sure)
	for _, a := range s.May {
		if named("GOFLAGS")(a) {
			n += len(a)
		}
	}
	return n
}

// set reads the options of set that say what a failure does.
func (s *shellState) set(args []string) {
	for i, a := range args {
		on := strings.HasPrefix(a, "-")
		if !on && !strings.HasPrefix(a, "+") {
			continue
		}
		if strings.Contains(a[1:], "e") {
			s.errexit = on
		}
		if strings.Contains(a[1:], "a") {
			s.exporting = on
		}
		if strings.HasSuffix(a, "o") && i+1 < len(args) {
			switch args[i+1] {
			case "pipefail":
				s.pipefail = on
			case "errexit":
				s.errexit = on
			case "allexport":
				s.exporting = on
			}
		}
	}
}

// valued are the options of a wrapper that take the next word.
func valued(wrapper string) []string {
	return map[string][]string{
		"timeout": {"-s", "-k", "--signal", "--kill-after"},
		"nice":    {"-n", "--adjustment"},
		"env":     {"-u", "--unset"},
		"sudo":    {"-u", "-g", "-h", "-p", "-r", "-t", "-U"},
		"time":    {"-o", "-f"},
		"exec":    {"-a"},
	}[wrapper]
}

// moving are the options of a wrapper that change what the words after it are,
// or where they run.
func moving(wrapper string) []string {
	return map[string][]string{
		"env":  {"-C", "--chdir", "-S", "--split-string"},
		"sudo": {"-D", "--chdir"},
	}[wrapper]
}

// pastOptions takes off the options and assignments a wrapper is given.
func pastOptions(wrapper string, words, assigns []string) (rest, vars []string, hidden string) {
	for len(words) > 0 && (strings.HasPrefix(words[0], "-") || strings.Contains(words[0], "=")) {
		option, _, _ := strings.Cut(words[0], "=")
		if slices.Contains(moving(wrapper), option) {
			return nil, assigns, wrapper + " is given " + option + ", which gragas does not follow"
		}
		switch {
		case slices.Contains(valued(wrapper), words[0]) && len(words) > 1:
			words = words[1:]
		case !strings.HasPrefix(words[0], "-"):
			assigns = append(assigns, words[0])
		}
		words = words[1:]
	}
	return words, assigns, ""
}

// isWrapper says a program runs the words after it.
func isWrapper(name string) bool {
	return slices.Contains([]string{"builtin", "exec", "env", "time", "sudo", "nohup", "nice", "timeout", "command"}, name)
}

func notPlain(word, wrapper string) string {
	return word + " is a path, and " + wrapper + " is read by its plain name alone, so it is not followed"
}

// unwrapped takes off the programs that run the words after them. hidden is why
// what runs is not known.
func unwrapped(words, assigns []string) (rest, vars []string, hidden string) {
	for len(words) > 1 {
		name := path.Base(words[0])
		if !isWrapper(name) {
			break
		}
		if words[0] != name {
			// a path from the root is followed nowhere, and one of the project is
			if strings.HasPrefix(words[0], "/") {
				return nil, assigns, notPlain(words[0], name)
			}
			break
		}
		if name == "command" && strings.HasPrefix(words[1], "-") {
			break
		}
		if words, assigns, hidden = pastOptions(name, words[1:], assigns); hidden != "" {
			return nil, assigns, hidden
		}
		if name == "timeout" && len(words) > 0 {
			words = words[1:]
		}
	}
	return words, assigns, ""
}
