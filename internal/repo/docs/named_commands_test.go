package docs

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A command a message tells the reader to run is one the tree has: a string
// of the program that is a command line, one quoted in backticks or put after
// "with", "run" or a colon, and every one the handbook and the shipped assets
// print as code, resolves against docs/commands.md. The same words in a
// sentence ("this gragas reads") are not a command.
var (
	messageTyped = regexp.MustCompile("(?:(?:`|: |\\bwith |\\b[Rr]un )gragas ([a-z][a-z -]*)|^gragas ([a-z-]+(?: [a-z0-9.-]+)?)(?: <[^>]*>)?(?:$|,| $))")
	pageTyped    = regexp.MustCompile("(?m)(?:^[ \\t]*(?:\\$ )?|`)gragas ([a-z][a-z -]*)")
)

// unbuilt is a command called not built.
var unbuilt = regexp.MustCompile(`gragas ([a-z][a-z-]*)(?: [a-z-]+)?(?: \(| is )not built yet`)

// notCommands are the matches that are no command a reader is told to run.
func notCommands() []string {
	return []string{
		"internal/host/git/verbs.go: commit", // the reflog line of a commit
		// the line of an older init, named for a person to take out
		"internal/core/api/project_wiring_removed.go: guard",
		"internal/host/assets/handbook/lines-init-prints.md: guard",
	}
}

// sentenceWords follow the program's name in a sentence about it ("gragas
// reads a project", "run gragas as a service"); no command is one of them.
func sentenceWords() []string {
	return []string{"as", "from", "installs", "makes", "reads", "runs", "starts", "with"}
}

func unknownCommands(name, text string, typed *regexp.Regexp, reg map[string][]string) []string {
	var out []string
	for _, m := range unbuilt.FindAllStringSubmatch(text, -1) {
		if _, held := reg[m[1]]; held {
			out = append(out, name+": gragas "+m[1]+": said to be not built, and the tree has it")
		}
	}
	for _, m := range typed.FindAllStringSubmatch(text, -1) {
		line := strings.Join(m[1:], "")
		line, _, _ = strings.Cut(line, " -")
		words := strings.Fields(line)
		if len(words) == 0 || slices.Contains(notCommands(), name+": "+words[0]) || words[0] == "help" || slices.Contains(sentenceWords(), words[0]) {
			continue
		}
		// A command named alone is held, a group with no verb as its help.
		if _, held := reg[words[0]]; held && len(words) == 1 {
			continue
		}
		if p := commandProblem(reg, line); p != "" {
			out = append(out, name+": gragas "+line+": "+p)
		}
	}
	return out
}

// sourceStrings is every string of the program's Go files under internal/.
func sourceStrings(t *testing.T) map[string][]string {
	t.Helper()
	tree := os.DirFS(root)
	out := map[string][]string{}
	err := fs.WalkDir(tree, "internal", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			// contracttest is test support: its strings reach no reader.
			if d != nil && (d.Name() == "testdata" || d.Name() == "contracttest") {
				return fs.SkipDir
			}
			return err
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := fs.ReadFile(tree, p)
		if err != nil {
			return err
		}
		src, err := parser.ParseFile(token.NewFileSet(), p, b, 0)
		if err != nil {
			return err
		}
		ast.Inspect(src, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil && strings.Contains(s, "gragas ") {
					out[p] = append(out[p], s)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEveryCommandAMessageNamesIsOfTheTree(t *testing.T) {
	t.Parallel()
	w := readDocWorld(t)
	reg := registryVerbs(w.docs["docs/commands.md"])
	var bad []string
	for name, texts := range sourceStrings(t) {
		for _, s := range texts {
			bad = append(bad, unknownCommands(name, s, messageTyped, reg)...)
		}
	}
	for name, text := range w.docs {
		if strings.HasPrefix(name, "docs/handbook/") {
			bad = append(bad, unknownCommands(name, text, pageTyped, reg)...)
		}
	}
	tree := os.DirFS(root)
	for _, dir := range []string{"presets", "internal/host/assets"} {
		err := fs.WalkDir(tree, dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := fs.ReadFile(tree, p)
			bad = append(bad, unknownCommands(p, string(b), pageTyped, reg)...)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(bad)
	for _, line := range bad {
		t.Error(line)
	}
}

func TestTheMessageCommandCheckFiresOnAPlantedBreach(t *testing.T) {
	t.Parallel()
	reg := map[string][]string{"check": nil, "rule": {"new"}}
	for _, s := range []string{"gragas bind", "Write one with `gragas bind`.", "bind a rule with gragas bind", "rebind it: gragas rebind", "run gragas rule drop", "change it with gragas check (not built yet)"} {
		if got := unknownCommands("m", s, messageTyped, reg); len(got) != 1 {
			t.Errorf("%q: said %q, want one problem", s, got)
		}
	}
	for _, s := range []string{"this gragas reads format 1", "gragas check", "see gragas rule"} {
		if got := unknownCommands("m", s, messageTyped, reg); len(got) != 0 {
			t.Errorf("%q: said %q, want none", s, got)
		}
	}
}
