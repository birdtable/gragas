package coreapi

import (
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// lineLogin is a made-up address with a login in it, and lineSecret its password.
const (
	lineLogin  = "https://me:zq12pw@host.example/x"
	lineSecret = "zq12pw"
)

// listsQuux is a names list with one name.
func listsQuux(s string) string { return strings.ReplaceAll(s, "quux", "***") }

// TestALineWithALoginIsHeldBackWhole: a line to add that holds a login, in its
// text or its place, is not given, with a names list and with none, and neither
// is a file made of it. What is said in its place is of a login and not of a
// name, also where the line holds both, and the line it takes the place of is held
// back alike. Risk: a password a release's plugin ships is printed into a log, or
// a line with a part of it hidden is pasted and fails.
func TestALineWithALoginIsHeldBackWhole(t *testing.T) {
	t.Parallel()
	line := func(text, file, at string) model.WiringLine {
		return model.WiringLine{Kind: model.WiringRun, Tool: "lint", Text: text, Place: model.WiringPlace{File: file, At: at}}
	}
	changed := line("lint", "a.yml", "/x")
	was := line("lint --from "+lineLogin, "a.yml", "/x")
	changed.Was = &was
	for name, c := range map[string]struct {
		in   model.ProjectWiring
		said func(model.ProjectWiring) string
	}{
		"its text":         {model.ProjectWiring{Lines: []model.WiringLine{line("lint --from "+lineLogin, "a.yml", "/x")}}, func(w model.ProjectWiring) string { return w.Lines[0].Text }},
		"with no scheme":   {model.ProjectWiring{Lines: []model.WiringLine{line("lint me:zq12pw@host.example", "a.yml", "/x")}}, func(w model.ProjectWiring) string { return w.Lines[0].Text }},
		"a name in it too": {model.ProjectWiring{Lines: []model.WiringLine{line("lint quux "+lineLogin, "a.yml", "/x")}}, func(w model.ProjectWiring) string { return w.Lines[0].Text }},
		"its file":         {model.ProjectWiring{Lines: []model.WiringLine{line("lint", lineLogin, "/x")}}, func(w model.ProjectWiring) string { return w.Lines[0].Place.Unknown }},
		"its key":          {model.ProjectWiring{Lines: []model.WiringLine{line("lint", "a.yml", "/"+lineLogin)}}, func(w model.ProjectWiring) string { return w.Lines[0].Place.Unknown }},
		"the line it was":  {model.ProjectWiring{Lines: []model.WiringLine{changed}}, func(w model.ProjectWiring) string { return w.Lines[0].Was.Text }},
		"a file made of it": {model.ProjectWiring{Lines: []model.WiringLine{line("lint "+lineLogin, "a.yml", ""), line("quux", "a.yml", "")},
			Files: []model.WiringFile{{File: "a.yml", Text: "run: lint\n"}}}, func(w model.ProjectWiring) string { return w.Files[0].Unknown + w.Files[0].Text }},
		"a file's own text": {model.ProjectWiring{Files: []model.WiringFile{{File: "a.yml", Text: "a: 1\nrun: lint " + lineLogin + "\n"}}}, func(w model.ProjectWiring) string { return w.Files[0].Unknown + w.Files[0].Text }},
	} {
		for list, mask := range map[string]func(string) string{"no list": asIs, "a list": listsQuux} {
			t.Run(name+", "+list, func(t *testing.T) {
				t.Parallel()
				before, err := json.Marshal(c.in)
				if err != nil {
					t.Fatal(err)
				}
				got := SaidWiring(mask, c.in)
				if said := c.said(got); said != heldLogin {
					t.Errorf("it says %q, want %q", said, heldLogin)
				}
				doc, err := json.Marshal(got)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(doc), lineSecret) {
					t.Errorf("the password stands in %s", doc)
				}
				if after, err := json.Marshal(c.in); err != nil || string(after) != string(before) {
					t.Errorf("the value asked about changed: %s, %v", after, err)
				}
			})
		}
	}
}

// TestNoOtherWordOfAWiringHoldsALogin: each word beside the lines loses its login
// alone. Risk: a login in a step's path or a tool's reason is printed.
func TestNoOtherWordOfAWiringHoldsALogin(t *testing.T) {
	t.Parallel()
	in := model.ProjectWiring{
		From: lineLogin, Spoiled: lineLogin,
		Lines:   []model.WiringLine{{Tool: lineLogin, Text: "lint", Where: lineLogin, Place: model.WiringPlace{Unknown: lineLogin}}},
		Files:   []model.WiringFile{{File: "a", Unknown: lineLogin}},
		Without: []string{lineLogin}, FromRules: []string{lineLogin}, Proposed: []string{lineLogin}, Unjudged: []string{lineLogin},
		NoHook: []model.WiringNoHook{{Tool: lineLogin, Why: lineLogin}},
		Remove: []model.WiringRemoved{{File: lineLogin, Command: lineLogin}},
		Plain:  []model.WiringPlain{{File: lineLogin}},
	}
	got := SaidWiring(asIs, in)
	doc, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(doc), lineSecret); n != 0 || got.Lines[0].Text != "lint" {
		t.Errorf("the password stands %d times in %s", n, doc)
	}
}

// TestALineWithANameAloneSaysSo: the two reasons are not mixed up. Risk: a person
// is told of a login where a names list holds the line back, and looks for none.
func TestALineWithANameAloneSaysSo(t *testing.T) {
	t.Parallel()
	in := model.ProjectWiring{Lines: []model.WiringLine{{Text: "lint quux"}}}
	if got := SaidWiring(listsQuux, in).Lines[0].Text; got != heldWiring {
		t.Errorf("it says %q, want %q", got, heldWiring)
	}
	if got := SaidWiring(asIs, in).Lines[0].Text; got != "lint quux" {
		t.Errorf("with no list it says %q, want the line", got)
	}
}

// TestABuiltLineWithALoginIsHeldBack: a line a tool's build asks for is held back
// in the notes, with a names list and with none, and in what an answer holds.
// Risk: the password is printed by the one command whose lines come of a build.
func TestABuiltLineWithALoginIsHeldBack(t *testing.T) {
	t.Parallel()
	lines := []model.WiringLine{{Kind: model.WiringImport, Tool: "lint", Text: lineLogin, Where: "a.yml", Place: model.WiringPlace{File: "a.yml", At: "/extends"}}}
	var to toPlace
	noteLines(lines, &to)
	if len(to.notes) != 1 || len(to.said) != 1 {
		t.Fatalf("got %d notes and %d said, want one of each", len(to.notes), len(to.said))
	}
	for what, said := range map[string]string{
		"the note": to.notes[0], "said with no list": to.said[0](asIs), "said with a list": to.said[0](listsQuux), "the answer": askedSaid(asIs, lines)[0].Text,
	} {
		if strings.Contains(said, lineSecret) || !strings.Contains(said, heldLogin) {
			t.Errorf("%s: %q, want the line held back", what, said)
		}
	}
}

// TestNoHarmlessLineIsHeldBack: a package at a version, a module at one and a
// command of the shell are no login, and neither is any word of a wiring that a
// plugin of this repository ships. Risk: a person is refused a line that they need.
func TestNoHarmlessLineIsHeldBack(t *testing.T) {
	t.Parallel()
	lines := []string{"npx npm:name@1.2.3", "npm i @scope/name@1.2.3", "go run host.example/x@v1.2.3", "$(go tool vet) run"}
	shipped := wiringOfTheTree(t)
	if len(shipped) < 7 {
		t.Fatalf("%d lines of the plugins here, want one of each at least: %q", len(shipped), shipped)
	}
	for _, text := range slices.Concat(lines, shipped) {
		got := SaidWiring(asIs, model.ProjectWiring{Lines: []model.WiringLine{{Text: text, Place: model.WiringPlace{File: "a.yml", At: text}}}}).Lines[0]
		if got.Text != text || got.Place.At != text {
			t.Errorf("%q is held back: %q, %q", text, got.Text, got.Place.Unknown)
		}
	}
}

// wiringOfTheTree is each text of the wiring and the setting of every plugin of
// this repository, and each list of words as the one line it is.
func wiringOfTheTree(t *testing.T) []string {
	t.Helper()
	tree := os.DirFS("../../../plugins")
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			out = append(out, v)
		case []any:
			var words []string
			for _, x := range v {
				if s, is := x.(string); is {
					words = append(words, s)
				}
				walk(x)
			}
			out = append(out, strings.Join(words, " "))
		case map[string]any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	manifests := 0
	for _, glob := range []string{"*/*/plugin.yaml", "*/*/plugin.json"} {
		found, err := fs.Glob(tree, glob)
		if err != nil {
			t.Fatal(err)
		}
		for _, at := range found {
			data, err := fs.ReadFile(tree, at)
			if err != nil {
				t.Fatal(err)
			}
			read, err := ordered.ParseAliased(data)
			if err != nil {
				t.Fatalf("%s: %v", at, err)
			}
			var m map[string]any
			if err := json.Unmarshal([]byte(ordered.JSON(read, 0)), &m); err != nil {
				t.Fatalf("%s: %v", at, err)
			}
			manifests++
			walk(m["wiring"])
			walk(m["setting"])
		}
	}
	if manifests == 0 {
		t.Fatal("no manifest of a plugin was found")
	}
	return out
}
