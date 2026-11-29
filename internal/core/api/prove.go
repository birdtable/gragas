package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ErrProveTargets is a job whose bindings name more than one target: a
// plugin's read over fixtures is asked for one target, so the job is refused
// whole rather than read under a target some of its examples are not.
var ErrProveTargets = errors.New("the bindings of one tool name more than one target")

// ProveAsk is what Prove is asked: the rulebook's folder, the run level, and
// whether every cell is run again (Force) and the grid written (Apply).
type ProveAsk struct {
	Root    model.Root
	Command string
	Engine  string
	// Run is the journal id of the run; an empty one is made from the clock.
	Run   string
	Level model.Level
	Force bool
	Apply bool
	// Hint, when not nil, is given the sandbox's own line once, as proof.Run
	// gives it. It is shown to a person and decides nothing.
	Hint func(line string)
}

// Proved is what Prove came to. Word is its closing word: done (every cell
// passes or is reviewed, or there was nothing to prove), findings (a cell
// failed or was not run), not ready (no tool the book binds can be run here),
// or busy (another run holds the root or the scratch lock).
type Proved struct {
	Word model.Word
	// Why says what a word other than done is about, in the engine's words.
	Why string
	// File is the one file the plan writes, proof.Path in the rulebook's
	// folder, relative to the root: a report write's plan is its file set and
	// nothing else.
	File string
	// Nothing is a rulebook with no binding: there is nothing to prove.
	Nothing bool
	// Run is how many cases the plan runs, and Kept how many cells it keeps.
	Run, Kept int
	// Unserved are the tools the book binds that no case of the run is for:
	// no plugin serves the tool, or the tested set names no version of it.
	Unserved []string
	// PairFindings are what the pairs' load found, each in its own words.
	PairFindings []string
	// Cells are the grid: as it stands on a dry run, as written on an apply.
	Cells []model.Cell
	// Proposal is the tested set the cells propose, on an apply.
	Proposal proof.Proposal
	// Wrote is whether the grid file was written; an apply that would write
	// the bytes already there writes nothing.
	Wrote bool
}

// Prove brings the rulebook's proof grid up to date (M4-12). It loads the
// book and its pairs, builds a job for every tool version of the tested set
// that a binding names, with the config set the tool's plugin generates from
// the book, and plans the run against the grid at proof.Path.
//
// Without Apply it plans, runs no case and writes nothing (cli.commands.1);
// with no tested set it still asks each tool its version, as below, each ask
// journalled under a read run closed at once.
// With Apply it is a report write (architecture §391): under one hold of the
// root lock and the scratch lock, taken before the grid is read and given back
// after it is written, so no other run writes the grid between the read and
// the write, it writes the run's intent, runs the stale cases, joins them with
// the cells kept, and writes the grid as the write path writes a file: the
// bytes it replaces kept, a copy and a step record, the replace, the file read
// again (cli.commands.22), and the close. It writes no history line and no yes
// record.
//
// The tested set is the identity's (S7): a version the machine does not have
// makes its cells not run, a finding, and nothing is installed or guessed. A
// book with no tested set yet is how its first one is found: each tool
// is run at the version the step runner finds on this machine (the settings'
// tool-paths, the grant's path, the tools file), and the grid proposes the set
// from the cells. A cell this machine has no job for, of a tool it does not
// serve or a version it does not run, is kept while its binding is in the
// book: one machine's lack does not erase another machine's evidence.
func Prove(ctx context.Context, p port.Ports, ask ProveAsk) (out Proved, err error) {
	book, dir, err := proveBook(ctx, p, ask.Root, &out)
	if err != nil {
		return out, err
	}
	if !binds(book) {
		out.Word, out.Nothing = model.Done, true
		return out, nil
	}
	pairs, err := proof.LoadPairs(p.Tree, dir, book.Rules)
	if err != nil {
		return out, err
	}
	for _, f := range pairs.Findings {
		out.PairFindings = append(out.PairFindings, f.String())
	}
	served, err := presetPlugins(ctx, p, ask.Root, book.Identity.Tested)
	if err != nil {
		return out, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			err = cerr
		}
	}()
	gen, err := generatePresets(ctx, p, ask.Root, book, served)
	if err != nil {
		return out, err
	}
	release, err := proof.Hold(ctx, p.Lock, ask.Root)
	if errors.Is(err, port.ErrHeld) {
		out.Word, out.Why = model.Busy, err.Error()
		return out, nil
	}
	if err != nil {
		return out, err
	}
	defer func() {
		if rerr := release(); rerr != nil && err == nil {
			err = fmt.Errorf("the locks could not be put back: %w", rerr)
		}
	}()
	versions, err := proveVersions(ctx, p, ask, book, served)
	if err != nil {
		return out, err
	}
	tools, unserved := proveTools(book, served, gen, versions)
	out.Unserved = unserved
	jobs, err := proof.Jobs(book.Rules, pairs.Pairs, tools)
	if err != nil {
		return out, err
	}
	if len(jobs) == 0 {
		out.Word, out.Why = model.NotReady, "no tool the book binds can be run on this machine: "+joinNames(unserved)
		return out, nil
	}
	old, grid, err := proveGridAt(p, ask.Root, out.File)
	if err != nil {
		return out, err
	}
	planned := proof.Plan(jobs, grid.Cells, ask.Force)
	planned.Kept = append(planned.Kept, provedElsewhere(book, jobs, grid.Cells)...)
	for _, j := range planned.Jobs {
		out.Run += len(j.Cases)
	}
	out.Kept = len(planned.Kept)
	if !ask.Apply {
		out.Cells, out.Word = grid.Cells, model.Done
		return out, nil
	}
	w := proveWriting{p: p, ask: ask, book: book, served: served, planned: planned, old: old}
	return w.write(ctx, out)
}

// proveBook reads the rulebook under root, refusing a root with none and a
// book with findings, and sets out.File to the grid's path. The pairs are read
// in the rulebook's own folder, opened as a root of its own, which it returns;
// the grid is read and written by the root and its path there, and the lock
// and the journal are the root's, as for every other write of the rulebook's.
func proveBook(ctx context.Context, p port.Ports, root model.Root, out *Proved) (model.Book, model.Root, error) {
	in, err := readBook(ctx, p, root)
	if err != nil {
		return model.Book{}, "", err
	}
	if !in.hasBook {
		return model.Book{}, "", ErrNoBook
	}
	if n := len(in.rep.Findings); n > 0 {
		return model.Book{}, "", &FindingsError{Count: n}
	}
	out.File = path.Join(in.rep.Dir, proof.Path)
	dir, err := p.Tree.OpenIn(root, in.rep.Dir)
	if err != nil {
		return model.Book{}, "", fmt.Errorf("the rulebook's folder could not be opened: %w", err)
	}
	return in.rep.Book, dir, nil
}

// proveGridAt is the bytes of the grid at file below root, and its cells,
// read as proof.Read reads them: a file that is not there is the empty grid,
// and one that is there is decoded by the contract and held to proof.Validate.
// It is read by the root and the path the write replaces, so the bytes a
// second run compares are the bytes the first one wrote.
func proveGridAt(p port.Ports, root model.Root, file string) ([]byte, model.ProofGrid, error) {
	data, err := p.Tree.Read(root, file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, model.ProofGrid{}, nil
	}
	if err != nil {
		return nil, model.ProofGrid{}, fmt.Errorf("read %s: %w", file, err)
	}
	grid, err := contract.ReadGrid(data, contract.Schemas{Check: p.Schema, Files: p.Assets})
	if err != nil {
		return nil, model.ProofGrid{}, fmt.Errorf("read %s: %w", file, err)
	}
	if err := proof.Validate(grid.Cells); err != nil {
		return nil, model.ProofGrid{}, fmt.Errorf("read %s: %w", file, err)
	}
	return data, grid, nil
}

// proveWriting is an apply of Prove, under the hold Prove took: the plan,
// the book it was made from, the plugins that serve its tools, and the bytes
// of the grid the plan read.
type proveWriting struct {
	p       port.Ports
	ask     ProveAsk
	book    model.Book
	served  map[string]port.Plugin
	planned proof.Planned
	old     []byte
}

// write runs the plan and writes the grid. A plan with nothing to run whose
// grid is the bytes already there is a second run on unchanged inputs: it
// runs no tool, writes nothing and opens no journal run (cli.commands.2).
//
// The close is written on every way out but one, even after a cancel: once
// the copy record is on the journal, a failure leaves the run open, as the
// write path leaves it, so the next command that writes here rolls the grid
// back from the copy (A37). A close that fails is the run's error when it had
// none.
func (w proveWriting) write(ctx context.Context, out Proved) (_ Proved, err error) {
	if out.Run == 0 {
		cells := proof.Join(w.planned.Kept, nil)
		data, err := gridBytes(w.book, w.ask.Engine, cells, &out)
		if err != nil {
			return out, err
		}
		if bytes.Equal(w.old, data) {
			out.Word, out.Why = proveWord(cells)
			return out, nil
		}
	}
	run := w.ask.Run
	if run == "" {
		run = fmt.Sprintf("prove-%d-%s", w.p.Clock.Now().UnixNano(), digest.Hex([]byte(w.ask.Root))[:8])
	}
	if err := proveRecord(ctx, w.p, w.ask, run, model.KindIntent, canon.Object{"write": canon.String(out.File),
		"run": canon.Int(int64(out.Run)), "kept": canon.Int(int64(out.Kept))}); err != nil {
		return out, err
	}
	outcome, open, files := "failed", false, canon.Array{}
	defer func() {
		if open {
			return
		}
		cerr := proveRecord(context.WithoutCancel(ctx), w.p, w.ask, run, model.KindClose,
			canon.Object{"outcome": canon.String(outcome), "file": canon.String(""), "files": files})
		if cerr != nil && err == nil {
			err = cerr
		}
	}()
	r := proveRead{p: w.p, root: w.ask.Root, served: w.served, level: w.ask.Level, note: StartNote(w.p.Journal, w.ask.Root, run, w.ask.Command, w.ask.Engine)}
	ran, err := proof.RunHeld(ctx, w.p, proof.Request{Root: w.ask.Root, Run: run, Engine: w.ask.Engine, Level: w.ask.Level,
		Jobs: w.planned.Jobs, Findings: r.findings, Hint: w.ask.Hint})
	if err != nil {
		return out, err
	}
	cells := proof.Join(w.planned.Kept, ran)
	data, err := gridBytes(w.book, w.ask.Engine, cells, &out)
	if err != nil {
		return out, err
	}
	if !bytes.Equal(w.old, data) {
		files, open, err = w.replace(ctx, run, out.File, data)
		if err != nil {
			return out, err
		}
		out.Wrote = true
	}
	if err := goalHolds(w.p, w.ask.Root, out.File, data); err != nil {
		return out, err
	}
	outcome, open = "done", false
	out.Word, out.Why = proveWord(cells)
	return out, nil
}

// replace is the journalled write of the grid's one file, as the write path
// makes it (architecture 5, step 8): the old bytes kept, the copy and the step
// on the journal before the file is touched, then the replace. open is true
// once the copy record is journalled, so a failure from then on leaves the
// run for recover to roll back; files is the close's list of the file and its
// digests before and after.
func (w proveWriting) replace(ctx context.Context, run, file string, data []byte) (files canon.Array, open bool, err error) {
	before, after := "", digest.Prefixed(data)
	if w.old != nil {
		before = digest.Prefixed(w.old)
	}
	if err := w.p.Journal.Keep(w.ask.Root, run, file, w.old); err != nil {
		return nil, false, fmt.Errorf("the grid before the run could not be kept: %w", err)
	}
	if err := proveRecord(ctx, w.p, w.ask, run, model.KindCopy, canon.Object{"path": canon.String(file),
		"existed": canon.Bool(w.old != nil), "before": canon.String(before)}); err != nil {
		return nil, false, err
	}
	if err := proveRecord(ctx, w.p, w.ask, run, model.KindStep, canon.Object{"path": canon.String(file),
		"op": canon.String("replace"), "after": canon.String(after)}); err != nil {
		return nil, true, err
	}
	if err := w.p.Writer.Replace(w.ask.Root, file, data); err != nil {
		return nil, true, fmt.Errorf("%s could not be written: %w", file, err)
	}
	return canon.Array{canon.Object{"path": canon.String(file), "before": canon.String(before), "after": canon.String(after)}}, true, nil
}

// goalHolds is the goal of the write: the file holds the bytes written, read
// again (cli.commands.22).
func goalHolds(p port.Ports, root model.Root, file string, data []byte) error {
	again, err := p.Tree.Read(root, file)
	if err != nil {
		return fmt.Errorf("%s could not be read again: %w", file, err)
	}
	if !bytes.Equal(again, data) {
		return fmt.Errorf("%s does not hold the grid just written", file)
	}
	return nil
}

// gridBytes is the grid document of cells with the tested set they propose,
// and sets both on out.
func gridBytes(book model.Book, engine string, cells []model.Cell, out *Proved) ([]byte, error) {
	out.Cells = cells
	out.Proposal = proof.ProposeTestedSet(cells, book.Identity.Tested, engine)
	return contract.EncodeGrid(model.ProofGrid{Cells: cells, TestedSet: &out.Proposal.Set})
}

// proveWord is the word a grid of cells ends with: done when every cell passes
// or is reviewed, findings otherwise. Until the proof marks land (M4-11), any
// other cell is a finding, as S23 says.
func proveWord(cells []model.Cell) (model.Word, string) {
	if allProven(cells) {
		return model.Done, ""
	}
	return model.Findings, "a cell failed or was not run"
}

// proveRecord appends one record of the prove run to the journal.
func proveRecord(ctx context.Context, p port.Ports, ask ProveAsk, run, kind string, detail canon.Object) error {
	data, err := canon.Encode(detail, canon.Canonical)
	if err != nil {
		return err
	}
	if err := p.Journal.Append(ctx, ask.Root, model.Record{Run: run, Kind: kind, Command: ask.Command, Engine: ask.Engine, Detail: data}); err != nil {
		return fmt.Errorf("the prove run could not be journalled: %w", err)
	}
	return nil
}

// binds is whether any rule of book has a binding.
func binds(book model.Book) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return len(r.Bindings) > 0 })
}

// allProven is whether every cell passes or is reviewed.
func allProven(cells []model.Cell) bool {
	return !slices.ContainsFunc(cells, func(c model.Cell) bool {
		return c.Result != model.TruthPass && c.Result != model.TruthReviewed
	})
}

// proveVersions is the versions each tool is proved at: the tested set's,
// when the book has one. With none it is, for each tool the book binds and a
// plugin serves, the one version the step runner finds for it on this
// machine, asked as every run asks it: a runner bound in a scratch folder at
// the run level, its version ask journalled under a read run of its own,
// closed when the ask is answered, so a dry run leaves no open run. A tool
// not found at a version its plugin serves, or a level the machine cannot
// reach, has no version, and the tool is unserved.
func proveVersions(ctx context.Context, p port.Ports, ask ProveAsk, book model.Book, served map[string]port.Plugin) (map[string][]string, error) {
	versions := map[string][]string{}
	if t := book.Identity.Tested; t != nil {
		for _, v := range t.Tools {
			versions[v.Name] = append(versions[v.Name], v.Version)
		}
		return versions, nil
	}
	bound := boundTools(book)
	for _, name := range canon.SortedKeys(served) {
		if !bound[name] {
			continue
		}
		v, err := foundVersion(ctx, p, ask, name, served[name])
		if errors.Is(err, port.ErrStepNotReady) || errors.Is(err, port.ErrUnavailable) {
			continue
		}
		if err != nil {
			return nil, err
		}
		versions[name] = []string{v}
	}
	return versions, nil
}

// foundVersion is the version of tool the step runner finds on this machine
// for pl's manifest, its ask journalled under a read run of its own.
func foundVersion(ctx context.Context, p port.Ports, ask ProveAsk, tool string, pl port.Plugin) (_ string, err error) {
	run, err := beginReadRun(ctx, p.Journal, p.Clock, model.ChangeAsk{Root: ask.Root, Command: ask.Command, Engine: ask.Engine}, tool)
	if err != nil {
		return "", err
	}
	defer func() { err = run.end(context.WithoutCancel(ctx), err) }()
	floor := plugin.LevelIsolated
	if ask.Level == model.Sandboxed {
		floor = plugin.LevelSandboxed
	}
	sc, err := p.Sandbox.Prepare(ctx, model.Prepare{Level: ask.Level, Seconds: lintersSeconds})
	if err != nil {
		return "", fmt.Errorf("the scratch folder to find %s in could not be made: %w", tool, err)
	}
	defer func() {
		if rerr := p.Sandbox.Release(sc); rerr != nil && err == nil {
			err = fmt.Errorf("the scratch folder %s was found in could not be released: %w", tool, rerr)
		}
	}()
	steps, err := p.Steps.Bind(ctx, plugin.Scope{Manifest: pl.Manifest(), Root: ask.Root, Scratch: sc, Floor: floor, Note: run.note})
	if err != nil {
		return "", fmt.Errorf("%s could not be found: %w", tool, err)
	}
	return steps.Tool().Version, nil
}

// provedElsewhere is the cells of grid no job of jobs is for, kept as they
// are: a cell of a tool this machine does not serve, or of a version it does
// not run, whose binding the book still has. With a tested set, only a cell of
// a version the set names is kept, as a cell of a version the set dropped is
// no evidence the book counts; a cell of a binding the book dropped goes.
func provedElsewhere(book model.Book, jobs []proof.Job, grid []model.Cell) []model.Cell {
	ran := map[string]bool{}
	for _, j := range jobs {
		ran[j.Tool+"@"+j.Version] = true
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
		if ran[at] || !bindings[c.Binding] || (book.Identity.Tested != nil && !tested[at]) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// boundTools is the tools the book's bindings name.
func boundTools(book model.Book) map[string]bool {
	bound := map[string]bool{}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			bound[b.Tool] = true
		}
	}
	return bound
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
		if m.Preset != nil && len(cfg) > 0 {
			cfgPath = m.Preset.Path
		}
		for _, v := range versions[name] {
			tools = append(tools, proof.Tool{Name: name, Version: v, Adapter: m.Version, Config: cfg, ConfigPath: cfgPath})
		}
	}
	return tools, unserved
}

// joinNames is names, comma-separated, or "none".
func joinNames(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// proveRead is the read of one side of a proof batch: the job's plugin's
// findings read over the fixtures, its steps bound to the batch's scratch
// folder at the run level and journalled under the prove run.
type proveRead struct {
	p      port.Ports
	root   model.Root
	served map[string]port.Plugin
	level  model.Level
	note   func(ctx context.Context, n plugin.Noted) error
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
	if r.level == model.Sandboxed {
		floor = plugin.LevelSandboxed
	}
	steps, err := r.p.Steps.Bind(ctx, plugin.Scope{Manifest: pl.Manifest(), Root: r.root, Scratch: sc, Floor: floor, Note: r.note})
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
		return proof.Side{}, err
	}
	side := proof.Side{ToolVersion: tool, Ran: got.Ran, Findings: got.Findings, Steps: ran}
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
