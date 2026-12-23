package audit

import (
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// Unformatted is what the table says of the format check: the formatters it
// reads by their flags, and the fix a finding names.
type Unformatted struct {
	Fix        string
	Formatters []Formatter
}

// Formatter is one program that formats. Command is the word after it that
// formats, "" for the program itself. Diffs are the flags that end it red on
// an unformatted file, Writes those that rewrite the files and end it green,
// and Lists the one that prints the files and ends it green. Since names the
// release from which the Diffs end it red, "" for every one, and NeedsPath says
// that with no path it reads its input and not the files.
type Formatter struct {
	Program, Command string
	Diffs, Writes    []string
	Lists            string
	Since            string
	NeedsPath        bool
}

// ending is what a command does on an unformatted file.
type ending int

const (
	// noFormatter: the statement runs no formatter and tests no output of one.
	noFormatter ending = iota
	// endsUnread: the check does not read this way of writing it.
	endsUnread
	// endsGreen: the command ends green on an unformatted file.
	endsGreen
	// endsRed: the command ends red on an unformatted file.
	endsRed
	// endsUnsure: it ends red from a release on that the check cannot see.
	endsUnsure
)

// formatted holds the format member to a command that ends red on an
// unformatted file. One that reads as red is enough. With none, a command the
// check does not read is said as not checked, never held; only where each
// command is known to end green is it a finding.
func (t *tierRun) formatted(tier Tier, m Member, have []command) {
	var unreadOne, greenOne *command
	why, after, unsure := "", "", ""
	for i, c := range have {
		switch e, w, a := formatEnding(c.text, c.pipefail, m.Unformatted.Formatters); {
		case e == endsRed:
			return
		case e == endsUnsure:
			unsure = w
		case e == endsGreen && greenOne == nil:
			greenOne, why, after = &have[i], w, a
		case e != endsGreen && unreadOne == nil:
			unreadOne = &have[i]
		}
	}
	notChecked := func(said string) {
		t.res.NotChecked = append(t.res.NotChecked, NotChecked{Tool: TaskTool, Partial: true,
			Why: "the " + m.ID + " member of " + tier.Name + " " + said})
	}
	switch {
	case unsure != "":
		notChecked("is not held: " + unsure)
		return
	case unreadOne != nil:
		read := t.said(unreadOne.text)
		if read == "" {
			read = "a command that is not shown"
		}
		notChecked("was not read as ending red on an unformatted file; read: " + read)
		return
	}
	if after != "" {
		why = "what stands after || passes over it"
		if part := t.said("|| " + after); part != "" && t.said(greenOne.text) != "" {
			why = part + " passes over it"
		}
	}
	t.add(m.Rule, tier.Name+" "+m.ID+" red", greenOne.line, "the "+m.ID+" member of "+tier.Name+" cannot end red on an unformatted file ("+why+
		"): "+m.Unformatted.Fix)
}

// formatText is the reading of one command, statement by statement.
type formatText struct {
	text     string
	known    []Formatter
	pipefail bool
	// held are the variables that hold what a formatter listed.
	held []string
	// why names what ends green, "" where nothing does, and after is the
	// command's own text that passes over it, which is not shown unmasked.
	why, after string
	// unsure says which release the red flag needs.
	unsure string
}

// formatEnding reads a command as go-task runs it, errexit on: a statement that
// ends red settles it where the shell ends on it.
func formatEnding(text string, pipefail bool, known []Formatter) (ending, string, string) {
	text = exeExt.ReplaceAllString(text, "$1")
	f, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(text), "")
	if err != nil || rebinds(f) {
		return endsUnread, "", ""
	}
	r := formatText{text: text, known: known, pipefail: pipefail}
	errexit, unread, green, unsure := true, false, false, false
	for i, s := range f.Stmts {
		switch e := classify(s, pipefail); {
		case e.kind == kindExitZero, e.kind == kindNoexec:
			return endsUnread, "", ""
		case e.kind == kindErrexitOff, e.stops:
			errexit = false
		case e.kind == kindErrexitOn:
			errexit = true
		}
		got, released := r.next(s)
		unread = unread || released
		settles := errexit || i == len(f.Stmts)-1
		switch got {
		case endsRed:
			if settles {
				return endsRed, "", ""
			}
			unread = true
		case endsUnsure:
			if settles {
				unsure = true
			}
			unread = unread || !settles
		case endsUnread:
			unread = true
		case endsGreen:
			green = true
		case noFormatter:
		}
	}
	switch {
	case unsure:
		return endsUnsure, r.unsure, ""
	case green && !unread:
		return endsGreen, r.why, r.after
	}
	return endsUnread, "", ""
}

// next reads one statement, and says whether it speaks of a name that held a
// list, which it then no longer holds.
func (r *formatText) next(s *syntax.Stmt) (ending, bool) {
	was := slices.Clone(r.held)
	got := r.statement(s)
	return got, (got == noFormatter || got == endsUnread) && r.releases(s, was)
}

// rebinds says a command declares a function or sets a trap, either of which
// changes what a later word does.
func rebinds(f *syntax.File) bool {
	found := false
	syntax.Walk(f, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.FuncDecl:
			found = true
		case *syntax.Stmt:
			found = found || firstWord(x) == "trap"
		}
		return !found
	})
	return found
}

// releases drops from held each of the names a statement speaks of, and all of
// them where it runs text the check does not read, and says it dropped one.
func (r *formatText) releases(s *syntax.Stmt, names []string) bool {
	if len(names) == 0 {
		return false
	}
	var gone []string
	syntax.Walk(s, func(n syntax.Node) bool {
		switch x := n.(type) {
		case *syntax.Lit:
			name, _, _ := strings.Cut(x.Value, "=")
			gone = append(gone, name)
		case *syntax.Stmt:
			if w := firstWord(x); w == "eval" || w == "source" || w == "." {
				gone = append(gone, names...)
			}
		}
		return true
	})
	said := false
	r.held = slices.DeleteFunc(r.held, func(h string) bool {
		drop := slices.Contains(names, h) && slices.Contains(gone, h)
		said = said || drop
		return drop
	})
	return said
}

// redirected says a statement sends its output somewhere else.
func redirected(s *syntax.Stmt) bool {
	return slices.ContainsFunc(s.Redirs, func(d *syntax.Redirect) bool {
		input := d.Op == syntax.RdrIn || d.Op == syntax.Hdoc || d.Op == syntax.DashHdoc || d.Op == syntax.WordHdoc
		return !input && (d.N == nil || d.N.Value == "1")
	})
}

// mentions says the source of a node names a formatter.
func (r *formatText) mentions(n syntax.Node) bool {
	s := r.source(n)
	return slices.ContainsFunc(r.known, func(f Formatter) bool { return strings.Contains(s, f.Program) && strings.Contains(s, f.Command) })
}

func (r *formatText) source(n syntax.Node) string {
	return r.text[n.Pos().Offset():n.End().Offset()]
}

// other is a statement that is none of the read forms.
func (r *formatText) other(n syntax.Node) ending {
	if r.mentions(n) {
		return endsUnread
	}
	return noFormatter
}

func (r *formatText) statement(s *syntax.Stmt) ending {
	if s.Negated || s.Background {
		return r.other(s)
	}
	switch c := s.Cmd.(type) {
	case *syntax.CallExpr:
		if redirected(s) && r.lists(c) {
			return endsUnread
		}
		return r.call(c)
	case *syntax.BinaryCmd:
		switch c.Op {
		case syntax.OrStmt:
			return r.or(c)
		case syntax.Pipe, syntax.PipeAll:
			return r.pipe(c)
		case syntax.AndStmt:
		}
	}
	return r.other(s)
}

func (r *formatText) call(c *syntax.CallExpr) ending {
	if len(c.Args) == 0 {
		for _, a := range c.Assigns {
			if a.Name != nil && a.Value != nil && r.printed(a.Value) {
				r.held = append(r.held, a.Name.Value)
				return noFormatter
			}
		}
		return r.other(c)
	}
	if r.testsEmpty(c) {
		return endsRed
	}
	e, why := r.tool(c)
	if e == endsGreen {
		r.why = why
	}
	if e == noFormatter {
		return r.other(c)
	}
	return e
}

// testsEmpty says c is test -z, or [ -z ], of what a formatter listed.
func (r *formatText) testsEmpty(c *syntax.CallExpr) bool {
	a := c.Args
	switch {
	case len(a) == 3 && literal(a[0]) == "test" && literal(a[1]) == "-z":
	case len(a) == 4 && literal(a[0]) == "[" && literal(a[1]) == "-z" && literal(a[3]) == "]":
	default:
		return false
	}
	return r.printed(a[2])
}

// printed says the word is what a formatter listed: the substitution of that
// one command, or a variable that holds it.
func (r *formatText) printed(w *syntax.Word) bool {
	parts := w.Parts
	if len(parts) == 1 {
		if q, ok := parts[0].(*syntax.DblQuoted); ok {
			parts = q.Parts
		}
	}
	if len(parts) != 1 {
		return false
	}
	switch p := parts[0].(type) {
	case *syntax.ParamExp:
		// the plain forms alone: a length, a slice or a replacement is not the list
		return p.Param != nil && slices.Contains(r.held, p.Param.Value) &&
			(r.source(p) == "$"+p.Param.Value || r.source(p) == "${"+p.Param.Value+"}")
	case *syntax.CmdSubst:
		if len(p.Stmts) != 1 || p.Stmts[0].Negated || redirected(p.Stmts[0]) {
			return false
		}
		c, ok := p.Stmts[0].Cmd.(*syntax.CallExpr)
		return ok && r.lists(c)
	}
	return false
}

// lists says a call prints the unformatted files and nothing else.
func (r *formatText) lists(c *syntax.CallExpr) bool {
	return slices.ContainsFunc(r.known, func(f Formatter) bool {
		args, ok := r.argsOf(c, f.Program)
		return ok && f.Lists != "" && flagged(args, f.Lists) && !f.doubtful(args) &&
			!slices.ContainsFunc(f.Writes, func(w string) bool { return flagged(args, w) })
	})
}

// doubtful says the arguments are ones the check does not read: a call for
// help, a flag it knows written with a value, or no path where one is needed.
func (f Formatter) doubtful(args []string) bool {
	known := slices.Concat(f.Diffs, f.Writes, []string{f.Lists})
	path := false
	for _, a := range args {
		if a == f.Command {
			continue
		}
		if !strings.HasPrefix(a, "-") {
			path = true
			continue
		}
		name, _, valued := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if name == "h" || name == "help" || valued && slices.Contains(known, name) {
			return true
		}
	}
	return f.NeedsPath && !path
}

// argsOf is the arguments of a call of the program, written by its name, by a
// path to it, or through go run or go tool.
func (r *formatText) argsOf(c *syntax.CallExpr, program string) ([]string, bool) {
	var w []string
	for _, a := range c.Args {
		w = append(w, strings.Trim(r.source(a), `"'`))
	}
	if len(w) > 2 && path.Base(w[0]) == "go" && (w[1] == "run" || w[1] == "tool") {
		w = w[2:]
		for len(w) > 1 && strings.HasPrefix(w[0], "-") {
			w = w[1:]
		}
	}
	if len(w) == 0 || path.Base(w[0]) != program {
		return nil, false
	}
	return w[1:], true
}

// flagged says a Go flag is among the arguments, with one dash or two.
func flagged(args []string, name string) bool {
	return slices.Contains(args, "-"+name) || slices.Contains(args, "--"+name)
}

// templated says an argument is not known until the run.
func templated(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return strings.Contains(a, "{{") || strings.Contains(a, "$") })
}

// tool reads a call of a formatter by its flags.
func (r *formatText) tool(c *syntax.CallExpr) (ending, string) {
	for _, f := range r.known {
		args, ok := r.argsOf(c, f.Program)
		if ok && (f.Command == "" || slices.Contains(args, f.Command)) {
			e, why := f.ending(args)
			if e == endsUnsure {
				r.unsure = why
			}
			return e, why
		}
	}
	return noFormatter, ""
}

// ending is what a call of f with args does on an unformatted file.
func (f Formatter) ending(args []string) (ending, string) {
	has := func(name string) bool { return flagged(args, name) }
	name := strings.TrimSpace(f.Program + " " + f.Command)
	diff := slices.IndexFunc(f.Diffs, has)
	switch {
	case f.doubtful(args):
		return endsUnread, ""
	case slices.ContainsFunc(f.Writes, has):
		return endsGreen, name + " rewrites the files with that flag and ends green"
	case diff >= 0 && f.Since != "":
		return endsUnsure, name + " -" + f.Diffs[diff] + " ends red only from " + f.Since + " on, and this check cannot see the version"
	case diff >= 0:
		return endsRed, ""
	case f.Lists != "" && has(f.Lists):
		return endsGreen, name + " -" + f.Lists + " lists the files and ends green"
	case templated(args):
		return endsUnread, ""
	}
	return endsGreen, name + " ends green without a flag that prints the difference"
}

// or reads X || Y: a Y that ends red leaves X's ending, and one that cannot
// fail passes over it.
func (r *formatText) or(c *syntax.BinaryCmd) ending {
	x := r.statement(c.X)
	if x == noFormatter {
		return max(x, r.other(c.Y))
	}
	if endsNonZero(c.Y) {
		return x
	}
	w := firstWord(c.Y)
	if (x == endsRed || x == endsGreen || x == endsUnsure) && (cannotFailWord(w) || classify(c.Y, r.pipefail).kind == kindExitZero) {
		r.after = strings.Join(strings.Fields(r.source(c.Y)), " ")
		return endsGreen
	}
	return endsUnread
}

// endsNonZero says the statement ends the shell red, or ends red itself: exit
// with a number other than 0, false, or a block whose last statement does and
// in which no earlier one can leave it.
func endsNonZero(s *syntax.Stmt) bool {
	if b, ok := s.Cmd.(*syntax.Block); ok {
		last := len(b.Stmts) - 1
		return last >= 0 && endsNonZero(b.Stmts[last]) && !slices.ContainsFunc(b.Stmts[:last], canLeave)
	}
	return firstWord(s) == "false" || classify(s, false).exitNonZero
}

// canLeave says a statement can leave the block it stands in.
func canLeave(s *syntax.Stmt) bool {
	found := false
	syntax.Walk(s, func(n syntax.Node) bool {
		if x, ok := n.(*syntax.Stmt); ok {
			switch firstWord(x) {
			case "exit", "exec", "return", "break", "continue":
				found = true
			}
		}
		return !found
	})
	return found
}

// writesFile says the end of a pipe puts what it reads into a file.
func (r *formatText) writesFile(s *syntax.Stmt) bool {
	c, ok := s.Cmd.(*syntax.CallExpr)
	return redirected(s) || ok && firstWord(s) == "tee" &&
		slices.ContainsFunc(c.Args[1:], func(a *syntax.Word) bool { return !strings.HasPrefix(r.source(a), "-") })
}

// pipe reads a pipeline that runs a formatter: what ends it decides.
func (r *formatText) pipe(c *syntax.BinaryCmd) ending {
	last := firstWord(c.Y)
	x := r.statement(c.X)
	switch {
	case x == noFormatter:
		return r.other(c.Y)
	case (x == endsRed || x == endsUnsure) && r.pipefail:
		return x
	case (last == "cat" || last == "tee") && r.writesFile(c.Y):
		return endsUnread
	case last == "cat" || last == "tee" || cannotFailWord(last):
		r.why = "a pipe to " + last + " ends green"
		return endsGreen
	}
	return endsUnread
}
