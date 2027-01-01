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
	// vars are the variables set for what runs.
	vars []string
}

// shell reads text, the content of file, and follows each command of it. A
// failing counts only where it surely fails the text: in a form that is not
// listed here a command is still read, and marked as not counting.
func (f *follower) shell(file, text string, s shellState) {
	text = template.ReplaceAllLiteralString(toolPrefix.ReplaceAllString(exeExt.ReplaceAllString(text, "$1"), ""), unknownWord)
	parsed, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil {
		f.lose(file + " does not parse as shell")
		return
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
		s.errexit, s.pipefail, s.vars = inner.errexit, inner.pipefail, inner.vars
	}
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
			if c.Variant.Value == "export" && a.Name != nil && a.Value != nil {
				s.vars = append(slices.Clone(s.vars), a.Name.Value+"="+wordText(a.Value))
			}
		}
	case *syntax.BinaryCmd:
		f.binary(c, s, counts)
	case *syntax.Block:
		f.statements(c.Stmts, s)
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
	}
}

// binary reads a && b, a || b and a | b.
func (f *follower) binary(c *syntax.BinaryCmd, s *shellState, counts bool) {
	left, right := *s, *s
	left.counts, right.counts = counts, counts
	switch c.Op {
	case syntax.AndStmt:
		// a failed left side stops no shell: it is the status of the text alone
		left.counts = counts && s.last
		right.counts = s.counts && (s.errexit || s.last)
	case syntax.OrStmt:
		left.counts = counts && fails(c.Y)
		right.counts = false
		right.errexit = false
	default:
		left.counts = counts && s.pipefail
		left.last, right.last = true, true
	}
	f.statement(c.X, &left)
	f.statement(c.Y, &right)
}

// fails says a statement ends the shell with a failure, whatever ran before.
func fails(stmt *syntax.Stmt) bool {
	c, ok := stmt.Cmd.(*syntax.CallExpr)
	if !ok || len(c.Args) == 0 {
		return false
	}
	_, words := callWords(c)
	return len(words) == 2 && (words[0] == "exit" || words[0] == "return") && words[1] != "0" || len(words) == 1 && words[0] == "false"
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
	assigns, words := callWords(c)
	words, assigns = unwrapped(words, assigns)
	if len(words) == 0 {
		// an assignment alone holds for the lines below
		s.vars = append(slices.Clone(s.vars), assigns...)
		return
	}
	// set runs nothing: what it changes is kept
	if words[0] == "set" {
		s.set(words[1:])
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
		if strings.HasSuffix(a, "o") && i+1 < len(args) {
			switch args[i+1] {
			case "pipefail":
				s.pipefail = on
			case "errexit":
				s.errexit = on
			}
		}
	}
}

// unwrapped takes off the programs that run the words after them.
func unwrapped(words, assigns []string) ([]string, []string) {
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
			if strings.Contains(words[0], "=") && !strings.HasPrefix(words[0], "-") {
				assigns = append(assigns, words[0])
			}
			words = words[1:]
		}
		if name == "timeout" && len(words) > 0 {
			words = words[1:]
		}
	}
	return words, assigns
}
