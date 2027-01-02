package proof

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// ErrLevel is what Run's error matches when the sandbox cannot give the level
// asked: it answered a lower one, or none. The run is refused before the tool
// is called and no cell is written, since a cell proven at a lower level would
// say more than was done.
var ErrLevel = errors.New("the sandbox does not reach the level asked")

// ErrOutput is what Run's error matches when what a side's run gave cannot be
// trusted: a step's output was cut at the cap, the plugin says the tool did not
// run, no step ran it, it failed and the plugin read nothing, or a finding
// named a file outside the folder it ran in. The batch is refused whole
// (gates.plants.1).
var ErrOutput = errors.New("the tool's output is refused")

// ErrNoTrees is a pair of several files for a tool whose plugin takes none.
var ErrNoTrees = errors.New("takes no pair of several files")

// Findings runs one side: the job's tool, through the plugin that serves it,
// over the fixtures placed in sc (their paths relative to sc.Dir), with the
// job's config set, and answers what the read came to. A context imports no
// other (arch.ports.8), so the operation hands it core/plugins' Findings read
// over the Steps port, bound to sc at the job's level, as plugin record
// binds it. An error matching port.ErrStepNotReady says the
// tool is not on this machine: the job's cells are not run, tool missing.
type Findings func(ctx context.Context, j Job, sc model.Scratch, fixtures []string) (Side, error)

// Side is what one side's read came to: the version of the tool the step
// runner found (the plan's tool_version), whether the plugin says the tool ran
// over the fixtures and why not, the findings it read, and every step the read
// ran, which Run holds the side to (held).
type Side struct {
	ToolVersion string
	Ran         bool
	Why         string
	// Blocked says the setting netblock held the side's run, so a tool that
	// did not run may have been stopped by the block.
	Blocked bool
	// SaysRead is whether the plugin says which fixtures its tool read (the
	// feature files-read), and Read is what it said: such a side is counted
	// only when Read holds every fixture sent (unread).
	SaysRead bool
	Read     []string
	Findings []plugin.Finding
	Steps    []plugin.Result
	// LeftOut is the step runner's (port.StepRunner): it is said of a side
	// that is not counted, and of no other.
	LeftOut string
}

// Case is one binding to prove with the pair that proves it.
type Case struct {
	Rule    model.RuleID
	Binding model.Binding
	// Pair is the pair the binding names; the zero Pair for a binding with
	// none.
	Pair Pair
	// Left is a case the run places in no folder and answers no cell for: it
	// is of the job, so its place in the others' folders and keys stands
	// (Narrow).
	Left bool
	// AtBase, for a case whose value a rulebook's line of change gave a rule of
	// its base, is the case as it stands with the value the base has: where the
	// examples do not hold at the changed value, they are run at that one.
	AtBase *AtBase
}

// AtBase is a case and the job that runs it, with the values of a base.
type AtBase struct {
	Job  Job
	Case Case
}

// Job is every case of one tool at one version, read by one plugin.
type Job struct {
	Tool, Version string
	// Adapter is the version of what reads the tool's output, which the
	// cell's adapter field holds: the plugin's, until the grid's format names
	// it so.
	Adapter string
	// Plugin is the digest of the bundle of the plugin that reads the tool's
	// output, as the lock names it: the digest an approval is of and the files
	// must sum to for the plugin to open. An approval binds a digest, not a
	// version, so one version can stand for other bytes once those are
	// approved too; the version alone (Adapter) would keep a cell read by a
	// plugin no longer there. Empty is no plugin known.
	Plugin model.Digest
	// Config is the config set, mirrored into every folder, and ConfigPath
	// the path of the file the run is told to read inside it, or "" for a
	// run that names none.
	Config     []model.File
	ConfigPath string
	// Trees is whether the job's plugin takes a side of several files: a case
	// of a pair of trees in a job without it is not run, tool failed, and said
	// to Failed, as one file of a tree would prove nothing.
	Trees bool
	Cases []Case
	// Engine is how the job is judged, as its cells are keyed: prove gives
	// Judging. Level is the proof level it is run at, isolated or sandboxed.
	// Both are of the run, not of the tool: Inputs holds them, so a cell is
	// stale under another way of judging or another level. The caller plans and
	// runs with one Engine. A job
	// at Sandboxed is run there under a Request of a lower level, and a job of
	// gragas itself is Isolated under every Request; any other is
	// run at the Request's, so no cell is keyed by a level it was not run at.
	Engine string
	Level  model.Level
	// Checkers is the digest of the checker code each case's binding names,
	// by the checker's name (CheckerCode): the name is in the binding, and the
	// code it stands for is here, so a cell is stale once that code changes.
	// A checker missing from it is keyed as no code.
	Checkers map[string]model.Digest
	// Switches are the boolean options the config binds one way, by name: what a
	// fail may be
	// told apart by. None is a tool with no such options.
	Switches []string
	// Both are the options bound true by one rule and false by another, which are
	// never switched.
	Both []string
	// Resolve, when not the zero Link, is the folder the tool finds what the
	// config imports in, linked into every folder of the job. Resolved is
	// what stands for it in each cell's key: the packages found there, each
	// as name and version. A job with a link and nothing to key it by is not
	// run by RunHeld (ErrResolveUnkeyed). Nothing else in the folder is keyed:
	// a change to a package those pull in, or to a file by hand, stales no
	// cell.
	Resolve  model.Link
	Resolved []string
}

// Request is what Run is asked: the root, the level, the limits, the jobs and
// the read of a side.
type Request struct {
	Root model.Root
	// Run is the id of the run, which a step the step runner refuses is
	// journalled under, and Engine the version that writes the
	// record. A Run that is empty is made from the clock and the tool.
	Run, Engine string
	// Say hides listed names in the messages of the run that are cut; nil
	// cuts them as they are.
	Say       Say
	Level     model.Level
	Seconds   int
	MemoryMiB int
	Jobs      []Job
	Findings  Findings
	// Rows reads the line of an example whose binding a recorded run shows. With none, no such case is run.
	Rows RecordedRows
	// Systems is what a judge of a run's steps is given. With none, no pair of such a judge is counted.
	Systems *RunSystems
	// Switched, when not nil, writes a job's config with options off.
	Switched Switched
	// Hint, when not nil, is given the sandbox's own line, once, when a sandboxed
	// run finds none (the cell is then not run, sandbox missing). It is shown
	// to a person and never read by Run, and it is not put in a cell, which
	// holds no host path (S57).
	Hint func(line string)
	// Judged, when not nil, is told each time cases of a job are judged, with
	// how many: a work event a progress line redraws on, never a timer
	// (cli.commands.13). Over a run the counts add up to every case asked.
	Judged func(j Job, n int)
	// Failed, when not nil, is told of a job whose run cannot be counted
	// (ErrOutput), once a job: the batch's cases are then not run, tool
	// failed, and the run goes on. With none, that error ends the run.
	Failed func(j Job, err error)
	// Limited, when not nil, is told of a job a side of which a limit ended,
	// where the run names the block as what may be why (port.ErrMayBeTheBlock),
	// once a text. The cell, limit hit, holds no words, and the run goes on.
	Limited func(j Job, err error)
	// Named, when set, hears of a case that a further bad example failed. The
	// error names that file, which a cell cannot.
	Named func(j Job, err error)
	// Resolve, when not the zero Link, is linked into every scratch folder
	// the run makes, as the folder the tool finds its plugins in, for a job
	// that names none of its own. The zero Link links none. No cell's key
	// holds anything of this folder, so only a run that writes no grid, Run,
	// may carry one: RunHeld refuses it (ErrResolveUnkeyed). A grid-writing
	// run links a folder through Job.Resolve, keyed by Job.Resolved.
	Resolve model.Link
}

// ErrResolveUnkeyed is what RunHeld's error matches when its Request carries a
// Resolve link of its own, or a job with a link and nothing to key it by. The
// cells RunHeld makes are written to a grid and kept as proven, so a cell
// proven with other packages in such a folder would be kept. It is refused
// before any scratch folder is made.
var ErrResolveUnkeyed = errors.New("nothing in a cell's key stands for what a linked resolve-from folder holds, so such a run writes no grid")

// Run runs every case's pair and judges each: the good example must draw no
// finding of the binding's key at the placed path, and the bad one must draw
// one. It takes the root lock, so another proof run of the root ends it with
// an error matching port.ErrHeld, and gives it back on every path. Each
// scratch folder it runs in holds its own lock while it is in use
// (port.Sandbox), so runs of other roots never wait on it. A tool that is not on this machine, or is at another version than the
// job's, makes that job's cells not run, tool missing, and the run goes on.
// The examples of a job are read in two reads at most per batch, one for the
// good side and one for the bad, and a batch is split only where two cells
// place a file at one path.
//
// The tool's exit code is not the verdict, and the tool's text never runs: the
// examples are placed as bytes, and only the findings' key and path decide.
func Run(ctx context.Context, ports port.Ports, req Request) (cells []model.Cell, err error) {
	if err := asked(req.Level); err != nil {
		return nil, err
	}
	release, err := Hold(ctx, ports.Lock, req.Root)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, release()) }()
	return runJobs(ctx, ports, req)
}

// RunHeld is Run for a caller that holds both locks already, by Hold: prove
// keeps one hold across the grid's read, the plan, the run and the grid's
// write, so no other run writes the grid between them. It takes and gives
// back no lock. A link that no key stands for is refused, ErrResolveUnkeyed,
// before any folder is made.
func RunHeld(ctx context.Context, ports port.Ports, req Request) (cells []model.Cell, err error) {
	unkeyed := func(j Job) bool { return j.Resolve != (model.Link{}) && len(j.Resolved) == 0 }
	if req.Resolve != (model.Link{}) || slices.ContainsFunc(req.Jobs, unkeyed) {
		return nil, ErrResolveUnkeyed
	}
	return runJobs(ctx, ports, req)
}

// runJobs runs the jobs of req under the locks its caller holds.
func runJobs(ctx context.Context, ports port.Ports, req Request) (cells []model.Cell, err error) {
	if err := asked(req.Level); err != nil {
		return nil, err
	}
	req.Hint = once(req.Hint)
	for _, j := range req.Jobs {
		switch {
		case j.Tool == Program:
			j.Level = model.Isolated // gragas starts no program, so there is none to hold in a sandbox
		case j.Level != model.Sandboxed:
			j.Level = req.Level
		}
		got, jerr := runJob(ctx, ports, req, j)
		if jerr != nil {
			return nil, fmt.Errorf("%s %s: %w", j.Tool, j.Version, jerr)
		}
		cells = append(cells, got...)
	}
	return cells, nil
}

// asked refuses a level a proof is not run at.
func asked(l model.Level) error {
	if l != model.Isolated && l != model.Sandboxed {
		return fmt.Errorf("%w: %q is neither isolated nor sandboxed", ErrLevel, l)
	}
	return nil
}

// once is hint, given at most one call.
func once(hint func(string)) func(string) {
	if hint == nil {
		return nil
	}
	done := false
	return func(s string) {
		if !done {
			done = true
			hint(s)
		}
	}
}

// Hold takes the root lock and answers the call that puts it back. Another
// run that holds it is an error matching port.ErrHeld, and nothing is left
// held. No lock is taken for the scratch folders: each holds its own while
// it is in use (port.Sandbox).
func Hold(ctx context.Context, l port.Lock, root model.Root) (func() error, error) {
	r, err := l.Take(ctx, root, model.RootLock)
	if err != nil {
		return nil, fmt.Errorf("the root lock could not be taken: %w", err)
	}
	return func() error { return l.Release(r) }, nil
}

// placed is a case with the folders it is run in.
type placed struct {
	c  Case
	pl Placement
}

// runJob answers the cells of one job, in the order of its cases.
func runJob(ctx context.Context, ports port.Ports, req Request, j Job) ([]model.Cell, error) {
	if err := checkConfigPath(req.Say, j); err != nil {
		return nil, err
	}
	todo, at, unplaced, err := placements(req.Say, j, req.Resolve)
	if err != nil {
		return nil, err
	}
	cells := make([]model.Cell, len(j.Cases))
	others := 0
	for i, c := range j.Cases {
		cells[i] = cellOf(j, c, "", "")
		why := unplaced[i]
		switch {
		case c.Left:
			continue
		case c.Binding.Rung == model.MaxRung:
			cells[i].Result = model.TruthReviewed
		case c.Binding.PairPath == "":
			cells[i].Result, cells[i].Reason = model.TruthNotRun, model.ReasonNoPair
		case why != nil:
			cells[i].Result, cells[i].Reason = model.TruthNotRun, model.ReasonToolFailed
			if req.Failed != nil {
				req.Failed(j, ofCase(placed{c: c}, why))
			}
		default:
			continue
		}
		others++
	}
	req.judged(j, others)
	if len(todo) > 0 {
		// A plugin is asked for one target, so each target's cases are run by
		// themselves: what one ask found, or why it did not run, is no other's.
		for _, t := range targetsOf(todo) {
			one := t.job(j)
			results, err := runBatches(ctx, ports, req, one, t.todo)
			if err != nil {
				return nil, err
			}
			for k, i := range t.at {
				cells[at[i]].Result, cells[at[i]].Reason = results[k].truth, results[k].reason
				cells[at[i]].Reached = reached(j, results[k].truth)
			}
		}
	}
	made := cells[:0]
	for i, c := range j.Cases {
		if !c.Left {
			made = append(made, cells[i])
		}
	}
	return made, nil
}

// ofTarget is the cases of one target that a job places, with each one's index
// among all the job places.
type ofTarget struct {
	target model.TargetType
	todo   []placed
	at     []int
}

// targetsOf parts todo by the target its bindings name, in the order each
// target is first met.
func targetsOf(todo []placed) []ofTarget {
	var out []ofTarget
	for i, p := range todo {
		k := slices.IndexFunc(out, func(t ofTarget) bool { return t.target == p.c.Binding.Target })
		if k < 0 {
			k, out = len(out), append(out, ofTarget{target: p.c.Binding.Target})
		}
		out[k].todo, out[k].at = append(out[k].todo, p), append(out[k].at, i)
	}
	return out
}

// job is j with the cases of t's target alone: what a read of a side, and a
// fault of it, are told of. No cell is keyed by it.
func (t ofTarget) job(j Job) Job {
	j.Cases = slices.DeleteFunc(slices.Clone(j.Cases), func(c Case) bool { return c.Binding.Target != t.target })
	return j
}

// placements is the cases of j that a run places in folders, in the order of
// the cases, with each one's index in j, and why each case that has a pair to
// place and cannot be placed cannot, by its index. link is the folder linked
// for a job that names none.
func placements(say Say, j Job, link model.Link) (todo []placed, at []int, unplaced map[int]error, err error) {
	unplaced = map[int]error{}
	for i, c := range j.Cases {
		if !Places(c) {
			continue
		}
		if c.Pair.Tree() && !j.Trees {
			unplaced[i] = fmt.Errorf("the plugin of %s %w, so the pair is not run", j.Tool, ErrNoTrees)
			continue
		}
		pl, err := Place(say, c.Pair, c.Binding, j.Config)
		if err == nil {
			err = overLink(say, pl, j.Config, cmp.Or(j.Resolve, link))
		}
		if errors.Is(err, ErrPlaced) {
			unplaced[i] = err
			continue
		}
		if err != nil {
			return nil, nil, nil, err
		}
		todo, at = append(todo, placed{c, pl}), append(at, i)
	}
	return todo, at, unplaced, nil
}

// cellOf is the cell of c under j, with the result and reason given, and the
// tool and the inputs it is proven on, which a later Plan compares.
func cellOf(j Job, c Case, r model.Truth, why model.Reason) model.Cell {
	return model.Cell{
		Binding:     BindingText(c.Binding.Ref(c.Rule)),
		ToolVersion: j.Version,
		Tool:        j.Tool,
		Inputs:      Inputs(j, c),
		Result:      r,
		Rung:        int(c.Binding.Rung),
		Level:       model.RunPair,
		Adapter:     j.Adapter,
		Reason:      why,
	}
}

// reached is the proof level a case's run reached: the level of its job, for a
// case that ran to a pass or a fail, since prepare refuses a scratch that
// reached any other; and none for a case not run, which reached no level.
func reached(j Job, r model.Truth) model.ProofLevel {
	if r == model.TruthPass || r == model.TruthFail {
		return model.ProofLevel(j.Level)
	}
	return ""
}

// verdict is what a case came to.
type verdict struct {
	truth  model.Truth
	reason model.Reason
	// why says more of a fail, "" where there is nothing to add.
	why string
}

// runBatches runs the cases in as few batches as their paths allow and
// answers each case's verdict, in the order given. A tool found missing, or at
// another version, on either side makes every later batch tool missing with
// nothing run, and so does a tool found at fault itself (alone), tool failed.
func runBatches(ctx context.Context, ports port.Ports, req Request, j Job, todo []placed) ([]verdict, error) {
	out := make([]verdict, len(todo))
	req.Failed, req.Limited = onceEach(req.Failed), onceEach(req.Limited)
	var all model.Reason // why every later case is not run, once it is known
	for _, idx := range batchesOf(todo) {
		// The groups are made of every case, so a group that runs is the
		// folder a run of the whole job makes; one of cases all left out is
		// not run.
		if !slices.ContainsFunc(idx, func(i int) bool { return !todo[i].c.Left }) {
			continue
		}
		batch := make([]placed, len(idx))
		for k, i := range idx {
			batch[k] = todo[i]
		}
		var got []verdict
		if all == "" {
			var err error
			if got, all, err = runBatch(ctx, ports, req, j, batch); err != nil {
				return nil, err
			}
		}
		for k, i := range idx {
			if got == nil {
				out[i] = verdict{truth: model.TruthNotRun, reason: all}
			} else {
				out[i] = got[k]
			}
		}
		req.judged(j, kept(batch))
	}
	return out, nil
}

// kept is how many cases of batch are not left out.
func kept(batch []placed) int {
	n := 0
	for _, p := range batch {
		if !p.c.Left {
			n++
		}
	}
	return n
}

// onceEach is tell, told each text once.
func onceEach(tell func(Job, error)) func(Job, error) {
	if tell == nil {
		return nil
	}
	told := map[string]bool{}
	return func(j Job, err error) {
		if !told[err.Error()] {
			told[err.Error()] = true
			tell(j, err)
		}
	}
}

// sides is what both sides of a batch gave: what was found, or why the batch
// was not run, and for a tool failed the fault.
type sides struct {
	good, bad []found
	why       model.Reason
	fault     error
}

// runSides runs the good side of a batch and then the bad. A side that cannot
// be counted is an error, or, where Failed is set, the batch's fault.
func runSides(ctx context.Context, ports port.Ports, req Request, j Job, batch []placed) (out sides, err error) {
	out.good, out.why, err = runSide(ctx, ports, req, j, batch, func(p placed) []model.File { return p.pl.Good })
	if err == nil && out.why != model.ReasonSandboxMissing && out.why != model.ReasonToolMissing {
		var why model.Reason
		out.bad, why, err = runSide(ctx, ports, req, j, batch, func(p placed) []model.File { return p.pl.Bad })
		out.why = firstWhy(out.why, why)
	}
	if req.Failed != nil && errors.Is(err, ErrOutput) {
		return sides{why: model.ReasonToolFailed, fault: err}, nil
	}
	return out, err
}

// verdicts judges each case of a batch on what its sides gave.
func (s sides) verdicts(batch []placed) []verdict {
	out := make([]verdict, len(batch))
	for k := range batch {
		out[k] = judge(batch[k].c.Binding, batch[k].c.Pair.Tree(), s.good, s.bad, s.why)
	}
	return out
}

// runBatch is the verdicts of one batch, and why every later case is not run,
// "" while the tool runs. A batch of several that the tool did not run over is
// run again a case at a time, since one faulty example fails them all.
func runBatch(ctx context.Context, ports port.Ports, req Request, j Job, batch []placed) ([]verdict, model.Reason, error) {
	got, err := runSides(ctx, ports, req, j, batch)
	switch {
	case err != nil:
		return nil, "", err
	case got.fault != nil && len(batch) > 1:
		return alone(ctx, ports, req, j, batch, got.fault)
	case got.fault != nil:
		req.Failed(j, ofCase(batch[0], got.fault))
	case got.why == model.ReasonToolMissing:
		return got.verdicts(batch), got.why, nil
	}
	out, err := settled(ctx, ports, req, j, batch, got)
	return out, "", err
}

// toolAtFault is how many cases run alone, from the first, must each fail as
// their batch did for the tool itself to be at fault.
const toolAtFault = 3

// alone runs each case of a batch that the tool did not run over, once, by
// itself. Where the first toolAtFault all fail in the batch's words, no more
// is run and the whole job's cases from here are tool failed.
func alone(ctx context.Context, ports port.Ports, req Request, j Job, batch []placed, whole error) ([]verdict, model.Reason, error) {
	out := make([]verdict, 0, len(batch))
	var faults []error
	same := 0
	for k, p := range batch {
		got, err := runSides(ctx, ports, req, j, batch[k:k+1])
		if err != nil {
			return nil, "", err
		}
		vs, err := settled(ctx, ports, req, j, batch[k:k+1], got)
		if err != nil {
			return nil, "", err
		}
		out = append(out, vs...)
		if got.fault != nil {
			faults = append(faults, ofCase(p, got.fault))
			if errors.Is(got.fault, whole) {
				same++
			}
		}
		if same == toolAtFault && k == toolAtFault-1 {
			req.Failed(j, whole)
			return filled(out, len(batch), model.ReasonToolFailed), model.ReasonToolFailed, nil
		}
		if got.why == model.ReasonToolMissing {
			return filled(out, len(batch), got.why), got.why, nil
		}
	}
	for _, f := range faults {
		req.Failed(j, f)
	}
	return out, "", nil
}

// filled is out made up to n verdicts with cases not run for the reason why.
func filled(out []verdict, n int, why model.Reason) []verdict {
	for len(out) < n {
		out = append(out, verdict{truth: model.TruthNotRun, reason: why})
	}
	return out
}

// CaseError is the fault of one case, as Request.Failed is told it: a caller
// finds the case by its rule and pair, never by the text.
type CaseError struct {
	Rule model.RuleID
	// Pair is the pair's number.
	Pair int
	Err  error
}

func (e *CaseError) Error() string { return fmt.Sprintf("%s pair %d: %v", e.Rule, e.Pair, e.Err) }

func (e *CaseError) Unwrap() error { return e.Err }

// ofCase is err as the fault of the pair of p.
func ofCase(p placed, err error) error {
	return &CaseError{Rule: p.c.Rule, Pair: p.c.Pair.Number, Err: err}
}

// judged tells Judged that n cases of j were judged, when it is set and n is
// not 0.
func (r Request) judged(j Job, n int) {
	if r.Judged != nil && n > 0 {
		r.Judged(j, n)
	}
}

func firstWhy(a, b model.Reason) model.Reason {
	if a != "" {
		return a
	}
	return b
}

// mostFolders is the most folders the files of one batch lie in: a tool may
// take one folder a run, and a plan holds a bounded number of steps.
const mostFolders = 16

// batchesOf groups the indexes of cases so that no group holds two targets, or places two files at
// one path, at paths that differ in their extension alone, or one inside
// another, or lies in more than mostFolders folders: of src/a.ts and
// src/a.tsx a TypeScript project takes one, and a tool that cannot read the
// other faults the group, whose cases then each run alone. A
// case that alone lies in more is a group of its own, and so is a case of a
// pair of trees: its other files are there for its own entry, and would be in
// reach of another pair's. A case gragas judges itself is one too.
func batchesOf(todo []placed) [][]int {
	var groups [][]int
	var used, folders []map[string]bool
	alone := map[int]bool{}
	for i, p := range todo {
		at, in := p.c.Binding.PairPath, foldersOf(p)
		g := 0
		if p.c.Pair.Tree() || p.c.Binding.Tool == Program {
			g, alone[len(groups)] = len(groups), true
		}
		for ; g < len(groups); g++ {
			if !alone[g] && todo[groups[g][0]].c.Binding.Target == p.c.Binding.Target && !crowded(used[g], at) && joined(folders[g], in) <= mostFolders {
				break
			}
		}
		if g == len(groups) {
			groups, used, folders = append(groups, nil), append(used, map[string]bool{}), append(folders, map[string]bool{})
		}
		groups[g] = append(groups[g], i)
		used[g][at] = true
		for f := range in {
			folders[g][f] = true
		}
	}
	return groups
}

// foldersOf is the folders the files of either side of p lie in.
func foldersOf(p placed) map[string]bool {
	out := map[string]bool{}
	for _, f := range slices.Concat(p.pl.Good, p.pl.Bad) {
		out[path.Dir(f.Path)] = true
	}
	return out
}

// joined is how many folders a and b are together.
func joined(a, b map[string]bool) int {
	n := len(a)
	for f := range b {
		if !a[f] {
			n++
		}
	}
	return n
}

// crowded is whether at is a path of used but for its extension, or above or
// below one.
func crowded(used map[string]bool, at string) bool {
	for u := range used {
		if stem(u) == stem(at) || strings.HasPrefix(u, at+"/") || strings.HasPrefix(at, u+"/") {
			return true
		}
	}
	return false
}

// stem is at less its extension, and less the .d of a declaration file.
func stem(at string) string {
	return strings.TrimSuffix(strings.TrimSuffix(at, path.Ext(at)), ".d")
}

// found is one diagnostic of a side, its path made relative to the folder.
type found struct{ key, path string }

// runSide runs one side of a batch in a prepared folder and answers what the
// tool found, as relative paths, or the reason it was not run. The folder is
// released on every path. A side gragas judges itself needs no folder.
func runSide(ctx context.Context, ports port.Ports, req Request, j Job, batch []placed, files func(placed) []model.File) (_ []found, _ model.Reason, err error) {
	if j.Tool == Program {
		return recordedSide(req, j, batch[0].c, files(batch[0]))
	}
	fixtures := fixturesOf(j, batch, files)
	sc, err := prepare(ctx, ports.Sandbox, req, j, fixtures)
	if gone, ok := errors.AsType[*sandboxGone](err); ok {
		if req.Hint != nil {
			req.Hint(gone.err.Error())
		}
		return nil, model.ReasonSandboxMissing, nil
	}
	if err != nil {
		return nil, "", err
	}
	defer func() {
		if rerr := ports.Sandbox.Release(sc); rerr != nil {
			err = errors.Join(err, fmt.Errorf("the scratch folder could not be removed: %w", rerr))
		}
	}()
	paths := make([]string, len(fixtures))
	for i, f := range fixtures {
		paths[i] = f.Path
	}
	side, err := req.Findings(ctx, j, sc, paths)
	if errors.Is(err, port.ErrStepNotReady) {
		return nil, model.ReasonToolMissing, nil
	}
	if errors.Is(err, port.ErrRefused) {
		if jerr := journalRefused(ports, req, j, err); jerr != nil {
			err = errors.Join(err, jerr)
		}
	}
	if _, ok := errors.AsType[*plugin.PlacedFixtureError](err); ok {
		return nil, "", uncounted("%v", err)
	}
	var limit interface{ NotRun() (string, bool) }
	if errors.As(err, &limit) {
		if _, ok := limit.NotRun(); ok {
			req.limited(j, err)
			return nil, model.ReasonLimitHit, nil
		}
	}
	if err != nil {
		return nil, "", err
	}
	if side.ToolVersion != j.Version {
		return nil, model.ReasonToolMissing, nil
	}
	// The scratch folder's name says nothing to the reader of what the tool
	// said, and takes up the room its own words need.
	side.Why = strings.ReplaceAll(side.Why, sc.Dir+"/", "")
	if err := held(req.Say, side); err != nil {
		return nil, "", leftOutSaid(err, side.LeftOut)
	}
	if err := unread(side, paths); err != nil {
		return nil, "", leftOutSaid(err, side.LeftOut)
	}
	got, err := within(req.Say, sc, side.Findings)
	return got, "", err
}

// limited tells Limited of err, which ended a side of j at a limit, where it
// names the block.
func (r Request) limited(j Job, err error) {
	if r.Limited != nil && errors.Is(err, port.ErrMayBeTheBlock) {
		r.Limited(j, err)
	}
}

// sandboxGone is a sandboxed run that found no sandbox on the machine: the
// cell is not run, sandbox missing, and Run goes on. The answer is told by
// errors.Is(port.ErrUnavailable); the text is only the line a person is shown.
type sandboxGone struct{ err error }

func (g *sandboxGone) Error() string { return g.err.Error() }
func (g *sandboxGone) Unwrap() error { return g.err }

// uncountedError is a side's run that cannot be counted, in two texts: the
// one two faults are compared by, as the run made it, and the one said, with
// listed names hidden. The first never leaves the value.
type uncountedError struct{ compared, said string }

func (e uncountedError) Error() string { return ErrOutput.Error() + ": " + e.said }

// Is says that two runs failed the same way, by the compared text alone: what
// the names list holds changes no run.
func (e uncountedError) Is(target error) bool {
	other, ok := target.(uncountedError)
	return ok && other.compared == e.compared
}

// Unwrap makes every one match ErrOutput.
func (uncountedError) Unwrap() error { return ErrOutput }

func uncounted(format string, args ...any) error {
	why := fmt.Sprintf(format, args...)
	return uncountedError{compared: why, said: why}
}

// leftOutSaid is err with leftOut said after it, in the said text alone: which
// folders a machine leaves out changes no run, as with the names list.
func leftOutSaid(err error, leftOut string) error {
	if u, ok := errors.AsType[uncountedError](err); ok {
		u.said += leftOut
		return u
	}
	return err
}

// held says whether the side can be counted, or refuses the batch (ErrOutput).
// It holds only what is free of format (gates.plants.1): which of the tool's
// codes mean it ran, and which of its findings are its own failure, are the
// plugin's to say, in Ran. A side is refused when a step's output was cut at
// the cap, when the plugin says the tool did not run, when no step ran the
// tool, and when a run exited non-zero and the plugin read nothing, since a
// crash and a rejected config print no finding and exit non-zero. Only a
// finding that names a file counts as read: within leaves the others out, so a
// crash the plugin reads as one pathless finding would otherwise count as clean.
func held(say Say, s Side) error {
	may := ""
	if s.Blocked {
		may = "; " + model.MayBeTheBlock
	}
	for _, r := range s.Steps {
		if r.Cut != nil && *r.Cut {
			return uncounted("step %d of round %d printed more than the cap, so the run is not counted%s", r.Step, r.Round, may)
		}
	}
	if !s.Ran {
		const why = "the plugin says the tool did not run over the examples: "
		return uncountedError{compared: why + compared(s.Why) + may, said: why + quoted(say, s.Why) + may}
	}
	read := slices.ContainsFunc(s.Findings, func(f plugin.Finding) bool { return f.Path != nil })
	ran := false
	for _, r := range s.Steps {
		if r.Kind != plugin.KindRun {
			continue
		}
		ran = true
		if r.Exit != nil && *r.Exit != 0 && !read {
			return uncounted("the tool exited %d and the plugin read no finding that names a file, so it did not say clean%s", *r.Exit, may)
		}
	}
	if !ran {
		return uncounted("the plugin's read ran no step of the tool, so it did not say clean")
	}
	return nil
}

// mostQuoted is how many characters of what a plugin said are taken.
const mostQuoted = 400

// compared is what a plugin said of a run that did not happen, as two such runs
// are told apart by it. Which cases run alone goes by it, so it changes with
// Judging alone. No message holds it.
func compared(why string) string {
	if runes := []rune(why); len(runes) > mostQuoted {
		return plugin.Shown(string(runes[:mostQuoted])) + quotedMark()
	}
	return plugin.Shown(why)
}

// quotedMark ends a text cut at mostQuoted.
func quotedMark() string { return fmt.Sprintf("... (cut at %d characters)", mostQuoted) }

// quoted is what a plugin said of a run that did not happen, as a screen may
// print it, cut between two words within mostQuoted characters.
func quoted(say Say, why string) string {
	if say != nil && utf8.RuneCountInString(why) > mostQuoted {
		why = say(why)
	}
	n := 0
	// by the index of the text itself: a byte that is no UTF-8 is one of it
	for at := range why {
		if n == mostQuoted {
			return plugin.Shown(model.CutWords(why, at, "")) + quotedMark()
		}
		n++
	}
	return plugin.Shown(why)
}

// unreadNamed is how many of the files a tool did not read a refusal names.
const unreadNamed = 5

// unread refuses the side (ErrOutput) whose plugin says which files its tool
// read and does not name every fixture sent: a file passed over reports
// nothing, which reads as clean. A plugin that does not say is not held.
func unread(s Side, sent []string) error {
	if !s.SaysRead {
		return nil
	}
	read := make(map[string]bool, len(s.Read))
	for _, f := range s.Read {
		read[f] = true
	}
	var missed []string
	for _, f := range sent {
		if !read[f] {
			missed = append(missed, plugin.Shown(f))
		}
	}
	if len(missed) == 0 {
		return nil
	}
	named := strings.Join(missed[:min(len(missed), unreadNamed)], ", ")
	if more := len(missed) - unreadNamed; more > 0 {
		named += fmt.Sprintf(" and %d more", more)
	}
	return uncounted("the tool did not read %s", named)
}

// fixturesOf is the files of one side of a batch, those of the config set left
// out: they are mirrored into the folder as the config, once.
func fixturesOf(j Job, batch []placed, files func(placed) []model.File) []model.File {
	isConfig := map[string]bool{}
	for _, f := range j.Config {
		isConfig[f.Path] = true
	}
	var fixtures []model.File
	for _, p := range batch {
		for _, f := range files(p) {
			if !isConfig[f.Path] {
				fixtures = append(fixtures, f)
			}
		}
	}
	return fixtures
}

// prepare makes the folder of one side and refuses a level lower than the job's.
func prepare(ctx context.Context, sb port.Sandbox, req Request, j Job, fixtures []model.File) (model.Scratch, error) {
	sc, err := sb.Prepare(ctx, model.Prepare{Level: j.Level, Fixtures: fixtures, Config: j.Config, Seconds: req.Seconds, MemoryMiB: req.MemoryMiB, Resolve: cmp.Or(j.Resolve, req.Resolve)})
	if errors.Is(err, port.ErrUnavailable) {
		if j.Level == model.Sandboxed {
			return model.Scratch{}, &sandboxGone{err}
		}
		return model.Scratch{}, fmt.Errorf("%w: %w", ErrLevel, err)
	}
	if err != nil {
		return model.Scratch{}, err
	}
	if sc.Level != j.Level {
		rerr := sb.Release(sc)
		return model.Scratch{}, errors.Join(fmt.Errorf("%w: %s was asked and %s was reached", ErrLevel, j.Level, sc.Level), rerr)
	}
	return sc, nil
}

// Unplaced takes the name of the scratch folder sc out of a text, since it
// differs from run to run: a path in the folder is said from the folder on. A
// file's fault on Windows names the folder with that system's separator.
func Unplaced(sc model.Scratch) func(text string) string {
	var pairs []string
	for _, dir := range []string{sc.Dir, sc.Made} {
		if dir != "" {
			back := strings.ReplaceAll(dir, "/", `\`)
			pairs = append(pairs, dir+"/", "", back+`\`, "", dir, "the scratch folder", back, "the scratch folder")
		}
	}
	return strings.NewReplacer(pairs...).Replace
}

// within makes each finding's path relative to dir. A path that is not
// inside dir, or climbs out of it, refuses the whole output. A finding that
// names no file is left out: it flags no binding, which names a path, and it
// names nothing outside the folder.
//
// A backslash in dir or in a path is read as a slash, on every system: a tool
// may print either, and no fixture's name holds one.
//
// The folder's own prefix is cut first, in whatever spelling dir has, so a
// finding inside a folder on a drive is read inside it. What is left after the
// prefix, and any path without it, goes through Confine, which refuses a climb,
// a drive letter and a rooted path on every system.
func within(say Say, sc model.Scratch, fs []plugin.Finding) ([]found, error) {
	dir := strings.ReplaceAll(sc.Dir, `\`, "/")
	unplaced := Unplaced(sc)
	out := make([]found, 0, len(fs))
	for _, d := range fs {
		if d.Path == nil {
			continue
		}
		p := strings.ReplaceAll(*d.Path, `\`, "/")
		// The refusal alone is said without the folder's name: the path itself
		// is judged as it came.
		said := *d.Path
		if u := unplaced(p); u != p {
			said = cmp.Or(u, "the scratch folder")
		}
		rel, under := strings.CutPrefix(p, dir+"/")
		if under = under && dir != ""; under {
			p = rel
		}
		// Without the folder's prefix, a path that starts at a root or names a
		// drive is said to be outside the folder, the folder itself included.
		first, _, _ := strings.Cut(p, "/")
		rooted := !under && (strings.HasPrefix(p, "/") || strings.Contains(first, ":"))
		p = strings.TrimPrefix(p, "./")
		if err := Confine(p); err != nil {
			if rooted {
				return nil, fmt.Errorf("%w: a finding names %s, outside the folder", ErrOutput, clip(say, said))
			}
			return nil, fmt.Errorf("%w: a finding names %s: %w", ErrOutput, clip(say, said), err)
		}
		out = append(out, found{key: d.Key, path: p})
	}
	return out, nil
}

// checkConfigPath refuses a config path the tool would be told to load that is
// not a clean path inside the folder, or that names no file of the config set:
// a config file is code for most tools, so it is never a path of the caller's
// own making.
func checkConfigPath(say Say, j Job) error {
	if j.ConfigPath == "" {
		return nil
	}
	if err := Confine(j.ConfigPath); err != nil {
		return fmt.Errorf("%w: the config path %s", err, clip(say, j.ConfigPath))
	}
	for _, f := range j.Config {
		if f.Path == j.ConfigPath {
			return nil
		}
	}
	return fmt.Errorf("%w: the config path %s names no file of the config set", ErrPath, clip(say, j.ConfigPath))
}

// journalRefused records a step the step runner refused before it started: a
// memory limit the platform cannot judge, or limits the process library will
// not hold. The refusal writes no file, so the run is begun in the file
// journal with its word, refused, in its extra (ruling 1), and ended done at
// once. The extra names the tool and its version and carries the refusal's
// own text as observed, so a person who finds the run listed can read why.
// The refusal ends the run, and it is the only run the refusal makes.
func journalRefused(ports port.Ports, req Request, j Job, refusal error) error {
	run := req.Run
	if run == "" {
		run = fmt.Sprintf("prove-%d-%s", ports.Clock.Now().UnixNano(), digest.Hex([]byte(j.Tool + " " + j.Version))[:8])
	}
	// the same keys and canonical form as apply.ExtraBytes, which a layer
	// below this one may not import
	o := canon.Object{"command": canon.String("prove"), "word": canon.String("refused"),
		"detail": canon.Object{"outcome": canon.String("refused"), "cause": canon.String("tool refused"), "tool": canon.String(j.Tool),
			"version": canon.String(j.Version), "why": canon.String(fmt.Sprint(refusal))}}
	if req.Engine != "" {
		o["engine"] = canon.String(req.Engine)
	}
	extra, err := canon.Encode(o, canon.Canonical)
	if err != nil {
		return fmt.Errorf("encode the refusal: %w", err)
	}
	ch, err := ports.FileJournal.Begin(req.Root, run, extra)
	if err != nil {
		return fmt.Errorf("the refusal could not be journalled: %w", err)
	}
	if err := ch.Done(); err != nil {
		return fmt.Errorf("the refusal could not be journalled: %w", err)
	}
	return nil
}
