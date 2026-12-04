package internal

// The places a program's arguments are set on an exec.Cmd after it is made,
// held to suppressions.txt. gosec's G204 reads only the arguments handed to
// exec.Command and exec.CommandContext, so arguments appended to a Cmd's Args,
// or set there, reach the program unread by it: the lint is stepped around, not
// met, and no nolint marks the place. Each such place is listed, with its
// reason, as an exec-args line, and the list only shrinks: a new one is red
// until review lists it.

import (
	"go/ast"
	"slices"
	"strings"
	"testing"
)

// execArgsKind is the first word of a listed place.
const execArgsKind = "exec-args"

// execArgs is an "exec-args <file>" line for each place of all where a
// program's arguments are set after its Cmd is made:
//   - an assignment to an Args field, or to one of its elements, in a file
//     that imports os/exec;
//   - in any file, an Args field given an append of itself, as a Cmd that a
//     helper of another file made is given its arguments;
//   - an exec.Cmd literal that names its Args.
//
// A cobra command's Args, set outside any file that imports os/exec and never
// to an append of itself, is not one.
func execArgs(all []source) []string {
	var out []string
	for _, s := range all {
		execName := ""
		for name, p := range imports(s.file) {
			if p == "os/exec" {
				execName = name
			}
		}
		ast.Inspect(s.file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					field := argsField(lhs)
					if field == nil {
						continue
					}
					if execName != "" || (i < len(x.Rhs) && appendsTo(x.Rhs[i], field)) {
						out = append(out, execArgsKind+" "+s.path)
					}
				}
			case *ast.CompositeLit:
				if execName != "" && isExecCmd(x.Type, execName) && slices.ContainsFunc(x.Elts, namesArgs) {
					out = append(out, execArgsKind+" "+s.path)
				}
			}
			return true
		})
	}
	return out
}

// argsField is the X.Args selector that e assigns, itself or through an index
// of it, or nil.
func argsField(e ast.Expr) *ast.SelectorExpr {
	if ix, ok := e.(*ast.IndexExpr); ok {
		e = ix.X
	}
	if sel, ok := e.(*ast.SelectorExpr); ok && sel.Sel.Name == "Args" {
		return sel
	}
	return nil
}

// appendsTo is whether e is append(field, ...), field written the same way.
func appendsTo(e ast.Expr, field *ast.SelectorExpr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) == 0 {
		return false
	}
	if fn, ok := call.Fun.(*ast.Ident); !ok || fn.Name != "append" {
		return false
	}
	return exprText(call.Args[0]) == exprText(field)
}

// exprText is a selector chain as it is written, or "" for any other
// expression.
func exprText(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		if left := exprText(x.X); left != "" {
			return left + "." + x.Sel.Name
		}
	}
	return ""
}

// isExecCmd is whether t is exec.Cmd, with the package under execName.
func isExecCmd(t ast.Expr, execName string) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Cmd" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == execName
}

// namesArgs is whether e is an Args: element of a literal.
func namesArgs(e ast.Expr) bool {
	kv, ok := e.(*ast.KeyValueExpr)
	if !ok {
		return false
	}
	id, ok := kv.Key.(*ast.Ident)
	return ok && id.Name == "Args"
}

// TestAnExecArgsPlaceIsListed plants each kind of place in two files and
// holds that each is found once and is red until listed, that a listed one
// is green, and that a cobra command's Args and a Cmd made whole are not
// found.
func TestAnExecArgsPlaceIsListed(t *testing.T) {
	t.Parallel()
	runs := parse(t, "cmd/gragas-dev", "runs.go", `package main

import (
	"context"
	ex "os/exec"
)

func appended(ctx context.Context, name string, words []string) *ex.Cmd {
	cmd := ex.CommandContext(ctx, "go")
	cmd.Args = append(cmd.Args, words...)
	return cmd
}

func indexed(cmd *ex.Cmd, word string) { cmd.Args[1] = word }

func literal(path string, words []string) *ex.Cmd { return &ex.Cmd{Path: path, Args: words} }

func whole(ctx context.Context) *ex.Cmd { return ex.CommandContext(ctx, "go", "version") }

func pathOnly(path string) ex.Cmd { return ex.Cmd{Path: path} }
`)
	helped := parse(t, "internal/cli/root", "helped_test.go", `package root

import "github.com/spf13/cobra"

func helped(word string) {
	cmd := gitCommand()
	cmd.Args = append(cmd.Args, word)
	c := &cobra.Command{}
	c.Args = cobra.NoArgs
	r := row{}
	r.Covers, r.Args = nil, nil
}
`)
	found := execArgs([]source{runs, helped})
	want := []string{
		"exec-args cmd/gragas-dev/runs.go",
		"exec-args cmd/gragas-dev/runs.go",
		"exec-args cmd/gragas-dev/runs.go",
		"exec-args internal/cli/root/helped_test.go",
	}
	if !slices.Equal(found, want) {
		t.Fatalf("execArgs = %q, want %q: the append, the index and the literal in an exec file, and the append of itself in another file", found, want)
	}
	got := exceptions(found, want[1:], nil)
	if len(got) != 1 || !strings.HasPrefix(got[0], "exec-args cmd/gragas-dev/runs.go: not in suppressions.txt") {
		t.Errorf("one place unlisted: exceptions = %q, want it alone named as not in suppressions.txt", got)
	}
	if got := exceptions(found, want, nil); len(got) != 0 {
		t.Errorf("every place listed: exceptions = %q, want none", got)
	}
	if got := exceptions(found[1:], want, nil); len(got) != 1 || !strings.Contains(got[0], "the tree no longer needs it") {
		t.Errorf("a listed place gone: exceptions = %q, want its line named as no longer needed", got)
	}
}
