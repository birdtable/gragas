package internal

// What a run says leaves through a few functions of the command tree's root,
// which hide the listed names. A write made anywhere else would go round them.
// These tests hold who writes, not that what is written is masked: the tests
// of internal/cli/root hold that.

import (
	"go/ast"
	"maps"
	"slices"
	"strings"
	"testing"
)

// outputSiteRows is each function of internal/cli that may reach the run's
// standard output, standard error or terminal, with what it writes there.
func outputSiteRows() map[string]string {
	const root = "internal/cli/root/"
	return map[string]string{
		root + "answer.go document":       "the --json document, hidden here; a query's --answer-at one, in core/api",
		root + "answer.go encoded":        "a document already encoded, hidden",
		root + "answer.go alone":          "the answer that stands alone, masked",
		root + "commands.go menu":         "the menu of commands, which are the product's words",
		root + "commands.go canAsk":       "asks whether there is a person, writes nothing",
		root + "init.go askFor":           "a question of init",
		root + "join_query.go QueryPaths": "reads a line, writes nothing",
		root + "join_query.go HookPath":   "reads a hook's event, writes nothing",

		"internal/cli/cmd/query/command.go printing": "sets what a hook's answer is measured by, writes nothing",
		root + "output.go end":                       "an ending; endLeadRows names who may hand it blocks",
		root + "output.go say":                       "a line; sayCallerRows names who may hand it one",
		root + "output.go person":                    "which stream a person reads",
		root + "output.go diag":                      "an error or a warning, on standard error",
		root + "plan.go Ask":                         "a plan's question",
		root + "prove.go proveProgress":              "asks the width, writes nothing",
		root + "root.go executeBuilt":                "hands cobra its stream",
		root + "root.go draw":                        "hands the caller cobra's standard error, which errorHandler does not use",
		root + "root.go sayAside":                    "a fault of the run itself, on standard error",
		root + "root.go arrive":                      "the banner",
		root + "rule_store.go asked":                 "a question before a write",
	}
}

// outputSites is each function of internal/cli that names a stream or the
// terminal and has no row, and each row that names none.
func outputSites(all []source, rows map[string]string) []string {
	return cliSites(all, rows, func(std map[string]string, n ast.Node) string {
		if sel, ok := n.(*ast.SelectorExpr); ok && namesOutput(std, sel) {
			return "reaches the run's output by " + sel.Sel.Name + ": say it through the root's own functions, or add a row"
		}
		return ""
	}, "reaches no output")
}

// endLeadRows is each function of internal/cli that hands the root's end lead
// blocks, which end draws as they are, with why it may.
func endLeadRows() map[string]string {
	const root = "internal/cli/root/"
	return map[string]string{
		root + "screen_masked.go reported": "a report, masked",
		root + "plan.go End":               "a plan's blocks, drawn for a change and not masked here",
	}
}

// endLeads is each function of internal/cli that hands end a lead block and has
// no row, and each row that names none.
func endLeads(all []source, rows map[string]string) []string {
	return cliSites(all, rows, func(_ map[string]string, n ast.Node) string {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) < 2 {
			return ""
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "end" {
			return ""
		}
		return "hands end blocks it draws as they are: use reported, or add a row"
	}, "hands end no block")
}

// sayCallerRows is each function of internal/cli that hands say a line, which
// say writes as it is, with why it may.
func sayCallerRows() map[string]string {
	const root = "internal/cli/root/"
	return map[string]string{
		root + "screen_masked.go sayThrough": "masked",
		root + "plan.go Say":                 "a plan's lines, drawn for a change and not masked here",
		root + "rule_store.go ruleStore":     "a plan's lines, drawn for a change and not masked here",
		root + "prove.go proveProgress":      "counts, which are the product's words",
	}
}

// sayCallers is each function of internal/cli that hands say a line and has no
// row, and each row that names none.
func sayCallers(all []source, rows map[string]string) []string {
	return cliSites(all, rows, func(_ map[string]string, n ast.Node) string {
		if sel, ok := n.(*ast.SelectorExpr); ok && sel.Sel.Name == "say" {
			return "hands say a line it writes as it is: use sayReport, or add a row"
		}
		return ""
	}, "hands say no line")
}

// cliSites is what says finds in each function of internal/cli that has no
// row, and each row whose function it says nothing of.
func cliSites(all []source, rows map[string]string, says func(map[string]string, ast.Node) string, idle string) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range all {
		if s.test || !strings.HasPrefix(s.pkg+"/", "internal/cli/") {
			continue
		}
		std := imports(s.file)
		for _, decl := range s.file.Decls {
			name := s.path
			if f, ok := decl.(*ast.FuncDecl); ok {
				name += " " + f.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				if n == nil {
					return true
				}
				why := says(std, n)
				if why == "" {
					return true
				}
				seen[name] = true
				if rows[name] == "" {
					out = append(out, name+" "+why)
				}
				return true
			})
		}
	}
	for _, name := range slices.Sorted(maps.Keys(rows)) {
		if !seen[name] {
			out = append(out, name+" has a row and "+idle)
		}
	}
	return out
}

// namesOutput is whether sel names a stream or the terminal of a run, cobra's
// own writers with them.
func namesOutput(std map[string]string, sel *ast.SelectorExpr) bool {
	if x, ok := sel.X.(*ast.Ident); ok && std[x.Name] != "" {
		// os.Stdout is a stream; port.Terminal is a type's name
		if std[x.Name] == "os" {
			return sel.Sel.Name == "Stdout" || sel.Sel.Name == "Stderr"
		}
		if std[x.Name] != "fmt" {
			return false
		}
		return strings.HasPrefix(sel.Sel.Name, "Print")
	}
	return strings.HasPrefix(sel.Sel.Name, "Print") || slices.Contains([]string{
		"Stdout", "Stderr", "Diagnostics", "Terminal", "person",
		"OutOrStdout", "OutOrStderr", "ErrOrStderr",
	}, sel.Sel.Name)
}

func TestAWriteRoundTheRootFails(t *testing.T) {
	t.Parallel()
	s := parse(t, "internal/cli/cmd/x", "command.go", `package x

import "fmt"

func run(p Process, c Command) {
	fmt.Println("a")
	p.Stdout.Write(nil)
	c.Println("b")
	c.OutOrStdout()
	c.OutOrStderr()
	c.ErrOrStderr()
	c.s.end(ending{}, lead...)
	c.s.say("d")
}
`)
	f := outputSites([]source{s}, map[string]string{"internal/cli/cmd/x/command.go gone": "nothing"})
	for _, by := range []string{"Println", "Stdout", "OutOrStdout", "OutOrStderr", "ErrOrStderr"} {
		fires(t, f, "by "+by+":")
	}
	fires(t, f, "gone has a row and reaches no output")
	f = endLeads([]source{s}, map[string]string{"internal/cli/cmd/x/command.go gone": "nothing"})
	fires(t, f, "command.go run hands end blocks")
	fires(t, f, "gone has a row and hands end no block")
	f = sayCallers([]source{s}, map[string]string{"internal/cli/cmd/x/command.go gone": "nothing"})
	fires(t, f, "command.go run hands say a line")
	fires(t, f, "gone has a row and hands say no line")
}
