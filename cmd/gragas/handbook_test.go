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
	typedCount = regexp.MustCompile(`(?i)\b([0-9]+|two|three|four|five|six|seven|eight|nine|ten|eleven|twelve) [a-z]+s\b`)
	codeText   = regexp.MustCompile("(?s)```text\n(.*?)```|`([^`\n]+)`")
)

// handbookFaults are what a chapter says that nothing holds it to: a count
// somebody typed, and a line that runs gragas with a command it does not have.
func handbookFaults(text string, commands []string) []string {
	var out []string
	for _, m := range typedCount.FindAllString(text, -1) {
		out = append(out, fmt.Sprintf("%q is a typed count: count it from data", m))
	}
	for _, name := range commandsRun(text, commands) {
		if !slices.Contains(commands, name) {
			out = append(out, fmt.Sprintf("%q is no command of the registry", name))
		}
	}
	return out
}

// commandsRun is the command of each line in the code of text that runs gragas.
func commandsRun(text string, commands []string) []string {
	var out []string
	for _, m := range codeText.FindAllStringSubmatch(text, -1) {
		for line := range strings.SplitSeq(m[1]+m[2], "\n") {
			words := strings.Fields(line)
			if len(words) < 2 || words[0] != "gragas" || strings.HasPrefix(words[1], "-") {
				continue
			}
			name := "gragas " + words[1]
			// a family takes a verb, and any other command takes values
			family := slices.ContainsFunc(commands, func(c string) bool { return strings.HasPrefix(c, name+" ") })
			if family && len(words) > 2 && !slices.ContainsFunc([]string{"<", "-"}, func(p string) bool { return strings.HasPrefix(words[2], p) }) {
				name += " " + words[2]
			}
			out = append(out, name)
		}
	}
	return out
}

func builtCommands(t *testing.T) []string {
	t.Helper()
	var tree struct {
		Commands []struct{ Path, State string }
	}
	data, err := os.ReadFile("../../docs/command-tree.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &tree); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range tree.Commands {
		if c.State == "built" {
			out = append(out, c.Path)
		}
	}
	return out
}

// TestTheHandbookTypesNoCountAndNamesNoStrangeCommand: a chapter's counts are
// filled from data, and every command it runs is in the registry.
func TestTheHandbookTypesNoCountAndNamesNoStrangeCommand(t *testing.T) {
	t.Parallel()
	commands := builtCommands(t)
	files, err := assets.New().List("handbook")
	if err != nil || len(files) == 0 {
		t.Fatalf("the chapters: %v %v", files, err)
	}
	for _, f := range files {
		data, err := assets.New().Read(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, fault := range handbookFaults(string(data), commands) {
			t.Errorf("%s: %s", f, fault)
		}
	}
	for _, planted := range []string{"There are eight words.", "Run `gragas frobnicate`.", "```text\ngragas plugin frobnicate\n```\n"} {
		if len(handbookFaults(planted, commands)) == 0 {
			t.Errorf("nothing is said of %q", planted)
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
