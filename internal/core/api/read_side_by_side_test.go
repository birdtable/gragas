package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// sideTools are the tools of a check whose reads go side by side.
func sideTools() []string { return []string{"lint-a", "lint-b", "lint-c"} }

// sideWorld is a project whose check reads each of sideTools through the
// readers' rows, and the stand-in of each.
func sideWorld(t *testing.T) (projWorld, project.Loaded, coreapi.ProjectAsk, map[string]*porttest.StandinPlugin) {
	t.Helper()
	w, l, a := toolsRecordWorld(t, "", map[string]string{}, sideTools()...)
	plugins := map[string]*porttest.StandinPlugin{}
	for _, tool := range sideTools() {
		name := strings.TrimPrefix(tool, "lint-") + "-lint"
		p := servedBy(w.World, l.Root, name, "1.0.0", tool)
		p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
		p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
		p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
		p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true}}}, nil
		}
		plugins[tool] = p
	}
	a.Plugins.Reads = coreapi.NewReads(w.Ports().Lock)
	return w, l, a, plugins
}

// await returns once c is closed. It gives up after a while, so that where one
// tool is read at a time a test goes on and does not hang.
func await(c <-chan struct{}) {
	select {
	case <-c:
	case <-time.After(20 * time.Second):
	}
}

// pair returns once two callers are in it.
func pair() func() {
	var n atomic.Int32
	both := make(chan struct{})
	return func() {
		if n.Add(1) == 2 {
			close(both)
		}
		await(both)
	}
}

// outcomes is how each run of root ended.
func outcomes(t *testing.T, w projWorld, root model.Root) []string {
	t.Helper()
	runs, err := w.Ports().FileJournal.Runs(root)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range runs {
		out = append(out, r.Outcome)
	}
	return out
}

// TestACheckKilledWithTwoReadsOpenIsRolledBackByTheNext: every tool is read by
// its plugin, with no readers' row, and the record of their one run names
// them, so the next check knows it for a read's and rolls it back.
func TestACheckKilledWithTwoReadsOpenIsRolledBackByTheNext(t *testing.T) {
	t.Parallel()
	w, l, a, plugins := sideWorld(t)
	a.Readers.Rows = nil
	meet := pair()
	var once sync.Once
	var record []byte
	var read atomic.Int32
	for _, p := range plugins {
		p.Facts.Config = &plugin.ToolConfig{Files: []string{"a.json"}, Beside: []string{}}
		entries := p.OnEntries
		p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			read.Add(1)
			meet()
			once.Do(func() {
				runs, err := w.Ports().FileJournal.Runs(l.Root)
				if err != nil || len(runs) != 1 {
					t.Errorf("runs %v, %v; want the one open", runs, err)
					return
				}
				record = runs[0].Extra
			})
			return entries(in)
		}
	}
	other := a
	if _, err := checkIn(t, w, l, a); err != nil {
		t.Fatal(err)
	}
	if record == nil {
		t.Fatal("no record of a run with two reads open")
	}
	// the run as the first check's death would have left it
	if _, err := w.Ports().FileJournal.Begin(l.Root, "read-killed", record); err != nil {
		t.Fatal(err)
	}
	w.Kill(l.Root)
	read.Store(0)
	other.Plugins.Reads = coreapi.NewReads(w.Ports().Lock)
	if _, err := checkIn(t, w, l, other); err != nil {
		t.Fatalf("the next check: %v", err)
	}
	if got := read.Load(); got != int32(len(sideTools())) {
		t.Errorf("%d tools read, want %d", got, len(sideTools()))
	}
	if open := openRuns(t, w.World, l.Root); len(open) != 0 {
		t.Errorf("open runs %v, want none", open)
	}
}

// TestOneReadThatFailsLeavesTheOthersTheirAnswers: the first tool's read ends
// after the last's, the second's fails; the others' findings stand in the
// sources' order and the run is rolled back.
func TestOneReadThatFailsLeavesTheOthersTheirAnswers(t *testing.T) {
	t.Parallel()
	w, l, a, plugins := sideWorld(t)
	last := make(chan struct{})
	lacking := func() (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: []plugin.Entry{}}, nil
	}
	plugins["lint-a"].OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		await(last)
		return lacking()
	}
	plugins["lint-b"].OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{}, errors.New("it would not read")
	}
	plugins["lint-c"].OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		defer close(last)
		return lacking()
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, f := range ofKind(got, model.GateToolConfig) {
		for _, tool := range sideTools() {
			if strings.Contains(f.Msg, tool+" k") {
				found = append(found, tool)
			}
		}
	}
	if want := []string{"lint-a", "lint-c"}; !slices.Equal(found, want) {
		t.Errorf("findings of %v, want %v: %+v", found, want, got.Findings)
	}
	if row, ok := rowOf(got, "lint-b"); !ok || !strings.Contains(row.Msg, "it would not read") {
		t.Errorf("lint-b's row = %+v, %t", row, ok)
	}
	if want := []string{model.RunRolledBack}; !slices.Equal(outcomes(t, w, l.Root), want) {
		t.Errorf("runs ended %v, want %v", outcomes(t, w, l.Root), want)
	}
}

// running are the programs going, as gatedSteps starts them, and how many were
// still going when a run ended.
type running struct{ now, atEnd atomic.Int32 }

// gatedSteps starts a program that ends when its ctx does: two are going, then
// the check's ctx ends.
type gatedSteps struct {
	port.Steps
	g    *running
	meet func()
	end  context.CancelFunc
}

func (s gatedSteps) Bind(ctx context.Context, _ plugin.Scope) (port.StepRunner, error) {
	s.g.now.Add(1)
	defer s.g.now.Add(-1)
	s.meet()
	s.end()
	<-ctx.Done()
	return nil, ctx.Err()
}

// endsSeen is a journal that keeps what was going when each run ended.
type endsSeen struct {
	port.FileJournal
	g *running
}

func (j endsSeen) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	ch, err := j.FileJournal.Begin(root, run, extra)
	if err != nil {
		return nil, err
	}
	return endSeen{ch, j.g}, nil
}

type endSeen struct {
	port.FileChange
	g *running
}

func (e endSeen) Done() error {
	e.g.atEnd.Add(e.g.now.Load())
	return e.FileChange.Done()
}

func (e endSeen) RollBack() error {
	e.g.atEnd.Add(e.g.now.Load())
	return e.FileChange.RollBack()
}

// TestNoProgramOutlivesTheRunOfAnEndedCheck: the ctx ends with two programs
// going, and the run ends only when both have.
func TestNoProgramOutlivesTheRunOfAnEndedCheck(t *testing.T) {
	t.Parallel()
	w, l, a, _ := sideWorld(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g := &running{}
	a.Plugins.Steps = gatedSteps{a.Plugins.Steps, g, pair(), cancel}
	a.Plugins.FileJournal = endsSeen{a.Plugins.FileJournal, g}
	// the check ends on the ended ctx or says each tool unread; either is well
	_, _ = coreapi.CheckProjectLoaded(ctx, w.Ports(), l, a)
	if n := g.atEnd.Load(); n != 0 {
		t.Errorf("%d programs going when the run ended", n)
	}
	if want := []string{model.RunRolledBack}; !slices.Equal(outcomes(t, w, l.Root), want) {
		t.Errorf("runs ended %v, want %v", outcomes(t, w, l.Root), want)
	}
}
