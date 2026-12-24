package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestInitNamesTheHookLineOfAnOlderInitThatNoLongerRuns: each line of a hook
// file that runs gragas guard staged is named by its file, its number and the
// command alone, a comment aside, so a value the line sets before the command
// is in no output. A hook without one names nothing. Risk: a person keeps a
// hook that stops every commit, or a secret of their line is printed.
func TestInitNamesTheHookLineOfAnOlderInitThatNoLongerRuns(t *testing.T) {
	t.Parallel()
	w := embedded(t)
	root := w.Seed("proj", map[string]string{})
	ask := coreapi.ProjectWiringAsk{
		Root: root, Ignore: ".gragas/state.json", Line: markedLine,
		Tiers: coreapi.LoadTiers(w.Ports().Assets),
	}
	removed := func() []model.WiringRemoved {
		t.Helper()
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), releasedBy(t, w, ask))
		if err != nil {
			t.Fatal(err)
		}
		return got.Remove
	}
	w.Seed("proj", map[string]string{".githooks/pre-commit": "#!sh\n# gragas guard staged\ngragas check\n"})
	if got := removed(); len(got) != 0 {
		t.Errorf("a hook with no such line: %+v; want none", got)
	}
	w.Seed("proj", map[string]string{
		".githooks/pre-commit": "#!sh\n  # the hook\n  TOKEN=made-up-value gragas   guard staged --x; echo zorbquux\n",
		"lefthook.yml":         "pre-commit:\n  commands:\n    rules: {run: gragas guard staged}\n",
	})
	want := []model.WiringRemoved{
		{File: ".githooks/pre-commit", Line: 3, Command: "gragas guard staged"},
		{File: "lefthook.yml", Line: 3, Command: "gragas guard staged"},
	}
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), releasedBy(t, w, ask))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Remove, want) {
		t.Errorf("removed = %+v; want %+v", got.Remove, want)
	}
	if all := fmt.Sprintf("%+v", got); strings.Contains(all, "made-up-value") || strings.Contains(all, "zorbquux") {
		t.Errorf("a word of the hook line is in the answer: %s", all)
	}
}
