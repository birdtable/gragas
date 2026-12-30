package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// init prints no hook line and no run line of a tool until a tracked or
// untracked file is one it judges. The world holds no history, as a command's
// does not: the files are listed by the one the ask opens.
func TestInitPrintsNoRunLineOfAToolWithNothingToJudge(t *testing.T) {
	t.Parallel()
	line := "lint run"
	setting := &plugin.Setting{Argv: &plugin.SettingArgv{File: "c.json", Argv: []string{"--config", "{file}"}}}
	m := plugin.Tool{Tool: "lint", Setting: setting, Wiring: &plugin.Wiring{RunLine: &line, Judges: []string{"*.lint"}}}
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
		w.SeedRepo(root, porttest.Repo{Index: c.index, Bases: noBaseRef(), Head: &model.HeadTree{Untracked: c.untracked}})
		world := w.Ports()
		history := world.History
		world.History = nil
		got, err := coreapi.ProjectWiringOf(t.Context(), world, coreapi.ProjectWiringAsk{
			OpenHistory: func() (port.History, error) { return history, nil },
			Root:        root, Tools: []string{"lint"}, Released: map[string]plugin.Tool{"lint": m}, Line: markedLine,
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
