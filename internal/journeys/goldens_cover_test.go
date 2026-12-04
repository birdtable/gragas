package journeys

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// knownGaps is each built command and flag that no golden runs today, by
// the name gaps gives it: a command as its path, a flag as the path and the
// flag, a global flag alone. The list only shrinks: a gap closes when someone
// touches that command and adds its golden, and the entry goes in the same
// commit. A new command or flag with no golden is red by name, and so is an
// entry here that a golden now runs.
func knownGaps() []string {
	return []string{
		"--accessible",
		"--config",
		"--no-color",
		"--plain",
		"bind --option",
		"bind --remedy",
		"cache clear --apply",
		"check --sarif",
		"conflicts --sarif",
		"contract --sarif",
		"contract fixture",
		"contract fixture --apply",
		"contract fixture --out",
		"decision new --cite-binding",
		"decision new --cite-rule",
		"decision supersede --apply",
		"fetch",
		"fetch --apply",
		"fix --decision",
		"guard staged --merge-hook",
		"history --at",
		"history --entity",
		"history restart --decision",
		"import --config",
		"import --guide-attribution",
		"import --target",
		"import --tool",
		"init --docs-url",
		"init --import",
		"init --language",
		"init --layer",
		"init --licence",
		"init --parent",
		"init --parent-hash",
		"init --parent-version",
		"init --part",
		"init --presets-licence",
		"init --rulebook-kind",
		"init --version",
		"plugin contract",
		"plugin record --case",
		"plugin record --config",
		"plugin upgrade",
		"plugin upgrade --apply",
		"prove --rerun",
		"rebind --option",
		"rebind --remedy",
		"rebind --to-target",
		"rebind --to-tool",
		"rebind --value",
		"rule confirm --apply",
		"rule demote",
		"rule demote --apply",
		"rule demote --reason",
		"rule edit --apply",
		"rule edit --cite",
		"rule edit --conflicts",
		"rule edit --covers",
		"rule edit --depends",
		"rule edit --relates",
		"rule edit --review-by",
		"rule edit --rule-owner",
		"rule edit --scope-kind",
		"rule edit --scope-part",
		"rule edit --scope-path",
		"rule edit --zero-by",
		"rule exclude",
		"rule exclude --apply",
		"rule exclude --decision",
		"rule exclude --decision-slug",
		"rule exclude --decision-text",
		"rule exclude --decision-title",
		"rule include",
		"rule include --apply",
		"rule include --decision",
		"rule include --decision-slug",
		"rule include --decision-text",
		"rule include --decision-title",
		"rule new --cite",
		"rule new --definition",
		"rule new --review-by",
		"rule new --rule-owner",
		"rule new --scope-kind",
		"rule new --scope-part",
		"rule new --scope-path",
		"rule new --source",
		"rule promote --decision-slug",
		"rule renumber",
		"rule renumber --apply",
		"rule renumber --decision",
		"rule renumber --decision-slug",
		"rule renumber --decision-text",
		"rule renumber --decision-title",
		"rule replace --apply",
		"rule replace --decision",
		"rule replace --decision-slug",
		"rule replace --definition",
		"rule replace --review-by",
		"rule replace --rule-owner",
		"rule restore --apply",
		"rule restore --decision",
		"rule restore --decision-slug",
		"rule retire --apply",
		"rule retire --decision",
		"rule retire --decision-slug",
		"rule retire --successor",
		"source edit --apply",
		"source edit --title",
		"source remove",
		"source remove --apply",
		"term edit --apply",
		"term retire --apply",
		"term retire --decision",
		"term retire --decision-slug",
		"validate --sarif",
	}
}

// surface is the built commands and flags docs/command-tree.json lists.
type surface struct {
	// commands is each built command's path without "gragas", in its words.
	commands [][]string
	// flags is each command's flags, by the command's path joined by spaces.
	flags map[string][]string
	// global is the flags every command takes; valued the global ones that
	// take a value, so the word after one is no command's.
	global []string
	valued map[string]bool
}

// readSurface reads a command tree. A tree with no built command is an
// error: a gap list over nothing would pass.
func readSurface(path string) (surface, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return surface{}, fmt.Errorf("read %s: %w", path, err)
	}
	type flag struct{ Name, Type string }
	var doc struct {
		GlobalFlags []flag `json:"global_flags"`
		Commands    []struct {
			Path  string `json:"path"`
			State string `json:"state"`
			Flags []flag `json:"flags"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return surface{}, fmt.Errorf("parse %s: %w", path, err)
	}
	s := surface{flags: map[string][]string{}, valued: map[string]bool{}}
	for _, g := range doc.GlobalFlags {
		s.global = append(s.global, "--"+g.Name)
		if g.Type != "bool" {
			s.valued["--"+g.Name] = true
		}
	}
	for _, c := range doc.Commands {
		if c.State != "built" {
			continue
		}
		words := strings.Fields(strings.TrimPrefix(c.Path, "gragas"))
		s.commands = append(s.commands, words)
		key := strings.Join(words, " ")
		for _, f := range c.Flags {
			s.flags[key] = append(s.flags[key], "--"+f.Name)
		}
	}
	if len(s.commands) == 0 {
		return surface{}, errors.New(path + " lists no built command")
	}
	return s, nil
}

// commandLines is the words after gragas on each "$ " line of every golden
// in dir: a variable set before gragas is not one of them.
func commandLines(dir string) ([][]string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.golden"))
	if err != nil {
		return nil, fmt.Errorf("glob goldens in %s: %w", dir, err)
	}
	var out [][]string
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			rest, ok := strings.CutPrefix(line, "$ ")
			if !ok {
				continue
			}
			words := strings.Fields(rest)
			if i := slices.Index(words, "gragas"); i >= 0 {
				out = append(out, words[i+1:])
			}
		}
	}
	return out, nil
}

// gaps is each built command no line runs, each command flag no line of that
// command runs, and each global flag no line runs. A line runs the deepest
// command whose words its words begin with, global flags and their values
// set aside; a line runs a command too when it runs one below it.
func gaps(s surface, lines [][]string) []string {
	ran := map[string]bool{}     // a command some line runs, or runs one below
	flagged := map[string]bool{} // "path --flag" a line of that command passes
	for _, line := range lines {
		var words, passed []string
		for i := 0; i < len(line); i++ {
			w := line[i]
			if strings.HasPrefix(w, "-") {
				name, _, _ := strings.Cut(w, "=")
				passed = append(passed, name)
				if s.valued[w] {
					i++
				}
				continue
			}
			words = append(words, w)
		}
		deepest := ""
		for _, c := range s.commands {
			if len(c) <= len(words) && slices.Equal(words[:len(c)], c) {
				ran[strings.Join(c, " ")] = true
				if k := strings.Join(c, " "); len(k) > len(deepest) {
					deepest = k
				}
			}
		}
		for _, f := range passed {
			flagged[deepest+" "+f] = true
			flagged[" "+f] = true
		}
	}
	var out []string
	for _, c := range s.commands {
		k := strings.Join(c, " ")
		if !ran[k] {
			out = append(out, k)
		}
		for _, f := range s.flags[k] {
			if !flagged[k+" "+f] {
				out = append(out, k+" "+f)
			}
		}
	}
	for _, f := range s.global {
		if !flagged[" "+f] {
			out = append(out, f)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// gapMisses is each gap with no entry in known, and each entry that is no gap.
func gapMisses(got, known []string) []string {
	var out []string
	for _, g := range got {
		if !slices.Contains(known, g) {
			out = append(out, "no golden runs "+g+": add one, the gap list only shrinks")
		}
	}
	for _, g := range known {
		if !slices.Contains(got, g) {
			out = append(out, "a golden now runs "+g+": take it off knownGaps")
		}
	}
	return out
}

// TestEveryCommandAndFlagHasAGolden: every built command of
// docs/command-tree.json, and every flag it takes, is on the command line of
// a golden, or is a gap knownGaps names. Planted: a registered command with no
// golden is named, and a tree with no command is refused, so an empty table
// cannot pass. Risk: a command or flag added with nothing that shows what a
// person reads from it.
func TestEveryCommandAndFlagHasAGolden(t *testing.T) {
	t.Parallel()
	root := moduleRoot()
	s, err := readSurface(filepath.Join(root, "docs", "command-tree.json"))
	if err != nil {
		t.Fatal(err)
	}
	lines, err := commandLines(filepath.Join(root, "internal", "journeys", "testdata"))
	if err != nil || len(lines) == 0 {
		t.Fatalf("%d golden command lines (%v): the walk below checks nothing", len(lines), err)
	}
	got := gaps(s, lines)
	for _, miss := range gapMisses(got, knownGaps()) {
		t.Error(miss)
	}

	t.Run("a gap dropped from the list is named", func(t *testing.T) {
		if m := gapMisses(got, slices.DeleteFunc(knownGaps(), func(g string) bool { return g == "--no-color" })); len(m) == 0 {
			t.Error("a gap taken off knownGaps with no golden was not named")
		}
	})
	t.Run("a gap a golden runs is named", func(t *testing.T) {
		if m := gapMisses(slices.DeleteFunc(slices.Clone(got), func(g string) bool { return g == "--no-color" }), knownGaps()); len(m) == 0 {
			t.Error("a listed gap that a golden now runs was not named")
		}
	})

	t.Run("a registered command with no golden is named", func(t *testing.T) {
		planted := s
		planted.commands = append(slices.Clone(s.commands), []string{"zz", "planted"})
		if g := gaps(planted, lines); !slices.Contains(g, "zz planted") {
			t.Errorf("the planted command is not a gap: %q", g)
		}
	})
	t.Run("a tree with no command is refused", func(t *testing.T) {
		empty := filepath.Join(t.TempDir(), "command-tree.json")
		filestest.WriteFile(t, empty, []byte(`{"commands": []}`))
		if _, err := readSurface(empty); err == nil {
			t.Error("a tree with no command was read as one with no gap")
		}
	})
}
