package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/model"
)

var (
	typedCount  = regexp.MustCompile(`(?i)\b([0-9]+|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve) [a-z]+s\b`)
	codeText    = regexp.MustCompile("(?s)```[a-z]*\n(.*?)```|`([^`\n]+)`")
	quotedWords = regexp.MustCompile(`"[^"]*"|'[^']*'`)
)

// handbookFaults are what a chapter says that nothing holds it to: a count
// somebody typed, and a line that runs gragas with a command it does not have,
// or with a flag its command does not have.
func handbookFaults(text string, tree commandTree) []string {
	var out []string
	for _, m := range typedCount.FindAllString(text, -1) {
		out = append(out, fmt.Sprintf("%q is a typed count: count it from data", m))
	}
	for _, r := range gragasRuns(text, tree.commands) {
		if !slices.Contains(tree.commands, r.command) {
			out = append(out, fmt.Sprintf("line %d: %q is no command of the registry", r.line, r.command))
			continue
		}
		for _, flag := range r.flags {
			if !slices.Contains(tree.root, flag) && !slices.Contains(tree.flags[r.command], flag) {
				out = append(out, fmt.Sprintf("line %d: %q has no flag --%s", r.line, r.command, flag))
			}
		}
	}
	return out
}

// gragasRun is a line in the code of a chapter that runs gragas.
type gragasRun struct {
	line    int
	command string
	flags   []string
}

// gragasRuns is every line in the code of text that runs gragas, alone or in a
// pipe, with the lines it goes on in after a \ joined to it.
func gragasRuns(text string, commands []string) []gragasRun {
	var out []gragasRun
	for _, m := range codeText.FindAllStringSubmatchIndex(text, -1) {
		from, to := m[2], m[3]
		if from < 0 {
			from, to = m[4], m[5]
		}
		at := 1 + strings.Count(text[:from], "\n")
		lines := strings.Split(text[from:to], "\n")
		for i := 0; i < len(lines); i++ {
			first, line := at+i, strings.TrimSpace(lines[i])
			for strings.HasSuffix(line, "\\") && i+1 < len(lines) {
				i++
				line = strings.TrimSpace(strings.TrimSuffix(line, "\\")) + " " + strings.TrimSpace(lines[i])
			}
			for part := range strings.SplitSeq(quotedWords.ReplaceAllString(line, "X"), " | ") {
				// Two blanks set the words about a command apart from it.
				part, _, _ = strings.Cut(strings.TrimSpace(part), "  ")
				if r, ok := gragasLine(strings.Fields(part), commands); ok {
					r.line = first
					out = append(out, r)
				}
			}
		}
	}
	return out
}

func gragasLine(words, commands []string) (gragasRun, bool) {
	if len(words) < 2 || words[0] != "gragas" || strings.HasPrefix(words[1], "-") {
		return gragasRun{}, false
	}
	r := gragasRun{command: "gragas " + words[1]}
	// a family takes a verb, and any other command takes values
	family := slices.ContainsFunc(commands, func(c string) bool { return strings.HasPrefix(c, r.command+" ") })
	if family && len(words) > 2 && !slices.ContainsFunc([]string{"<", "-"}, func(p string) bool { return strings.HasPrefix(words[2], p) }) {
		r.command += " " + words[2]
	}
	for _, w := range words[2:] {
		if flag, ok := strings.CutPrefix(strings.TrimLeft(w, "["), "--"); ok {
			flag, _, _ = strings.Cut(strings.TrimRight(flag, "]"), "=")
			r.flags = append(r.flags, flag)
		}
	}
	return r, true
}

// commandsRun is the command of each line in the code of text that runs gragas.
func commandsRun(text string, commands []string) []string {
	var out []string
	for _, r := range gragasRuns(text, commands) {
		out = append(out, r.command)
	}
	return out
}

// commandTree is what docs/command-tree.json says of the commands built: their
// paths, the flags of each, and the flags every command has.
type commandTree struct {
	commands []string
	flags    map[string][]string
	root     []string
}

func builtTree(t *testing.T) commandTree {
	t.Helper()
	type flag struct{ Name string }
	var tree struct {
		Global   []flag `json:"global_flags"`
		Commands []struct {
			Path, State string
			Flags       []flag
		}
	}
	data, err := os.ReadFile("../../docs/command-tree.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &tree); err != nil {
		t.Fatal(err)
	}
	// The listing names no --help: every command takes it.
	out := commandTree{flags: map[string][]string{}, root: []string{"help"}}
	for _, f := range tree.Global {
		out.root = append(out.root, f.Name)
	}
	for _, c := range tree.Commands {
		if c.State != "built" {
			continue
		}
		out.commands = append(out.commands, c.Path)
		for _, f := range c.Flags {
			out.flags[c.Path] = append(out.flags[c.Path], f.Name)
		}
	}
	return out
}

func builtCommands(t *testing.T) []string {
	t.Helper()
	return builtTree(t).commands
}

// TestTheHandbookTypesNoCountAndNamesNoStrangeCommand: a chapter's counts are
// filled from data, every command it runs is in the registry, and every flag it
// gives one is the command's.
func TestTheHandbookTypesNoCountAndNamesNoStrangeCommand(t *testing.T) {
	t.Parallel()
	tree := builtTree(t)
	files, err := assets.New().List("handbook")
	if err != nil || len(files) == 0 {
		t.Fatalf("the chapters: %v %v", files, err)
	}
	for _, f := range files {
		data, err := assets.New().Read(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, fault := range handbookFaults(string(data), tree) {
			t.Errorf("%s: %s", f, fault)
		}
	}
	for _, planted := range []string{"There are eight words.", "Run `gragas frobnicate`.", "```text\ngragas plugin frobnicate\n```\n"} {
		if len(handbookFaults(planted, tree)) == 0 {
			t.Errorf("nothing is said of %q", planted)
		}
	}
	const waive = "gragas waive <rule-id> --reason \"old\" \\\n  --waiver-kind planned-fix --apply"
	want := []string{`line 2: "gragas waive" has no flag --waiver-kind`}
	if got := handbookFaults("```text\n"+waive+"\n```\n", tree); !slices.Equal(got, want) {
		t.Errorf("a flag on a line that goes on: %q, want %q", got, want)
	}
	for _, fine := range []string{"`git diff --cached`", "`gragas rule --help`", "`gragas waive x --reason \"not --a flag\" --json`", "`gragas preset --check    as --no-such does`"} {
		if got := handbookFaults(fine, tree); len(got) != 0 {
			t.Errorf("%q: %q", fine, got)
		}
	}
}

// TestTheHandbooksTablesAreTheClosedSets: the words with their exit codes and
// the standings a chapter lists are the program's own, all of them.
func TestTheHandbooksTablesAreTheClosedSets(t *testing.T) {
	t.Parallel()
	rows := func(chapter, row string) []string {
		data, err := assets.New().Read("handbook/" + chapter + ".md")
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range regexp.MustCompile(row).FindAllStringSubmatch(string(data), -1) {
			out = append(out, strings.Join(m[1:], " "))
		}
		return out
	}
	var words, standings []string
	for _, w := range model.Words() {
		code, _ := exit.Code(w)
		words = append(words, fmt.Sprintf("%s %d", w, code))
	}
	for _, s := range model.Standings() {
		standings = append(standings, string(s))
	}
	if got := rows("closing-words-and-exit-codes", `(?m)^\| ([a-z ]+) \| ([0-9]) \|`); !slices.Equal(got, words) {
		t.Errorf("the closing words: %q, want %q", got, words)
	}
	got := rows("standings", `(?m)^\| ([a-z]+) \| \S \|`)
	if len(got) < len(standings) || !slices.Equal(got[:len(standings)], standings) {
		t.Errorf("the standings: %q, want %q first", got, standings)
	}
}

var (
	frontMatter = regexp.MustCompile(`(?s)\A---\n.*?\n---\n`)
	codeSpans   = regexp.MustCompile("(?ms)^[ \t]*```.*?^[ \t]*```[ \t]*$|`[^`\n]+`")
	mdxSyntax   = regexp.MustCompile(`(?m)[<{]|^(import|export) `)
)

// mdxFaults are what a chapter holds outside code that a host reading MDX
// would run when it builds, or fail on: the export writes a chapter as it is.
func mdxFaults(source string) []string {
	text := frontMatter.ReplaceAllString(source, "")
	text = strings.NewReplacer("{{closing-words}}", "1", "{{standings}}", "1", "{{inline-data-limit}}", "1", "{{trial-days}}", "1").Replace(text)
	return mdxSyntax.FindAllString(codeSpans.ReplaceAllString(text, ""), -1)
}

func TestNoHandbookChapterHoldsMDXSyntax(t *testing.T) {
	t.Parallel()
	files, err := assets.New().List("handbook")
	if err != nil || len(files) == 0 {
		t.Fatalf("the chapters: %v %v", files, err)
	}
	for _, f := range files {
		data, err := assets.New().Read(f)
		if err != nil {
			t.Fatal(err)
		}
		if got := mdxFaults(string(data)); len(got) != 0 {
			t.Errorf("%s holds %q outside code", f, got)
		}
	}
	for _, planted := range []string{"A <Widget/> here.", "Say {process.env.HOME}.", "import x from \"y\"", "export const a = 1", "A `span` then {x}."} {
		if len(mdxFaults(planted)) == 0 {
			t.Errorf("nothing is said of %q", planted)
		}
	}
	if got := mdxFaults("`<id>` and\n\n```text\nimport {a} <b>\n```\n"); len(got) != 0 {
		t.Errorf("code is taken for MDX: %q", got)
	}
}

// TestEveryCommandIsInAHandbookChapter: each command built is run in the code
// of at least one chapter.
// Risk: a command a person can only learn of from a website.
func TestEveryCommandIsInAHandbookChapter(t *testing.T) {
	t.Parallel()
	commands := builtCommands(t)
	files, err := assets.New().List("handbook")
	if err != nil || len(files) == 0 {
		t.Fatalf("the chapters: %v %v", files, err)
	}
	var named []string
	for _, f := range files {
		data, err := assets.New().Read(f)
		if err != nil {
			t.Fatal(err)
		}
		named = append(named, commandsRun(string(data), commands)...)
	}
	for _, c := range commands {
		if !slices.Contains(named, c) {
			t.Errorf("no chapter of the handbook runs %q", c)
		}
	}
}
