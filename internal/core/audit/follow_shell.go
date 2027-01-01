package audit

import (
	"path"
	"slices"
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
	// away says the shell has left the root, and by what.
	away string
}

// keep takes over what a statement left behind.
func (s *shellState) keep(o shellState) {
	s.errexit, s.pipefail, s.exporting = o.errexit, o.pipefail, o.exporting
	s.vars, s.locals, s.away = o.vars, o.locals, o.away
}

// assign notes an assignment that stands alone: it is handed on where the name
// already is.
func (s *shellState) assign(a string) {
	name, _, _ := strings.Cut(a, "=")
	named := func(v string) bool { return strings.HasPrefix(v, name+"=") }
	if s.exporting || slices.ContainsFunc(s.vars, named) {
		s.vars = append(slices.Clone(s.vars), a)
		return
	}
	s.locals = append(slices.Clone(s.locals), a)
}

// export hands on the value the shell holds for name.
func (s *shellState) export(name string) {
	for _, a := range slices.Backward(s.locals) {
		if strings.HasPrefix(a, name+"=") {
			s.vars = append(slices.Clone(s.vars), a)
			return
		}
	}
}

// shell reads text, the content of file, and follows each command of it. A
// failing counts only where it surely fails the text: in a form that is not
// listed here a command is still read, and marked as not counting.
func (f *follower) shell(file, text string, s shellState) shellState {
	if !f.spend(len(text) + callCost) {
		return s
	}
	text = template.ReplaceAllLiteralString(toolPrefix.ReplaceAllString(exeExt.ReplaceAllString(text, "$1"), ""), unknownWord)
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
		s.last = last && i == len(stmts)-1
		f.statement(stmt, s)
	}
	s.last = last
}

// statement reads one statement. What set and export change is kept in s.
func (f *follower) statement(stmt *syntax.Stmt, s *shellState) {
	counts := s.counts && (s.errexit || s.last) && !stmt.Background && !stmt.Negated
	switch c := stmt.Cmd.(type) {
	case *syntax.CallExpr:
		f.command(c, s, counts)
	case *syntax.DeclClause:
		for _, a := range c.Args {
			f.substituted(a, *s)
			switch {
			case c.Variant.Value != "export" || a.Name == nil:
			case a.Naked:
				s.export(a.Name.Value)
			case a.Value != nil:
				s.vars = append(slices.Clone(s.vars), a.Name.Value+"="+wordText(a.Value))
			}
		}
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
		// a condition, a loop, a case or a function: read, and not counted
		inner := *s
		inner.counts = false
		syntax.Walk(c, func(n syntax.Node) bool {
			if call, ok := n.(*syntax.CallExpr); ok {
				f.command(call, &inner, false)
				return false
			}
			return true
		})
		if inner.away != "" {
			s.away = inner.away
		}
	}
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
		f.statement(c.Y, &right)
		s.keep(right)
	case syntax.OrStmt:
		// an exit on the right stops the shell whether or not errexit is on
		left.counts = held && (exits(c.Y) || counts && fails(c.Y))
		left.last = left.last || left.counts
		f.statement(c.X, &left)
		right.keep(left)
		right.counts, right.errexit = false, false
		f.statement(c.Y, &right)
		s.keep(left)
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
		return bareExit(stmt) || len(words) == 2 && (words[0] == "exit" || words[0] == "return") && words[1] != "0"
	}
	return false
}

func bareExit(stmt *syntax.Stmt) bool {
	c, ok := stmt.Cmd.(*syntax.CallExpr)
	return ok && len(c.Args) == 1 && c.Args[0].Lit() == "exit"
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

// command reads one simple command.
func (f *follower) command(c *syntax.CallExpr, s *shellState, counts bool) {
	for _, a := range c.Args {
		f.substituted(a, *s)
	}
	for _, a := range c.Assigns {
		f.substituted(a, *s)
	}
	var assigns, words []string
	for _, a := range c.Assigns {
		if a.Name != nil {
			assigns = append(assigns, a.Name.Value+"="+wordText(a.Value))
		}
	}
	for _, a := range c.Args {
		words = append(words, wordText(a))
	}
	words, assigns, hidden := unwrapped(words, assigns)
	if hidden != "" {
		f.lose(hidden)
		return
	}
	if len(words) == 0 {
		// an assignment alone holds for the lines below
		for _, a := range assigns {
			s.assign(a)
		}
		return
	}
	switch words[0] {
	case "set":
		// set runs nothing: what it changes is kept
		s.set(words[1:])
		return
	case "cd", "pushd":
		if atRoot(c.Args[len(c.Args)-len(words)+1:]) {
			s.away = ""
		} else {
			s.away = "after `" + strings.Join(words, " ") + "`"
		}
	case ".", "source":
		f.sourced(words[1:], s, counts)
		return
	}
	inner := *s
	inner.counts = counts
	inner.vars = slices.Concat(s.vars, assigns)
	if f.unread(words) || f.call(words, inner) {
		return
	}
	step := f.at
	step.Words, step.Vars, step.Counts = words, inner.vars, counts
	step.Chain = slices.Clone(f.at.Chain)
	f.out.Steps = append(f.out.Steps, step)
	if hidesFlags(step) {
		f.lose("a test run's flags hold a variable, which may leave tests out or write files")
	}
}

// atRoot says the folder of a cd is the root of the project, as it is written.
func atRoot(args []*syntax.Word) bool {
	if len(args) != 1 {
		return false
	}
	var b strings.Builder
	if err := syntax.NewPrinter().Print(&b, args[0]); err != nil {
		return false
	}
	return slices.Contains([]string{".", "./", "$PWD", `"$PWD"`, "$(git rev-parse --show-toplevel)", `"$(git rev-parse --show-toplevel)"`}, b.String())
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

// unwrapped takes off the programs that run the words after them. hidden is why
// what runs is not known.
func unwrapped(words, assigns []string) (rest, vars []string, hidden string) {
	for len(words) > 1 {
		name := path.Base(words[0])
		if !slices.Contains([]string{"exec", "env", "time", "sudo", "nohup", "nice", "timeout", "command"}, name) {
			break
		}
		if name == "command" && strings.HasPrefix(words[1], "-") {
			break
		}
		words = words[1:]
		for len(words) > 0 && (strings.HasPrefix(words[0], "-") || strings.Contains(words[0], "=")) {
			option, _, _ := strings.Cut(words[0], "=")
			if slices.Contains(moving(name), option) {
				return nil, assigns, name + " is given " + option + ", which gragas does not follow"
			}
			switch {
			case slices.Contains(valued(name), words[0]) && len(words) > 1:
				words = words[1:]
			case !strings.HasPrefix(words[0], "-"):
				assigns = append(assigns, words[0])
			}
			words = words[1:]
		}
		if name == "timeout" && len(words) > 0 {
			words = words[1:]
		}
	}
	return words, assigns, ""
}
