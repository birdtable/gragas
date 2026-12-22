package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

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
	Root    model.Root
	Command string
	// Engine is the engine's build as the journal records it.
	Engine string
	// Judge is the engine as the grid's cells are keyed (proof.Job's Engine):
	// its release and commit, without the toolchain, so a Go release stales
	// no cell.
	Judge string
	// MinimumEngine is the engine's release, a semver without its v: the
	// minimum engine of the tested set the grid proposes.
	MinimumEngine string
	// Run is the journal id of the run; an empty one is made from the clock.
	Run   string
	Level model.Level
	// LevelNamed is that --level was given: at the isolated level a tool that
	// loads from a folder of the project is run only then.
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
	// and of how many, each time some are: the work event a progress line
	// redraws on (cli.commands.13). It decides nothing.
	Judged func(done, of int)
}

// Proved is what Prove came to. Word is its closing word: done (the grid
// written has no proof finding, or there was nothing to prove), findings (the
// classifier found something wrong with it, Findings), not ready (no tool the book binds can be run here),
// or busy (another run holds the root lock).
type Proved struct {
	Word model.Word
	// Why says what a word other than done is about, in the engine's words.
	Why string
	// File is the one file the plan writes, proof.Path in the rulebook's
	// folder, relative to the root: a report write's plan is its file set and
	// nothing else.
	File string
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
	// Unserved are the tools the book binds that no case of the run is for:
	// no plugin serves the tool, or the tested set names no version of it.
	Unserved []string
	// Missing is why each tool of Unserved that was looked for and is not ready
	// could not be run, in the words of the find.
	Missing map[string]string
	// Unversioned are the tools of Unserved whose version this machine could
	// not ask for: the sandboxed level, with no sandbox to give.
	Unversioned []string
	// Linked are the tools whose cases link a folder of the project, in the
	// order of the jobs.
	Linked []ProveLink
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
// Without Apply it plans, runs no case, writes nothing and holds no lock
// (cli.commands.1), a plan an apply makes again under the lock; with no tested
// set it still asks each tool its version, as below, each ask journalled under
// a read run closed at once. With Apply it is a report write (architecture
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
// held to some rules (Only) keeps every other rule's cells as they stand.
func Prove(ctx context.Context, p port.Ports, ask ProveAsk) (out Proved, err error) {
	rep, dir, err := proveBook(ctx, p, ask.Root, &out)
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
	pairs, err := proof.LoadPairs(p.Tree, dir, book.Rules)
	if err != nil {
		return out, fmt.Errorf("load the proof pairs: %w", err)
	}
	for _, f := range pairs.Findings {
		out.PairFindings = append(out.PairFindings, f.String())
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
	served, refOf, err := presetChoice(ctx, p, ask.Root, book.Identity.Tested)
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
	versions, unversioned, missing, err := proveVersions(ctx, p, ask, book, served)
	if err != nil {
		return out, err
	}
	out.Unversioned, out.Missing = unversioned, missing
	var tools []proof.Tool
	tools, out.Unserved = proveTools(book, served, gen, versions)
	jobs, err := proof.Jobs(book.Rules, pairs.Pairs, tools)
	if err != nil {
		return out, fmt.Errorf("plan the jobs: %w", err)
	}
	w := proveWriting{p: p, ask: ask, rep: rep, served: served, stuck: map[string]string{}}
	if err := w.key(ctx, dir, refOf, jobs); err != nil {
		return out, err
	}
	return w.run(ctx, jobs, chosen, out)
}

// run is the run of jobs held to the chosen rules: not ready when none of
// them is for a tool this machine runs, else the plan, and with Apply the
// write.
func (w proveWriting) run(ctx context.Context, jobs []proof.Job, chosen map[model.RuleID]bool, out Proved) (Proved, error) {
	jobs, stuck := w.ready(jobs, chosen, &out)
	held, outside := proveOnly(jobs, chosen)
	if len(held) == 0 {
		out.Word, out.Why = model.NotReady, "no tool the book binds can be run on this machine: "+joinNames(out.Unserved)
		if len(jobs) > 0 {
			out.Why = "no tool the named rules bind can be run on this machine"
		}
		return out, nil
	}
	err := w.plan(jobs, held, outside, &out)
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
func proveBook(ctx context.Context, p port.Ports, root model.Root, out *Proved) (BookReport, model.Root, error) {
	in, err := readBook(ctx, p, root)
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

// proveGridAt is the grid at file below root, proof.Path in a rulebook's
// folder, as proof.Read reads it for explain too, and the bytes it was decoded
// from: nil when there is no file. The bytes are taken as the read hands them
// to the decoder, not read a second time, so the write keeps and compares the
// very bytes whose cells it planned against. It is read by the root and the
// path the write replaces, so the bytes a second run compares are the bytes
// the first one wrote.
func proveGridAt(p port.Ports, root model.Root, file string) ([]byte, model.ProofGrid, error) {
	var data []byte
	decode := gridDecoder(p, p.Schema)
	dir := strings.TrimSuffix(strings.TrimSuffix(file, proof.Path), "/")
	grid, err := proof.Read(p.Tree, root, dir, func(b []byte) (model.ProofGrid, error) {
		data = b
		return decode(b)
	})
	if err != nil {
		return nil, model.ProofGrid{}, fmt.Errorf("read the proof grid: %w", err)
	}
	return data, grid, nil
}

// proofJudged is what is wrong with the proof of rep's bindings in cells, by
// the one classifier of the grid (proof.Classify), each finding placed at its
// rule's line: check in a rulebook lists them, and prove ends on them.
func proofJudged(rep BookReport, cells []model.Cell) []model.GateFinding {
	found := proof.Classify(rep.Book, cells)
	for i, f := range found {
		if at, ok := rep.sites[f.Entity]; ok {
			found[i].File, found[i].Line = at.File, at.Line
		}
	}
	return found
}

// proveWord is the word a grid of cells ends with, what it is about, and the
// findings behind it: findings when the classifier finds any, done when it
// finds none (S23).
func proveWord(rep BookReport, cells []model.Cell) (model.Word, string, []model.GateFinding) {
	found := proofJudged(rep, cells)
	if len(found) == 0 {
		return model.Done, "", nil
	}
	return model.Findings, model.Plural(len(found), "proof finding"), found
}

// joinNames is names, comma-separated, or "none".
func joinNames(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
