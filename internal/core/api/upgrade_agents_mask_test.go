package coreapi

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAHarnessLinesHideAListedName: what an upgrade says of a harness's files
// is said by its words, a path part by part, and the plan's own lines stay. A
// line to type is given whole or not at all.
//
// Risk: the harness's section or the last line of the run says the name, or a
// person is given a line with the mask in it. Planted: each word said as it is,
// the line given whatever the mask makes of it, and no shown form.
func TestAHarnessLinesHideAListedName(t *testing.T) {
	t.Parallel()
	const word = "zorbquux"
	mask := func(text string) string {
		if strings.HasPrefix(text, word) || strings.HasPrefix(text, "whole ") && strings.Contains(text, word) {
			return "<name>"
		}
		return text
	}
	typed := func(argv []string) (string, error) { return strings.Join(argv, " "), nil }
	open := func(name string) []harnessHere {
		return []harnessHere{{entry: model.LockPlugin{Name: name, Version: "1.0.0"}, spec: plugin.HarnessSpec{Hook: &plugin.Hook{File: "h/" + word, Event: "BeforeEdit", Argv: []string{"gragas", "query", "{query}"}}}}}
	}
	targets := []model.Target{{Path: "a/" + word}, {Path: "b/" + word, Before: "x"}, {Path: "c/" + word, Delete: true}}
	files := agentFiles{asked: []string{"b/" + word}, edited: []string{"d/" + word}, left: []string{"e/" + word}, cased: []string{"f/" + word}}
	const again = "for gragas's own text of a file edited, delete it and "

	bare := agentsInPlan(open(word), targets, files, typed, nil)
	if len(bare.Sections) != 1 || bare.Sections[0].Shown != nil {
		t.Fatalf("got %+v, want one section with no shown form", bare.Sections)
	}
	got := agentsInPlan(open(word), targets, files, typed, mask)
	shown := got.Sections[0].Shown
	got.Sections[0].Shown = nil
	if !reflect.DeepEqual(got, bare) {
		t.Errorf("the mask changes the plan: %+v, want %+v", got, bare)
	}
	want := []string{
		"write a/<name>",
		"replace b/<name>, which gragas did not write",
		"remove c/<name>",
		"a file replaced this way is then gragas's own: --no-agents removes it and does not bring the old text back",
		"the before-edit hook in h/<name> is not set up, and no hook is written for you. " + olderRefuses + " Add one for the event BeforeEdit, that runs: gragas query rules-for-files",
		"e/<name> is in the lock's list and is no name gragas writes a file by: it is left as it is",
		"f/<name> differs in case only from a file written now: it is no longer in gragas's list and, if it is a file of its own, is yours to keep or delete",
		"d/<name>, edited since gragas wrote it: it is left as it is",
		again + "opt the harness in again",
	}
	if shown == nil || shown.Title != "what changes for <name> 1.0.0" || !slices.Equal(shown.Lines, want) {
		t.Errorf("shown as %+v\nwant\n%s", shown, strings.Join(want, "\n"))
	}
	if lost := lostFiles("svc", files, mask); !slices.Equal(lost, []string{"svc/b/<name>, which gragas did not write"}) {
		t.Errorf("lost = %q", lost)
	}
	matcher := word
	for name, hook := range map[string]plugin.Hook{
		"a listed name in the event":   {File: "f", Event: word, Argv: []string{"gragas"}},
		"a listed name in the matcher": {File: "f", Event: "e", Matcher: &matcher, Argv: []string{"gragas"}},
		"a listed name in a word":      {File: "f", Event: "e", Argv: []string{"gragas", word}},
		"a listed name in a path part": {File: "f", Event: "e", Argv: []string{"gragas", "a/" + word}},
	} {
		if said := hookSetUp(hook, typed, mask); strings.Contains(said, word) {
			t.Errorf("%s: %q", name, said)
		}
	}
	withheld := hookSetUp(plugin.Hook{File: "f", Event: "e", Argv: []string{"gragas", word}}, typed, mask)
	if !strings.HasSuffix(withheld, "Add one for the event e. The line it runs holds a word that is not shown, and is not given.") {
		t.Errorf("a line that holds a listed name: %q", withheld)
	}
	for name, c := range map[string]struct {
		line LineMaker
		of   string
		want string
	}{
		"a name the list leaves": {typed, "helper", again + "run `gragas init --kind project --agents helper` again"},
		"a listed name":          {typed, word, again + "opt the harness in again"},
		"a name in the finished line alone": {func([]string) (string, error) { return "whole " + word, nil }, "helper",
			again + "opt the harness in again"},
	} {
		if lines := editedLines([]string{"a.md"}, c.line, mask, c.of); lines[1] != c.want {
			t.Errorf("%s: %q, want %q", name, lines[1], c.want)
		}
	}
}
