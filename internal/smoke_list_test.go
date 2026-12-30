package internal

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// smokeLines are the lines of internal/journeys/smoke.txt that name a command and its test, as
// the Taskfile's own loop reads them: two fields, the first beginning with a letter.
func smokeLines(text string) (pairs [][2]string, bad []string) {
	for i, l := range strings.Split(text, "\n") {
		f := strings.Fields(l)
		if len(f) == 0 || !regexp.MustCompile(`^[a-z]`).MatchString(f[0]) {
			continue
		}
		if len(f) != 2 {
			bad = append(bad, fmt.Sprintf("smoke.txt line %d is not a command and one test: %q", i+1, l))
			continue
		}
		pairs = append(pairs, [2]string{f[0], f[1]})
	}
	return pairs, bad
}

// treeCommands are the commands of docs/commands.md's table, the first word of
// each row's first cell. It reads up to the first "## " heading, after an
// "In the tree" heading if the document has one.
func treeCommands(doc string) []string {
	rest := doc
	if _, after, ok := strings.Cut(doc, "## In the tree\n"); ok {
		rest = after
	}
	var out []string
	for l := range strings.SplitSeq(rest, "\n") {
		if strings.HasPrefix(l, "## ") {
			break
		}
		cell, _, _ := strings.Cut(strings.TrimPrefix(l, "|"), "|")
		if f := strings.Fields(cell); strings.HasPrefix(l, "| ") && len(f) > 0 && f[0] != "Command" && !strings.HasPrefix(f[0], "-") {
			out = append(out, f[0])
		}
	}
	return out
}

// smokeProblems holds the smoke list to the commands in the tree and to the journey tests: a
// command with no line, a line with no command, a test that is not defined, a command twice, and an
// empty list (class 5: a gate list not updated). A test that approves a plugin is red too: the
// approval guard fails it on any machine that is no CI runner.
func smokeProblems(smoke, commands string, journeys map[string]string) []string {
	pairs, out := smokeLines(smoke)
	cmds := treeCommands(commands)
	if len(pairs) == 0 {
		out = append(out, "smoke.txt names no command and test")
	}
	if len(cmds) == 0 {
		out = append(out, "docs/commands.md lists no command in the tree")
	}
	var all strings.Builder
	for _, src := range journeys {
		all.WriteString(src)
	}
	approving, err := approvingTests(journeys)
	if err != nil {
		out = append(out, "the journey tests do not parse: "+err.Error())
	}
	seen := map[string]bool{}
	for _, p := range pairs {
		if seen[p[0]] {
			out = append(out, "smoke.txt names "+p[0]+" twice")
		}
		seen[p[0]] = true
		if !slices.Contains(cmds, p[0]) {
			out = append(out, "smoke.txt names "+p[0]+", which is not a command in the tree")
		}
		if !strings.Contains(all.String(), "func "+p[1]+"(") {
			out = append(out, "smoke.txt names "+p[1]+" for "+p[0]+", and no test of internal/journeys defines it")
		}
		if approving[p[1]] {
			out = append(out, "smoke.txt names "+p[1]+" for "+p[0]+", which approves a plugin and so runs on a CI runner alone")
		}
	}
	for _, c := range cmds {
		if !seen[c] {
			out = append(out, "the command "+c+" is in the tree and has no line in smoke.txt: add `"+c+" <the test that runs it>`")
		}
	}
	return out
}

// approvalGuard is the function of the journeys that holds the words to refuse the line: it approves
// nothing, and every test that starts a command names it.
const approvalGuard = "onRunnerAlone"

// approvingTests names the functions of sources, by file name, that approve a plugin: one whose
// own text holds the words plugin, approve and --apply in its strings, and one that names such a
// function or a package value holding them. It reads and runs nothing, so it errs towards red: the
// words need not stand on one line, and a local name that is also an approving function's counts.
// It cannot follow a word built at run time (a flag joined from parts, a line read from a
// command's output or from a script under testdata) or an approval made by another package.
func approvingTests(sources map[string]string) (map[string]bool, error) {
	approves, names := map[string]bool{}, map[string][]string{}
	read := func(name string, n ast.Node) {
		var words []string
		ast.Inspect(n, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.BasicLit:
				if text, err := strconv.Unquote(n.Value); err == nil && n.Kind == token.STRING {
					words = append(words, strings.Fields(text)...)
				}
			case *ast.Ident:
				names[name] = append(names[name], n.Name)
			}
			return true
		})
		applies := slices.ContainsFunc(words, func(w string) bool { return w == "--apply" || strings.HasPrefix(w, "--apply=") })
		if name != approvalGuard && applies && slices.Contains(words, "plugin") && slices.Contains(words, "approve") {
			approves[name] = true
		}
	}
	for file, src := range sources {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, src, 0)
		if err != nil {
			return nil, err
		}
		for _, decl := range parsed.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Body != nil {
					read(d.Name.Name, d.Body)
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if v, ok := spec.(*ast.ValueSpec); ok {
						for _, id := range v.Names {
							read(id.Name, v)
						}
					}
				}
			}
		}
	}
	for grew := true; grew; {
		grew = false
		for name, used := range names {
			if !approves[name] && slices.ContainsFunc(used, func(u string) bool { return approves[u] }) {
				approves[name], grew = true, true
			}
		}
	}
	return approves, nil
}

// journeySources is every test file of internal/journeys, by its name.
func journeySources(tb testing.TB) map[string]string {
	tb.Helper()
	files, err := filepath.Glob(filepath.Join(root, "internal", "journeys", "*_test.go"))
	if err != nil {
		tb.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			tb.Fatal(err)
		}
		out[filepath.Base(f)] = string(data)
	}
	return out
}

// TestTheSmokeListHoldsTheCommandsOfTheTree: smoke.txt names each command in the tree once and a
// journey test that exists, so a command added without its line, or a test renamed, is red at
// push, in the gate-lists member, and not at landing. The plants are a command with no line, a line
// with no command, a test not defined, a command twice, an empty list, and a test that approves a
// plugin itself, through a helper or through a package value; the control is the list that agrees,
// beside a test that only shows the approval.
func TestTheSmokeListHoldsTheCommandsOfTheTree(t *testing.T) {
	t.Parallel()
	data := func(name string) string {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for _, p := range smokeProblems(data("internal/journeys/smoke.txt"), data("docs/commands.md"), journeySources(t)) {
		t.Error(p)
	}

	const doc = "## In the tree\n\n| Command | Context |\n|---|---|\n| validate | R |\n| rule (new, edit) | R |\n\n## Next\n"
	tests := map[string]string{"a_test.go": `package journeys
func TestV(t *testing.T) { run(t, "plugin", "approve", "a") }
func TestR(t *testing.T) { run(t, "init", "--apply") }
func TestDirect(t *testing.T) { run(t, "plugin", "approve", "a", "--apply") }
func TestHelped(t *testing.T) { serve(t) }
func serve(t *testing.T) { install(t) }
func install(t *testing.T) { do := begin(t); do("plugin", "approve", "a", "--digest", "d", "--apply") }
var lines = []string{"plugin approve a --apply=true"}
func TestValued(t *testing.T) { each(t, lines) }
`}
	if got := smokeProblems("# c\nvalidate TestV\nrule TestR\n", doc, tests); len(got) != 0 {
		t.Fatalf("the agreeing control gave %v", got)
	}
	for want, smoke := range map[string]string{
		"the command rule is in the tree and has no line": "validate TestV\n",
		"names gone, which is not a command":              "validate TestV\nrule TestR\ngone TestV\n",
		"no test of internal/journeys defines it":         "validate TestV\nrule TestMissing\n",
		"names validate twice":                            "validate TestV\nvalidate TestV\nrule TestR\n",
		"names no command and test":                       "# nothing\n",
		"TestDirect for rule, which approves a plugin":    "validate TestV\nrule TestDirect\n",
		"TestHelped for rule, which approves a plugin":    "validate TestV\nrule TestHelped\n",
		"TestValued for rule, which approves a plugin":    "validate TestV\nrule TestValued\n",
	} {
		if got := strings.Join(smokeProblems(smoke, doc, tests), "\n"); !strings.Contains(got, want) {
			t.Errorf("the plant %q gave %q, want %q", smoke, got, want)
		}
	}
}
