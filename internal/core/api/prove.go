package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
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
	Proposal TestedProposal
	// Wrote is whether the grid file was written; an apply that would write
	// the bytes already there writes nothing.
	Wrote bool
}

// TestedProposal is the tested set a grid's cells propose (S7): the set,
// what it says against the identity's set, each for the person who says yes
// at release, and why part of it is not proposed. None refuses.
type TestedProposal struct {
	Set      model.Tested
	Findings []TestedNote
	Unknown  string
}

// TestedNote is one finding of a proposal: what it says, whether it is of a
// tool or an adapter, and which.
type TestedNote struct {
	Says, Of, Name, Version string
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

// proveWord is the word a grid of cells ends with: done when every cell passes
// or is reviewed, findings otherwise. Until the proof marks land (M4-11), any
// other cell is a finding, as S23 says.
func proveWord(cells []model.Cell) (model.Word, string) {
	if allProven(cells) {
		return model.Done, ""
	}
	return model.Findings, "a cell failed or was not run"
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

// joinNames is names, comma-separated, or "none".
func joinNames(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
