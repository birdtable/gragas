package coreapi

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ErrProveTargets is a job whose bindings name more than one target: a
// plugin's read over fixtures is asked for one target, so the job is refused
// whole rather than read under a target some of its examples are not.
var ErrProveTargets = errors.New("the bindings of one tool name more than one target")

// ProveAsk is what Prove is asked: the rulebook's folder, the run level, and
// whether every cell is run again (Force) and the grid written (Apply).
type ProveAsk struct {
	Root model.Root
	// Say is the run's SayBeforeCut, for the messages of proof that are cut;
	// nil cuts them as they are.
	Say     func(string) string
	Command string
	// Engine is the engine's build as the journal records it.
	Engine string
	// MinimumEngine is the engine's release, a semver without its v: the
	// minimum engine of the tested set the grid proposes.
	MinimumEngine string
	// Run is the journal id of the run; an empty one is made from the clock.
	Run string
	// Level is the level the cases are run at. An example with the name of a
	// config file its tool runs as code is run sandboxed whatever it is.
	Level model.Level
	// LevelNamed is that --level was given: at the isolated level a tool of a
	// model.ProveLink is run only then.
	LevelNamed bool
	Force      bool
	Apply      bool
	// Only holds the run to the rules it names, each word a rule's id or a
	// part's slug, or an alias of either; empty is every rule. The cells of the
	// rules it leaves out are kept as they stand. A word that names neither is
	// ErrNotInBook.
	Only []string
	// Hint, when not nil, is given the sandbox's own line once, as proof.Run
	// gives it. It is shown to a person and decides nothing.
	Hint func(line string)
	// Judged, when not nil, is told how many of the run's cases are judged
	// and of how many: 0 once as a run of any begins, then each time some are,
	// the work events a progress line redraws on (cli.commands.13). It decides
	// nothing.
	Judged func(done, of int)
	// Reads, when set, has the apply's lock and the version asks wait their
	// turn on a root another run holds.
	Reads *Reads
	// Releases reads the release of the rulebook's base, from the cache.
	Releases Releases
}

// Proved is what Prove came to. Word is its closing word: done (the grid
// written has no proof finding, or there was nothing to prove), findings (the
// classifier found something wrong with it, Findings), not ready (no tool the book binds can be run here),
// or busy (another run holds the root lock).
type Proved struct {
	Word model.Word
	// Unsaid is the plugins whose pairs ran and that do not say which files
	// their tool read.
	Unsaid []string
	// Why says what a word other than done is about, in the engine's words.
	Why string
	// File is the one file the plan writes, proof.Path in the rulebook's
	// folder, relative to the root: a report write's plan is its file set and
	// nothing else.
	File string
	// AtBase says of each rule of a base proven at the base's value, and not
	// at the value a line of change gave it.
	AtBase []string
	// Nothing is a rulebook with no binding, or no binding among the rules
	// Only names: there is nothing to prove.
	Nothing bool
	// Planned are the cases the run runs, or a dry run would, job by job.
	Planned []ProveCase
	// Current, on a dry run, is a plan with no case to run whose grid is the
	// bytes already there: an apply would change nothing.
	Current bool
	// Run is how many cases the plan runs, and Kept how many cells it keeps.
	Run, Kept int
	// Alongside is how many cases of the plan are of rules Only does not name:
	// they place examples in a folder that a named rule's case is run in.
	Alongside int
	// Unproved is how many cases of the tool runs of Only's rules are left
	// with no fresh cell: a run of every rule proves them.
	Unproved int
	// Unserved are the tools the book binds that no case of the run is for:
	// no plugin serves the tool, its plugin gives no findings, or the tested
	// set names no version of it.
	Unserved []string
	// Unconfigured are the bindings not run, each with why: their tool's plugin
	// writes no preset and they need a config, or their checker of code is not
	// one a run would load.
	Unconfigured []string
	// Missing is why each tool of Unserved that was looked for and is not ready
	// could not be run, in the words of the find, and why one whose plugin
	// gives no findings was not looked for.
	Missing map[string]string
	// Unversioned are the tools of Unserved whose version this machine could
	// not ask for: the sandboxed level, with no sandbox to give.
	Unversioned []string
	// Linked are the tools whose cases link a folder of the project, or whose
	// plugin does not name the config files it runs as code, in the order of the
	// jobs.
	Linked []model.ProveLink
	// PairFindings are what the pairs' load found, each in its own words.
	PairFindings []string
	// Cells are the grid: as it stands on a dry run, as written on an apply.
	Cells []model.Cell
	// Findings are what is wrong with the proof of the book's bindings in the
	// grid written, the one classifier's (proof.Classify), on an apply; they
	// are why its word is findings.
	Findings []model.GateFinding
	// Names are the book's bindings as a person reads them, by the text a
	// cell holds. Display only.
	Names map[string]ProofName
	// Proposal is the tested set the cells propose, on an apply.
	Proposal TestedProposal
	// Wrote is whether the grid file was written; an apply that would write
	// the bytes already there writes nothing.
	Wrote bool
}

// Prove brings the rulebook's proof grid up to date. It loads the
// book and its pairs, builds a job for every tool version of the tested set
// that a binding names, with the config set the tool's plugin generates from
// the book, and plans the run against the grid at proof.Path.
//
// Without Apply it plans, runs no case and writes nothing (cli.commands.1), a
// plan an apply makes again under the lock; with no tested set it still asks
// each tool its version, as below, each ask journalled under a read run closed
// at once, the root lock taken for it where that is free. With Apply it is a report write (architecture
// §391): under one hold of the root lock, taken before the plugins are opened
// and the grid read and given back after it is written, so no other run writes
// the grid between the read and the write, nor installs a plugin between its
// open and the read of the bundle digest its cells are keyed by, it writes the
// run's intent, runs the stale cases, joins them with the cells kept, and
// writes the grid as the write path writes a file: the bytes it replaces kept,
// a copy and a step record, the replace, the file read again
// (cli.commands.22), and the close. It writes no history line and no yes record.
//
// The tested set is the identity's (S7): a version the machine does not have
// makes its cells not run, a finding, and nothing is installed or guessed. A
// book with no tested set yet is how its first one is found: each tool
// is run at the version the step runner finds on this machine (the settings'
// tool-paths, the grant's path, the tools file), and the grid proposes the set
// from the cells. A cell this machine has no job for, of a tool it does not
// serve or a version it does not run, is kept while its binding is in the
// book: one machine's lack does not erase another machine's evidence. A run
// held to some rules (Only) runs the folders that hold a case of theirs, each
// the folder a run of every rule makes (proof.Narrow), and keeps every other
// cell as it stands.
func Prove(ctx context.Context, p port.Ports, ask ProveAsk) (out Proved, err error) {
	defer func() { out = out.said() }()
	p = asOwnFolder(p, ask.Root)
	// the cases of a rulebook on a base are those of the rules it releases
	if p, _, err = onBase(ctx, p, ask.Releases, ask.Root); err != nil {
		return out, err
	}
	rep, dir, err := proveBook(ctx, p, ask.Root, ask.Say, &out)
	if err != nil {
		return out, err
	}
	book := rep.Book
	out.Names = proofNames(book)
	chosen, err := proveChosen(book, ask.Only)
	if err != nil {
		return out, err
	}
	if !bindsChosen(book, chosen) {
		out.Word, out.Nothing = model.Done, true
		return out, nil
	}
	pairs, err := proof.LoadPairs(rep.say, p.Tree, p.FileNames, dir, book.Rules)
	if err != nil {
		return out, fmt.Errorf("load the proof pairs: %w", err)
	}
	for _, f := range pairs.Findings {
		out.PairFindings = append(out.PairFindings, f.Said(rep.say))
	}
	release, held, err := holdApply(ctx, p, ask)
	if err != nil {
		return out, err
	}
	if held != nil {
		out.Word, out.Why = model.Busy, held.Error()
		return out, nil
	}
	defer func() {
		if rerr := release(); rerr != nil && err == nil {
			err = fmt.Errorf("the locks could not be put back: %w", rerr)
		}
	}()
	served, refOf, noPreset, err := proveChoice(ctx, p, ask.Root, book.Identity.Tested)
	if err != nil {
		return out, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			err = cerr
		}
	}()
	book, chain, checks, unloaded, err := proveChain(ctx, p, checkerAsk{root: ask.Root, dir: dir, rep: rep, served: served, pairs: pairs.Pairs, chosen: chosen, level: ask.Level})
	if err != nil {
		return out, err
	}
	presets := maps.Clone(served)
	maps.DeleteFunc(presets, func(tool string, _ port.Plugin) bool { return noPreset[tool] })
	parts, err := checks.parts(ctx, p, ask.Root, book, chain, presets)
	if err != nil {
		return out, err
	}
	asked, left := givingFindings(book, served)
	versions, unversioned, missing, err := proveVersions(ctx, waitingPorts(ctx, p, ask), ask, book, asked)
	if err != nil {
		return out, err
	}
	maps.Copy(left, missing)
	out.Unversioned, out.Missing = unversioned, ownVersion(book, versions, left)
	runnable, unconfigured := withoutUnconfigurable(rep.say, book, noPreset, chosen)
	out.Unconfigured = append(unconfigured, unloaded...)
	jobs, unserved, err := parts.jobs(rep.say, runnable.Rules, pairs.Pairs, asked, versions)
	if err != nil {
		return out, err
	}
	// a tool only a base's checks bind is not one this run had to serve
	out.Unserved = slices.DeleteFunc(unserved, onlyTaken(book))
	w := proveWriting{p: p, ask: ask, rep: rep, runnable: runnable, served: served, noPreset: noPreset, checks: checks, stuck: map[string]string{}}
	w.switched = parts.switched(p, ask.Root)
	jobs = w.byName(jobs)
	if err := w.keyFound(ctx, dir, refOf, jobs); err != nil {
		return out, err
	}
	return w.run(ctx, jobs, chosen, out)
}

// run is the run of jobs held to the chosen rules: not ready when none of
// them is for a tool this machine runs, else the plan, and with Apply the
// write.
func (w proveWriting) run(ctx context.Context, jobs []proof.Job, chosen map[model.RuleID]bool, out Proved) (Proved, error) {
	w.jobs = jobs
	jobs, stuck := w.ready(jobs, chosen, &out)
	held, outside := proveOnly(jobs, chosen)
	// a run whose every binding needs a config still writes the grid without
	// their cells
	if len(held) == 0 && (len(out.Unconfigured) == 0 || len(out.Unserved) > 0) {
		out.Word, out.Why = model.NotReady, "no tool the book binds can be run on this machine: "+joinNames(out.Unserved)
		if len(jobs) > 0 {
			out.Why = "no tool the named rules bind can be run on this machine"
		}
		return out, nil
	}
	err := w.plan(jobs, held, chosen, outside, &out)
	out.Alongside = alongside(w.planned.Jobs, chosen)
	if err == nil && w.ask.Apply {
		out, err = w.write(ctx, out)
	}
	if err == nil {
		w.unrun(stuck, &out)
	}
	return out, err
}

// proveBook reads the rulebook under root, refusing a root with none and a
// book with findings, and sets out.File to the grid's path. It hands back the
// whole report, whose sites place the proof findings at their rules' lines. The pairs are read
// in the rulebook's own folder, opened as a root of its own, which it returns;
// the grid is read and written by the root and its path there, and the lock
// and the journal are the root's, as for every other write of the rulebook's.
func proveBook(ctx context.Context, p port.Ports, root model.Root, say proof.Say, out *Proved) (BookReport, model.Root, error) {
	in, err := readBook(ctx, p, root, say)
	if err != nil {
		return BookReport{}, "", err
	}
	if !in.hasBook {
		return BookReport{}, "", ErrNoBook
	}
	if n := len(in.rep.Findings); n > 0 {
		return BookReport{}, "", &FindingsError{Count: n}
	}
	out.File = path.Join(in.rep.Dir, proof.Path)
	dir, err := p.Tree.OpenIn(root, in.rep.Dir)
	if err != nil {
		return BookReport{}, "", fmt.Errorf("the rulebook's folder could not be opened: %w", err)
	}
	return in.rep, dir, nil
}
