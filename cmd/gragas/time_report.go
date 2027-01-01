package main

import (
	"cmp"
	"context"
	"io"
	"maps"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/birdtable/gragas/internal/cli/root"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/git"
	hostplugin "github.com/birdtable/gragas/internal/host/plugin"
	"github.com/birdtable/gragas/internal/host/sandbox"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// The kinds of step a timed build's sum names. Each is timed at a port, so
// what gragas does between two ports is in none of them.
const (
	stepRulebook = "rulebook load"
	stepOpen     = "plugin open"
	stepCall     = "plugin call"
	stepTool     = "tool"
	stepSandbox  = "sandbox"
	stepGit      = "git"
	stepFiles    = "files"
)

// span is one step's start and end.
type span struct{ from, to time.Time }

// ledger keeps when each step of a run began and ended, and sums them up at the
// end. Steps run side by side, so a kind's time is the time any step of it ran,
// and "in no line" is the time no step of any kind ran.
type ledger struct {
	clock port.Clock
	lines io.Writer
	began time.Time
	mu    sync.Mutex
	spans map[string][]span
}

func newLedger(clock port.Clock, lines io.Writer) *ledger {
	return &ledger{clock: clock, lines: lines, began: clock.Now(), spans: map[string][]span{}}
}

func (l *ledger) add(kind string, s span) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.spans[kind] = append(l.spans[kind], s)
}

// quiet starts the time of a step of kind, and answers what ends it. It prints
// no line, for a step taken thousands of times.
func (l *ledger) quiet(kind string) func() {
	from := l.clock.Now()
	return func() { l.add(kind, span{from, l.clock.Now()}) }
}

// from is quiet with a line of the step, what, as it ends.
func (l *ledger) from(kind, what string) func() {
	from := l.clock.Now()
	return func() {
		to := l.clock.Now()
		l.add(kind, span{from, to})
		aside(l.lines, "gragas: step "+kind+": "+what+" took="+inMillis(to.Sub(from)))
	}
}

// covered is how long any of spans ran.
func covered(spans []span) time.Duration {
	sorted := slices.SortedFunc(slices.Values(spans), func(a, b span) int { return a.from.Compare(b.from) })
	var total time.Duration
	var until time.Time
	for _, s := range sorted {
		if from := latest(s.from, until); s.to.After(from) {
			total += s.to.Sub(from)
		}
		until = latest(until, s.to)
	}
	return total
}

func latest(a, b time.Time) time.Time {
	return slices.MaxFunc([]time.Time{a, b}, time.Time.Compare)
}

// sum prints a line of each kind of step, of the time in no step, of the time
// after the last step, which holds the writing of the answer, and of the whole.
func (l *ledger) sum() {
	now := l.clock.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	var all []span
	last := l.began
	for _, kind := range slices.SortedFunc(maps.Keys(l.spans), cmp.Compare[string]) {
		spans := l.spans[kind]
		all = append(all, spans...)
		for _, s := range spans {
			last = latest(last, s.to)
		}
		aside(l.lines, "gragas: sum "+kind+": "+inMillis(covered(spans))+" in "+strconv.Itoa(len(spans)))
	}
	whole := now.Sub(l.began)
	aside(l.lines, "gragas: sum in no line: "+inMillis(whole-covered(all)))
	aside(l.lines, "gragas: sum after the last step: "+inMillis(now.Sub(last)))
	aside(l.lines, "gragas: sum whole: "+inMillis(whole))
}

// timeRun has the run's ports time their steps into l. Each wrapper holds the
// adapter itself, so a method the command asks an adapter for beyond its port
// is still there, and no answer changes.
func timeRun(p *root.Process, l *ledger) {
	w := &p.World
	if tree, ok := w.Tree.(*hostfs.Tree); ok {
		w.Tree = timedTree{tree, l}
	}
	if box, ok := w.Sandbox.(*sandbox.Sandbox); ok {
		w.Sandbox = timedSandbox{box, l}
	}
	if locked, ok := w.Plugins.(coreapi.LockedPlugins); ok {
		if host, ok := locked.Plugins.(*hostplugin.Host); ok {
			locked.Plugins = timedHost{host, l}
			w.Plugins = locked
		}
	}
	load := func(files int) func() { return l.from(stepRulebook, strconv.Itoa(files)+" files") }
	w.Store, p.ReadStore = hoststore.Timed(w.Store, load), hoststore.Timed(p.ReadStore, load)
	w.Steps = timedSteps{Steps: w.Steps, watch: watch{clock: l.clock, lines: io.Discard, sum: l}}
	history, remote, medium := p.History, p.Remote, p.Medium
	p.History = func(run string) (port.History, error) {
		h, err := history(run)
		if g, ok := h.(*git.Git); ok {
			return timedGit{g, l}, err
		}
		return h, err
	}
	p.Remote = func(run string) (port.Remote, error) {
		defer l.from(stepGit, "make remote")()
		return remote(run)
	}
	p.Medium = func(run string) (port.Medium, error) {
		defer l.from(stepGit, "make medium")()
		return medium(run)
	}
}

// timedTree times the reads and listings of files, each too often for a line.
// A walk of a Tree.FS folder is not timed.
type timedTree struct {
	*hostfs.Tree
	l *ledger
}

func (t timedTree) Read(r model.Root, path string) ([]byte, error) {
	defer t.l.quiet(stepFiles)()
	return port.Tree(t.Tree).Read(r, path)
}

func (t timedTree) ReadWithin(r model.Root, path string, max int64, names port.Names) ([]byte, error) {
	defer t.l.quiet(stepFiles)()
	return port.Tree(t.Tree).ReadWithin(r, path, max, names)
}

func (t timedTree) Stat(r model.Root, path string) (model.Entry, error) {
	defer t.l.quiet(stepFiles)()
	return port.Tree(t.Tree).Stat(r, path)
}

func (t timedTree) List(r model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	defer t.l.quiet(stepFiles)()
	return port.Tree(t.Tree).List(r, dir, scope)
}

type timedSandbox struct {
	*sandbox.Sandbox
	l *ledger
}

func (t timedSandbox) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	defer t.l.from(stepSandbox, "prepare")()
	return port.Sandbox(t.Sandbox).Prepare(ctx, p)
}

func (t timedSandbox) Works(ctx context.Context) error {
	defer t.l.from(stepSandbox, "works")()
	return port.Sandbox(t.Sandbox).Works(ctx)
}

func (t timedSandbox) Release(s model.Scratch) error {
	defer t.l.from(stepSandbox, "release")()
	return port.Sandbox(t.Sandbox).Release(s)
}

type timedHost struct {
	*hostplugin.Host
	l *ledger
}

func (t timedHost) Open(ctx context.Context, dir string, ref model.PluginRef) (port.Plugin, error) {
	defer t.l.from(stepOpen, ref.Name)()
	p, err := port.Plugins(t.Host).Open(ctx, dir, ref)
	if err != nil {
		return nil, err
	}
	return timed(p, t.l), nil
}

func (t timedHost) OpenFrom(ctx context.Context, from port.Bundles, dir string, ref model.PluginRef) (port.Plugin, error) {
	defer t.l.from(stepOpen, ref.Name)()
	p, err := port.Plugins(t.Host).OpenFrom(ctx, from, dir, ref)
	if err != nil {
		return nil, err
	}
	return timed(p, t.l), nil
}

// timed is p with its calls counted, and still a Keeper where p is one: a
// check asks for that, and without it keeps no answer.
func timed(p port.Plugin, l *ledger) port.Plugin {
	if k, ok := p.(port.Keeper); ok {
		return timedKeeper{timedPlugin{k, l}, k}
	}
	return timedPlugin{p, l}
}

type timedKeeper struct {
	timedPlugin
	keeper port.Keeper
}

func (t timedKeeper) Keeping(a port.Answers) port.Keeper {
	kept := t.keeper.Keeping(a)
	return timedKeeper{timedPlugin{kept, t.l}, kept}
}

// timedPlugin counts each call's time, its wait for the module with it. The
// call's own line is the host's.
type timedPlugin struct {
	port.Plugin
	l *ledger
}

func (t timedPlugin) Plan(ctx context.Context, in plugin.PlanRequest) (plugin.PlanResponse, error) {
	defer t.l.quiet(stepCall)()
	return t.Plugin.Plan(ctx, in)
}

func (t timedPlugin) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	defer t.l.quiet(stepCall)()
	return t.Plugin.Entries(ctx, in)
}

func (t timedPlugin) Findings(ctx context.Context, in plugin.FindingsRequest) (plugin.FindingsResponse, error) {
	defer t.l.quiet(stepCall)()
	return t.Plugin.Findings(ctx, in)
}

func (t timedPlugin) Rank(ctx context.Context, in plugin.RankRequest) (plugin.RankResponse, error) {
	defer t.l.quiet(stepCall)()
	return t.Plugin.Rank(ctx, in)
}

func (t timedPlugin) Build(ctx context.Context, in plugin.BuildRequest) (plugin.BuildResponse, error) {
	defer t.l.quiet(stepCall)()
	return t.Plugin.Build(ctx, in)
}

func (t timedPlugin) Compare(ctx context.Context, in plugin.CompareRequest) (plugin.CompareResponse, error) {
	defer t.l.quiet(stepCall)()
	return t.Plugin.Compare(ctx, in)
}

func (t timedPlugin) Report(ctx context.Context, in plugin.ReportRequest) (plugin.ReportResponse, error) {
	defer t.l.quiet(stepCall)()
	return t.Plugin.Report(ctx, in)
}

func (t timedPlugin) Comments(ctx context.Context, in plugin.CommentsRequest) (plugin.CommentsResponse, error) {
	defer t.l.quiet(stepCall)()
	return t.Plugin.Comments(ctx, in)
}

// timedGit gives each git question a line, with the revisions asked about, so a
// question asked twice shows as two lines alike. No path is said.
type timedGit struct {
	*git.Git
	l *ledger
}

func (t timedGit) Base(ctx context.Context, r model.Root, a, b string) (string, error) {
	defer t.l.from(stepGit, "base "+a+" "+b)()
	return port.History(t.Git).Base(ctx, r, a, b)
}

func (t timedGit) Files(ctx context.Context, r model.Root, rev string) ([]model.Entry, error) {
	defer t.l.from(stepGit, "files rev="+rev)()
	return port.History(t.Git).Files(ctx, r, rev)
}

func (t timedGit) WorkObjects(ctx context.Context, r model.Root, paths []string) ([]string, error) {
	defer t.l.from(stepGit, "work objects of "+strconv.Itoa(len(paths)))()
	return port.History(t.Git).WorkObjects(ctx, r, paths)
}

func (t timedGit) Blob(ctx context.Context, r model.Root, rev, path string) ([]byte, error) {
	defer t.l.from(stepGit, "blob rev="+rev)()
	return port.History(t.Git).Blob(ctx, r, rev, path)
}

func (t timedGit) Blobs(ctx context.Context, r model.Root, rev string, paths []string) ([][]byte, error) {
	defer t.l.from(stepGit, "blobs rev="+rev+" of "+strconv.Itoa(len(paths)))()
	return port.History(t.Git).Blobs(ctx, r, rev, paths)
}

func (t timedGit) Tags(ctx context.Context, r model.Root) ([]model.Tag, error) {
	defer t.l.from(stepGit, "tags")()
	return port.History(t.Git).Tags(ctx, r)
}

func (t timedGit) Who(ctx context.Context, r model.Root) (model.Identity, error) {
	defer t.l.from(stepGit, "who")()
	return port.History(t.Git).Who(ctx, r)
}

func (t timedGit) Merging(ctx context.Context, r model.Root) ([]string, error) {
	defer t.l.from(stepGit, "merging")()
	return port.History(t.Git).Merging(ctx, r)
}

func (t timedGit) Commits(ctx context.Context, r model.Root, from, to string) ([]model.Commit, error) {
	defer t.l.from(stepGit, "commits "+from+" "+to)()
	return port.History(t.Git).Commits(ctx, r, from, to)
}
