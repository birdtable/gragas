package coreapi

import (
	"context"
	"sync"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// gauge counts what is going on at once and keeps the most it saw. Each enter
// waits until it is let go.
type gauge struct {
	mu        sync.Mutex
	now, most int
	entered   chan struct{}
	let       chan struct{}
}

func (g *gauge) work() {
	g.mu.Lock()
	g.now++
	g.most = max(g.most, g.now)
	g.mu.Unlock()
	g.entered <- struct{}{}
	<-g.let
	g.mu.Lock()
	g.now--
	g.mu.Unlock()
}

type gaugedPlugin struct {
	port.Plugin
	g *gauge
}

func (p gaugedPlugin) Entries(context.Context, plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	p.g.work()
	return plugin.EntriesResponse{}, nil
}

func (p gaugedPlugin) Rank(context.Context, plugin.RankRequest) (plugin.RankResponse, error) {
	p.g.work()
	return plugin.RankResponse{}, nil
}

type gaugedSteps struct {
	port.Steps
	g *gauge
}

func (s gaugedSteps) Bind(context.Context, plugin.Scope) (port.StepRunner, error) {
	s.g.work()
	return gaugedRunner{g: s.g}, nil
}

type gaugedRunner struct {
	port.StepRunner
	g *gauge
}

func (r gaugedRunner) Run(context.Context, int, int, plugin.Step) (plugin.Result, error) {
	r.g.work()
	return plugin.Result{}, nil
}

// most runs n jobs side by side against g and answers the most it saw at once,
// letting one go each time the bound is full.
func most(n int, g *gauge, job func(i int)) int {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { job(i) })
	}
	for range mostAtOnce {
		<-g.entered
	}
	for range n - mostAtOnce {
		g.let <- struct{}{}
		<-g.entered
	}
	for range mostAtOnce {
		g.let <- struct{}{}
	}
	wg.Wait()
	return g.most
}

func newGauge() *gauge {
	return &gauge{entered: make(chan struct{}), let: make(chan struct{})}
}

// The plugin calls of every read of a command share one bound.
func TestPluginCallsShareOneBound(t *testing.T) {
	t.Parallel()
	r, g := NewReads(nil), newGauge()
	got := most(3*mostAtOnce, g, func(i int) {
		p := boundedPlugin{Plugin: gaugedPlugin{g: g}, calls: r.calls}
		var err error
		if i%2 == 0 {
			_, err = p.Entries(t.Context(), plugin.EntriesRequest{})
		} else {
			_, err = p.Rank(t.Context(), plugin.RankRequest{})
		}
		if err != nil {
			t.Error(err)
		}
	})
	if got != mostAtOnce {
		t.Errorf("%d plugin calls at once, want %d", got, mostAtOnce)
	}
}

// The programs of every read of a command share one bound, a version ask among
// them.
func TestProgramsShareOneBound(t *testing.T) {
	t.Parallel()
	r, g := NewReads(nil), newGauge()
	got := most(3*mostAtOnce, g, func(i int) {
		var err error
		if i%2 == 0 {
			_, err = r.steps(gaugedSteps{g: g}).Bind(t.Context(), plugin.Scope{})
		} else {
			_, err = boundedRunner{StepRunner: gaugedRunner{g: g}, programs: r.programs}.Run(t.Context(), 1, 1, plugin.Step{})
		}
		if err != nil {
			t.Error(err)
		}
	})
	if got != mostAtOnce {
		t.Errorf("%d programs at once, want %d", got, mostAtOnce)
	}
}

// A caller that has ended waits for no slot and starts nothing.
func TestEndedCallerTakesNoSlot(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := NewReads(nil)
	if _, err := r.steps(gaugedSteps{}).Bind(ctx, plugin.Scope{}); err == nil {
		t.Error("an ended caller bound a runner")
	}
	if len(r.programs) != 0 {
		t.Errorf("%d slots held", len(r.programs))
	}
}
