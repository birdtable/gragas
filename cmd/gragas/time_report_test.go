package main

import (
	"context"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/host/clock"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestTheSumCountsTimeSideBySideOnce: two steps of a kind that run side by
// side are their time together, a step inside another takes nothing from the
// rest, and the rest is what no step covered. Risk: the table of a check's
// time adds up to more than the check, or hides time no step explains.
func TestTheSumCountsTimeSideBySideOnce(t *testing.T) {
	t.Parallel()
	var said strings.Builder
	read := 0
	l := newLedger(ticking{read: &read}, &said) // began at 1
	a := l.quiet(stepGit)                       // 2
	b := l.quiet(stepGit)                       // 3
	a()                                         // 4
	b()                                         // 5
	l.from(stepOpen, "eslint")()                // 6 to 7
	l.sum()                                     // 8
	want := `gragas: step plugin open: eslint took=1000.0ms
gragas: sum git: 3000.0ms in 2
gragas: sum plugin open: 1000.0ms in 1
gragas: sum in no line: 3000.0ms
gragas: sum after the last step: 1000.0ms
gragas: sum whole: 7000.0ms
`
	if said.String() != want {
		t.Errorf("the sum printed\n%swant\n%s", said.String(), want)
	}
}

// TestATimedRunTimesEveryPortOfTheWorldMainMakes: risk: a port whose adapter
// is made another way, so that it is left untimed and its time goes unnamed.
func TestATimedRunTimesEveryPortOfTheWorldMainMakes(t *testing.T) {
	t.Parallel()
	cfg := config.Config{StateDir: testenv.TempDir(t)}
	w := testWorld(t, nil, cfg)
	p := root.Process{World: w, ReadStore: w.Store, History: func(string) (port.History, error) { return &git.Git{}, nil }}
	var out strings.Builder
	timeRun(&p, newLedger(clock.Clock{}, &out))

	_, tree := p.World.Tree.(timedTree)
	_, box := p.World.Sandbox.(timedSandbox)
	locked, _ := p.World.Plugins.(coreapi.LockedPlugins)
	_, host := locked.Plugins.(timedHost)
	_, steps := p.World.Steps.(timedSteps)
	history, err := p.History("check")
	_, timed := history.(timedGit)
	if !tree || !box || !host || !steps || !timed || err != nil {
		t.Errorf("timed: tree %t, sandbox %t, plugins %t, steps %t, git %t (%v); want each", tree, box, host, steps, timed, err)
	}
	if p.World.Store == w.Store || p.ReadStore == w.Store {
		t.Errorf("a store is left untimed")
	}
}

// What check asks of an adapter beyond its port, a timed one still answers, so
// a timed check takes the path of the check it times.
var (
	_ interface {
		Excluded(context.Context, model.Root, string, []byte, bool) ([]string, error)
		ExcludedEach(context.Context, model.Root, string, [][]byte, bool) ([]model.Match, error)
		HooksHere(context.Context, model.Root, []string) (model.HooksHere, error)
		HeadTree(context.Context, model.Root) (model.HeadTree, error)
		LinkTexts(context.Context, model.Root, string) (map[string]string, error)
	} = timedGit{}
	_ interface{ StopAhead() } = timedHost{}
)

type keeperStub struct{ port.Plugin }

func (k keeperStub) Keeping(port.Answers) port.Keeper { return k }

func TestATimedPluginStillKeepsAnswers(t *testing.T) {
	p, ok := timed(keeperStub{}, newLedger(clock.Clock{}, &strings.Builder{})).(port.Keeper)
	if !ok {
		t.Fatal("a timed plugin is no Keeper, so a timed check keeps no answer")
	}
	if _, ok := p.Keeping(nil).(port.Keeper); !ok {
		t.Fatal("the plugin that keeps answers is no longer a Keeper")
	}
}
