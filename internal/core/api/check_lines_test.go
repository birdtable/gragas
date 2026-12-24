package coreapi

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestNoLineIsMadeOfAListedName: a finding's line to type is not made where the
// names mask would change one of its words, and is where it would not.
//
// Risk: a line with <name> in it, quoted like any other, names no real file.
func TestNoLineIsMadeOfAListedName(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	line := func(argv []string) (string, error) { return "typed " + strings.Join(argv, " "), nil }
	for word, typed := range map[string]bool{"zorbquux.md": false, "page.md": true} {
		agents, renderings := agentSay{names: names, line: line}, renderingAsk{names: names, line: line}
		got, ok := agents.typed("move", word)
		moved, again := renderings.moved(word), renderings.again("p", word)
		if ok != typed || strings.HasPrefix(got, "typed ") != typed ||
			strings.Contains(moved, "typed ") != typed || strings.HasPrefix(again, "typed ") != typed ||
			strings.Contains(got+moved, "<name>") {
			t.Errorf("%s: %q %v, %q, %q", word, got, ok, moved, again)
		}
	}
}

// TestNoLineToOptInIsMadeOfAListedHarness: the line that writes an edited file
// again names the harnesses, and is left to words where the mask would change
// one.
func TestNoLineToOptInIsMadeOfAListedHarness(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	line := func(argv []string) (string, error) { return "typed " + strings.Join(argv, " "), nil }
	for harness, typed := range map[string]bool{"zorbquux": false, "plain": true} {
		got := keptLines(agentFiles{edited: []string{"a.md"}}, line, names.Mask, harness)
		if strings.Contains(got[len(got)-1], "typed ") != typed {
			t.Errorf("%s: %q", harness, got)
		}
	}
}

// TestAMissingWiringLineTheMaskWouldChangeIsNotInItsFix: the finding's fix is
// a line a person pastes, so it is not given where the mask would change it.
func TestAMissingWiringLineTheMaskWouldChangeIsNotInItsFix(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	for text, given := range map[string]bool{"run zorbquux": false, "run plain": true} {
		wl := model.WiringLine{Text: text, Where: "a hook"}
		got := wiringLine(wiredProject{l: project.Loaded{Folder: "."}, repo: fstest.MapFS{}},
			soughtLine{wl, "the hook", names.Mask, []string{"x"}}, model.ProjectCheck{})
		if f := got.Findings[0]; strings.Contains(f.Fix, text) != given || strings.Contains(f.Msg, text) != given {
			t.Errorf("%s: %q, %q", text, f.Msg, f.Fix)
		}
	}
}

// TestAnUnreadHookFileIsNamedThroughTheMask: the row of a hook line that could
// not be looked for names the file with a listed word masked.
func TestAnUnreadHookFileIsNamedThroughTheMask(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	repo := fstest.MapFS{"zorbquux.sh": &fstest.MapFile{Data: []byte(strings.Repeat("a\n", 5<<20))}}
	got := wiringLine(wiredProject{l: project.Loaded{Folder: "."}, repo: repo},
		soughtLine{model.WiringLine{Text: "run", Where: "a hook"}, "the hook", names.Mask, []string{"zorbquux.sh"}}, model.ProjectCheck{})
	if len(got.NotChecked) != 1 || strings.Contains(got.NotChecked[0].Msg, "zorbquux") || !strings.Contains(got.NotChecked[0].Msg, "read cap") {
		t.Errorf("rows = %+v", got.NotChecked)
	}
}
