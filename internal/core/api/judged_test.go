package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// init prints no hook line and no run line of a tool until a tracked or
// untracked file is one it judges.
func TestInitPrintsNoRunLineOfAToolWithNothingToJudge(t *testing.T) {
	t.Parallel()
	line := "lint run"
	m := plugin.Tool{Tool: "lint", Wiring: &plugin.Wiring{RunLine: &line, Judges: []string{"*.lint"}}}
	for _, c := range []struct {
		index     map[string]string
		untracked []string
		has       bool
	}{
		{},
		{index: map[string]string{"a.lint": "x"}, has: true},
		{untracked: []string{"a.lint"}, has: true},
	} {
		w := porttest.NewWorld(t)
		root := w.Seed("proj", map[string]string{".git": ""})
		w.SeedRepo(root, porttest.Repo{Index: c.index, Head: &model.HeadTree{Untracked: c.untracked}})
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: root, Tools: []string{"lint"}, Released: map[string]plugin.Tool{"lint": m}, Line: markedLine,
			Hooks: map[string]string{"lint": "pre-commit"},
		})
		if err != nil {
			t.Fatal(err)
		}
		lines := slices.ContainsFunc(got.Lines, func(l model.WiringLine) bool { return l.Tool == "lint" })
		if lines != c.has || (len(got.NoHook) == 0) != c.has {
			t.Errorf("%v %v: lines %+v, no hook %+v", c.index, c.untracked, got.Lines, got.NoHook)
		}
	}
}
