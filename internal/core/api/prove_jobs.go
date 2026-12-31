package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// proveVersions is the versions each tool is proved at: the tested set's,
// when the book has one. With none it is, for each tool the book binds and a
// plugin serves, the one version the step runner finds for it on this
// machine, asked as every run asks it: a runner bound in a scratch folder at
// the run level, its version ask journalled under a read run of its own,
// closed when the ask is answered, so a dry run leaves no open run. A tool
// not found at a version its plugin serves, or a level the machine cannot
// reach, has no version, and the tool is unserved. Unversioned are those of
// them whose version the sandboxed level could not ask for, since the machine
// gives no sandbox: the run says so, not that no plugin serves them.
func proveVersions(ctx context.Context, p port.Ports, ask ProveAsk, book model.Book, served map[string]port.Plugin) (versions map[string][]string, unversioned []string, missing map[string]string, err error) {
	versions = map[string][]string{}
	if t := book.Identity.Tested; t.NamesTools() {
		for _, v := range t.Tools {
			versions[v.Name] = append(versions[v.Name], v.Version)
		}
		return versions, nil, nil, nil
	}
	missing = map[string]string{}
	bound := boundTools(book)
	for _, name := range canon.SortedKeys(served) {
		// gragas's own cells are made at its way of judging, so no plugin of its name is asked for a version.
		if !bound[name] || name == proof.Program && asksRecorded(book) {
			continue
		}
		v, err := foundVersion(ctx, p, ask, name, served[name])
		if errors.Is(err, errNoSandboxToAsk) {
			unversioned = append(unversioned, name)
			continue
		}
		if errors.Is(err, port.ErrStepNotReady) || errors.Is(err, port.ErrUnavailable) {
			missing[name] = err.Error()
			continue
		}
		if err != nil {
			return nil, nil, nil, err
		}
		versions[name] = []string{v}
	}
	return versions, unversioned, missing, nil
}

// errNoSandboxToAsk is a version ask at the sandboxed level on a machine that
// gives no sandbox (port.ErrUnavailable from Prepare): the tool is never run
// below the level asked, so its version is not known.
var errNoSandboxToAsk = errors.New("the sandboxed level needs a sandbox to ask a tool its version")

// foundVersion is the version of tool the step runner finds on this machine
// for pl's manifest, its ask journalled under a read run of its own.
func foundVersion(ctx context.Context, p port.Ports, ask ProveAsk, tool string, pl port.Plugin) (_ string, err error) {
	run, err := beginReadRun(ctx, p.FileJournal, p.Clock, model.ChangeAsk{Root: ask.Root, Command: ask.Command, Engine: ask.Engine}, tool)
	if err != nil {
		return "", err
	}
	defer func() { err = run.end(context.WithoutCancel(ctx), err) }()
	floor := plugin.LevelIsolated
	if ask.Level == model.Sandboxed {
		floor = plugin.LevelSandboxed
	}
	sc, err := p.Sandbox.Prepare(ctx, model.Prepare{Level: ask.Level, Seconds: lintersSeconds})
	if ask.Level == model.Sandboxed && errors.Is(err, port.ErrUnavailable) {
		return "", fmt.Errorf("%w: %w", errNoSandboxToAsk, err)
	}
	if err != nil {
		return "", fmt.Errorf("the scratch folder to find %s in could not be made: %w", tool, err)
	}
	defer func() {
		if rerr := p.Sandbox.Release(sc); rerr != nil && err == nil {
			err = fmt.Errorf("the scratch folder %s was found in could not be released: %w", tool, rerr)
		}
	}()
	steps, err := bindSteps(ctx, p.Steps, plugin.Scope{Manifest: pl.Manifest(), Root: ask.Root, Scratch: sc, Floor: floor, Note: run.note}, packagesOf{})
	if errors.Is(err, port.ErrStepNotReady) {
		return "", err // the find's own words say what is missing and what to do
	}
	if err != nil {
		return "", fmt.Errorf("%s could not be found: %w", tool, err)
	}
	return steps.Tool().Version, nil
}

// key sets on each job what its cells are keyed by beside the tool: the
// engine as the ask judges, the run level, the ask's for a job that has none
// of its own (byName), the digest of the checker code the
// book's bindings name, read where checkerHome says, with the pin of the
// rulebook a checker is taken from (proof.PinCheckers), the digest
// of the bundle of the job's plugin, as the lock of the root names it under
// the ref the plugin was opened by (refOf), and, for a plugin that names
// resolve_from, the folder a run links and the pinned packages found in it
// (provedFolder). A tool whose folder cannot be keyed is noted in w.stuck,
// and the other tools go on. The jobs are planned as RunHeld
// keys the cells it writes, so a cell is stale under another way of judging, another
// level, other checker code or another bundle of its plugin.
func (w proveWriting) key(ctx context.Context, dir model.Root, refOf map[string]model.PluginRef, jobs []proof.Job) (map[string]model.Digest, error) {
	p, ask := w.p, w.ask
	rules, _ := w.checks.without(w.rep.Book.Rules, nil)
	code, err := proof.CheckerCode(w.rep.say, p.Tree, w.rep.checkerHome(ask.Root, dir), rules)
	if err != nil {
		return nil, fmt.Errorf("read the checkers' code: %w", err)
	}
	proof.PinCheckers(code, w.rep.Checkers, w.rep.Book.Identity)
	bundle := map[string]model.Digest{}
	for i, j := range jobs {
		if j.Tool == proof.Program {
			jobs[i] = ownKeyed(j, code)
			continue
		}
		d, read := bundle[j.Tool]
		if !read {
			ref := refOf[j.Tool]
			b, err := p.Bundles.Read(ctx, string(ask.Root), ref)
			if err != nil {
				return nil, fmt.Errorf("the bundle of the plugin %s %s could not be read: %w", ref.Name, ref.Version, err)
			}
			d, bundle[j.Tool] = b.Locked, b.Locked
		}
		jobs[i].Engine, jobs[i].Checkers, jobs[i].Plugin = proof.Judging, code, d
		jobs[i].Trees = takesTrees(w.served[j.Tool].Manifest())
		if j.Level == "" {
			jobs[i].Level = ask.Level
		}
		jobs[i].Resolve, jobs[i].Resolved, err = provedFolder(p.Tree, ask.Root, w.served[j.Tool].Manifest())
		if err != nil {
			w.stuck[j.Tool] = err.Error()
		}
	}
	return code, nil
}

// provedElsewhere is the cells of grid of a tool no job of jobs runs, kept as
// they are, whose binding the book still has. A cell of another version of a
// tool that runs goes: a rulebook's tested tools hold one version of each.
// With a tested set, only a cell of a version the set names is kept, as a cell
// of a version the set dropped is no evidence the book counts; a cell of a
// binding the book dropped goes.
func provedElsewhere(book model.Book, jobs []proof.Job, grid []model.Cell) []model.Cell {
	ran := map[string]bool{}
	for _, j := range jobs {
		ran[j.Tool] = true
	}
	tested := map[string]bool{}
	if t := book.Identity.Tested; t != nil {
		for _, v := range t.Tools {
			tested[v.Name+"@"+v.Version] = true
		}
	}
	bindings := map[string]bool{}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			bindings[proof.BindingText(b.Ref(r.ID))] = true
		}
	}
	var out []model.Cell
	for _, c := range grid {
		at := c.Tool + "@" + c.ToolVersion
		if ran[c.Tool] || !bindings[c.Binding] || (book.Identity.Tested.NamesTools() && !tested[at]) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// proveTools is a proof tool for every version of each tool the book binds
// and a plugin serves: the plugin's version as the adapter, and the preset
// the plugin generates from the book as the config set, at the path its
// manifest names. A tool the book binds that no plugin serves, or that has no
// version, is answered by name, in order.
func proveTools(book model.Book, served map[string]port.Plugin, gen link.Generated, versions map[string][]string) ([]proof.Tool, []string) {
	bound := boundTools(book)
	var tools []proof.Tool
	var unserved []string
	for _, name := range canon.SortedKeys(bound) {
		if own := ownTools(book, name, versions[name]); len(own) > 0 {
			tools = append(tools, own...)
			continue
		}
		pl, ok := served[name]
		if !ok || len(versions[name]) == 0 {
			unserved = append(unserved, name)
			continue
		}
		m := pl.Manifest()
		var cfg []model.File
		for _, f := range gen.Files {
			if f.Tool == name {
				cfg = append(cfg, f.File)
			}
		}
		cfgPath := ""
		// which of several preset files a tool loads is its plugin's to
		// say, so it is told none
		if m.Build != nil && len(m.Build.Names) == 1 && len(cfg) > 0 {
			cfgPath = m.Build.Names[0]
		}
		for _, v := range versions[name] {
			tools = append(tools, proof.Tool{Name: name, Version: v, Adapter: m.Version, Config: cfg, ConfigPath: cfgPath})
		}
	}
	return tools, unserved
}

// saysRead is whether pl says which fixtures its tool read.
func saysRead(pl port.Plugin) bool {
	return slices.Contains(pl.Manifest().Needs, plugin.FeatureFilesRead)
}

// unsaid is the plugins whose pairs a run runs and that do not say which files
// their tool read, each once, in the jobs' order: those pairs stay counted, and
// the unknown is shown.
func unsaid(jobs []proof.Job, served map[string]port.Plugin) []string {
	var names []string
	for _, j := range jobs {
		pl, ok := served[j.Tool]
		if !ok || saysRead(pl) {
			continue
		}
		if name := pl.Manifest().Name; !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// proveRead is the read of one side of a proof batch: the job's plugin's
// findings read over the fixtures, its steps bound to the batch's scratch
// folder at the job's level and journalled under the prove run.
type proveRead struct {
	p      port.Ports
	root   model.Root
	served map[string]port.Plugin
}

// findings is proof.Findings for r. A tool the step runner cannot find, or
// finds outside the plugin's range, is its port.ErrStepNotReady, which the
// run reads as tool missing.
func (r proveRead) findings(ctx context.Context, j proof.Job, sc model.Scratch, fixtures []string) (proof.Side, error) {
	pl, ok := r.served[j.Tool]
	if !ok {
		return proof.Side{}, fmt.Errorf("no plugin serves %s", j.Tool)
	}
	target, err := targetOf(j)
	if err != nil {
		return proof.Side{}, err
	}
	floor := plugin.LevelIsolated
	if j.Level == model.Sandboxed {
		floor = plugin.LevelSandboxed
	}
	steps, err := bindSteps(ctx, r.p.Steps, plugin.Scope{Manifest: pl.Manifest(), Root: r.root, Scratch: sc, Floor: floor, Note: noNote}, packagesOf{})
	if err != nil {
		return proof.Side{}, err
	}
	cfg := make([]plugin.Config, 0, len(j.Config))
	for _, f := range j.Config {
		text := string(f.Data)
		cfg = append(cfg, plugin.Config{Path: f.Path, Data: &plugin.Bytes{Text: &text}})
	}
	tool := steps.Tool().Version
	got, ran, err := plugins.FindingsRun(ctx, pl, steps, plugin.PlanRequest{ToolVersion: tool, Scratch: &sc.Dir, Config: cfg, Target: target, Fixtures: fixtures})
	if err != nil {
		return proof.Side{}, fmt.Errorf("run the plugin findings: %w", err)
	}
	side := proof.Side{ToolVersion: tool, Ran: got.Ran, SaysRead: saysRead(pl), Read: got.Read, Findings: got.Findings, Steps: ran}
	if got.Why != nil {
		side.Why = *got.Why
	}
	return side, nil
}

// targetOf is the one target every binding of j names.
func targetOf(j proof.Job) (plugin.Target, error) {
	var t model.TargetType
	for i, c := range j.Cases {
		if i > 0 && c.Binding.Target != t {
			return "", fmt.Errorf("%w: %s names %s and %s", ErrProveTargets, j.Tool, t, c.Binding.Target)
		}
		t = c.Binding.Target
	}
	return plugin.Target(t), nil
}

// takesTrees is whether m's tool takes a pair whose sides are folders.
func takesTrees(m plugin.Tool) bool { return m.PairTrees != nil && *m.PairTrees }
