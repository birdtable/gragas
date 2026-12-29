package coreapi

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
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

// uncalled is a plugin whose every call panics.
type uncalled struct{ port.Plugin }

// TestEveryPluginCallIsBounded: each call of port.Plugin takes a slot on
// boundedPlugin, so an ended caller reaches no plugin. A method it does not
// declare is the embedded plugin's, which panics.
func TestEveryPluginCallIsBounded(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	p := reflect.ValueOf(boundedPlugin{Plugin: uncalled{}, calls: make(slots, 1)})
	for m := range reflect.TypeFor[port.Plugin]().Methods() {
		if m.Name == "Manifest" || m.Name == "Close" {
			continue
		}
		t.Run(m.Name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if v := recover(); v != nil {
					t.Errorf("boundedPlugin has no %s of its own: %v", m.Name, v)
				}
			}()
			out := p.MethodByName(m.Name).Call([]reflect.Value{reflect.ValueOf(ctx), reflect.Zero(m.Type.In(1))})
			if err, _ := reflect.TypeAssert[error](out[len(out)-1]); !errors.Is(err, context.Canceled) {
				t.Errorf("%s answered %v, want the ended caller's error", m.Name, err)
			}
		})
	}
}

// TestARankOfTheCheckTakesASlot: a setting that differs is ranked while the
// call holds one of the command's slots.
func TestARankOfTheCheckTakesASlot(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", map[string]string{"a": "b"})
	reads := NewReads(w.Ports().Lock)
	held := 0
	p := porttest.NewStandinPlugin()
	p.Facts.Name, p.Facts.Version, p.Facts.Tool = "a-lint", "1.0.0", "lint-a"
	p.Facts.ToolVersions, p.Facts.Provides = ">=2.0.0 <3.0.0", []plugin.Op{plugin.OpRank}
	p.OnRank = func(plugin.RankRequest) (plugin.RankResponse, error) {
		held = len(reads.calls)
		return plugin.RankResponse{Words: []plugin.Word{plugin.WordSame}}, nil
	}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "a-lint", Version: "1.0.0"}, p)
	book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Status: model.Active,
		Bindings: []model.Binding{{Tool: "lint-a", Key: "k", Value: 10}}}}}
	judge, done := against(t.Context(), book, AuditPlugins{Plugins: w.Ports().Plugins, Root: root, Reads: reads}, func(s string) string { return s }, everyRule)
	judge(audit.Binding{Rule: "go.errors.1", Tool: "lint-a", Key: "k"}, plugin.Entry{Key: "k", On: true, Value: canon.Int(5)})
	if err := done(); err != nil {
		t.Fatal(err)
	}
	if held != 1 {
		t.Errorf("%d slots held during the rank, want 1", held)
	}
}
