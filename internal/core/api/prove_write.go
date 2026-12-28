package coreapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// judged is the count of judged cases of a run of of cases, told to the ask's
// Judged, first as none before the first case runs; nil when it has none.
func (w proveWriting) judged(of int) func(proof.Job, int) {
	if w.ask.Judged == nil {
		return nil
	}
	done := 0
	if of > 0 {
		w.ask.Judged(done, of)
	}
	return func(_ proof.Job, n int) {
		done += n
		w.ask.Judged(done, of)
	}
}

// plan reads the grid and plans the run against it: the held jobs' stale
// cases run, and kept are their fresh cells, every cell of a case outside the
// filter as it stands, and the cells proved elsewhere (provedElsewhere, over
// every job, so a cell of a tool version this machine runs is not kept twice).
// On a dry run out holds the grid's cells, and Current says whether an apply
// would change nothing (cli.commands.2).
func (w *proveWriting) plan(jobs, held []proof.Job, outside map[model.CellKey]bool, out *Proved) error {
	old, grid, err := proveGridAt(w.p, w.ask.Root, out.File)
	if err != nil {
		return err
	}
	w.old = old
	w.planned = proof.Plan(held, grid.Cells, w.ask.Force)
	w.planned.Jobs = w.links(w.planned.Jobs, grid.Cells, out)
	w.planned.Kept = append(w.planned.Kept, provedElsewhere(w.runnable, jobs, grid.Cells)...)
	w.planned.Kept = append(w.planned.Kept, cellsAt(grid.Cells, outside)...)
	for _, j := range w.planned.Jobs {
		out.Run += len(j.Cases)
		for _, c := range j.Cases {
			out.Planned = append(out.Planned, ProveCase{Binding: proof.BindingText(c.Binding.Ref(c.Rule)),
				Rule: string(c.Rule), Entry: entryOf(c.Binding), Tool: j.Tool, Version: j.Version, Raised: raisedAt(j, c, w.ask.Level)})
		}
	}
	out.Kept = len(w.planned.Kept)
	if w.ask.Apply {
		return nil
	}
	out.Cells, out.Word = grid.Cells, model.Done
	if out.Run == 0 {
		var would Proved
		data, err := w.gridBytes(proof.Join(w.planned.Kept, nil), &would)
		if err != nil {
			return err
		}
		out.Current = bytes.Equal(old, data)
	}
	return nil
}

// proveWriting is an apply of Prove, under the hold Prove took: the plan,
// the book it was made from, the plugins that serve its tools, and the bytes
// of the grid the plan read.
type proveWriting struct {
	p   port.Ports
	ask ProveAsk
	rep BookReport
	// runnable is the book without the bindings no plugin can configure, and
	// noPreset the tools whose plugin writes no preset.
	runnable model.Book
	noPreset map[string]bool
	served   map[string]port.Plugin
	// stuck is why each tool cannot be run beside the folder it loads from,
	// by the tool's name.
	stuck map[string]string
	// switched writes a job's config with options flipped.
	switched proof.Switched
	planned  proof.Planned
	old      []byte
}

// write runs the plan and writes the grid. A plan with nothing to run whose
// grid is the bytes already there is a second run on unchanged inputs: it
// runs no tool, writes nothing and opens no journal run (cli.commands.2).
//
// The tools run first, under no run of the file journal of this one, so a
// step the step runner refuses is journalled under the run's id by itself,
// and ends the run. The grid is written through a run of the file journal
// that begins once the cells are known: the old bytes kept before the file
// changes, the grid held to what the plan read, and the goal checked before
// the run ends done. A failure from the first write on rolls the grid back
// (A37). A run that makes the same bytes writes nothing and journals nothing.
func (w proveWriting) write(ctx context.Context, out Proved) (Proved, error) {
	if out.Run == 0 {
		cells := proof.Join(w.planned.Kept, nil)
		data, err := w.gridBytes(cells, &out)
		if err != nil {
			return out, err
		}
		if bytes.Equal(w.old, data) {
			out.Word, out.Why, out.Findings = proveWord(w.rep, cells, w.noPreset)
			return out, nil
		}
	}
	run := w.ask.Run
	if run == "" {
		run = fmt.Sprintf("prove-%d-%s", w.p.Clock.Now().UnixNano(), digest.Hex([]byte(w.ask.Root))[:8])
	}
	r := proveRead{p: w.p, root: w.ask.Root, served: w.served}
	var failed []model.GateFinding
	tell := func(j proof.Job, err error) {
		failed = append(failed, gateFinding(model.GateProofNotRun, j.Tool, "", 0, fmt.Sprintf("%s %s did not run: %v", j.Tool, j.Version, err), "mend what it says, then gragas prove --apply"))
	}
	var named []model.GateFinding
	name := func(j proof.Job, err error) {
		named = append(named, gateFinding(model.GateProofFailing, j.Tool, "", 0, fmt.Sprintf("%s %s: %v", j.Tool, j.Version, err), "change that example until the binding reports it, or delete it"))
	}
	w.sayOneFile()
	out.Unsaid = unsaid(w.planned.Jobs, w.served)
	for _, name := range out.Unsaid {
		if w.ask.Hint != nil {
			w.ask.Hint(name + " does not say which files its tool read")
		}
	}
	ran, err := proof.RunHeld(ctx, w.p, proof.Request{Root: w.ask.Root, Run: run, Engine: w.ask.Engine, Level: w.ask.Level,
		Jobs: w.planned.Jobs, Findings: r.findings, Switched: w.switched, Hint: w.ask.Hint, Judged: w.judged(out.Run), Failed: tell, Named: name, Say: w.rep.say})
	if err != nil {
		return out, fmt.Errorf("run the held jobs: %w", err)
	}
	cells := proof.Join(w.planned.Kept, ran)
	data, err := w.gridBytes(cells, &out)
	if err != nil {
		return out, err
	}
	if !bytes.Equal(w.old, data) {
		if err := w.replace(run, out, data); err != nil {
			return out, err
		}
		out.Wrote = true
	} else if err := goalHolds(w.p, w.ask.Root, out.File, data); err != nil {
		return out, err
	}
	out.Word, out.Why, out.Findings = proveWord(w.rep, cells, w.noPreset)
	if failed = append(failed, named...); len(failed) > 0 {
		out.Findings = append(out.Findings, failed...)
		out.Word, out.Why = model.Findings, model.Plural(len(out.Findings), "proof finding")
	}
	return out, nil
}

// replace is the write of the grid's one file through a run of the file
// journal (architecture 5, step 8): begun with what the run is, the file
// replaced only while it holds what the plan read, the goal read again, and
// the run ended done. Any failure from the replace on rolls the run back, so
// the grid is as it was; a roll-back that fails is joined to the cause, and
// leaves the run open for recover.
func (w proveWriting) replace(run string, out Proved, data []byte) error {
	detail, err := json.Marshal(map[string]any{"write": out.File, "run": out.Run, "kept": out.Kept})
	if err != nil {
		return fmt.Errorf("encode the prove run: %w", err)
	}
	extra, err := apply.ExtraBytes(model.RunExtra{Command: w.ask.Command, Engine: w.ask.Engine, Detail: detail})
	if err != nil {
		return fmt.Errorf("encode the prove run: %w", err)
	}
	ch, err := w.p.FileJournal.Begin(w.ask.Root, run, extra)
	if err != nil {
		return fmt.Errorf("the prove run could not be journalled: %w", err)
	}
	holds := ""
	if w.old != nil {
		holds = digest.Hex(w.old)
	}
	if err := ch.Replace(out.File, data, holds); err != nil {
		return rolledBack(ch, fmt.Errorf("%s could not be written: %w", out.File, err))
	}
	if err := goalHolds(w.p, w.ask.Root, out.File, data); err != nil {
		return rolledBack(ch, err)
	}
	if err := ch.Done(); err != nil {
		return rolledBack(ch, fmt.Errorf("the prove run could not be ended: %w", err))
	}
	return nil
}

// rolledBack rolls ch back and answers cause, with the roll-back's own error
// joined to it when that fails too.
func rolledBack(ch port.FileChange, cause error) error {
	if err := ch.RollBack(); err != nil {
		return errors.Join(cause, fmt.Errorf("the grid could not be rolled back: %w", err))
	}
	return cause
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
// the minimum engine the ask's, and sets both on out. The bytes are decoded
// as the grid's reader decodes them before they are compared or written, so
// no run writes a grid that explain and the next run refuse to read.
func (w proveWriting) gridBytes(cells []model.Cell, out *Proved) ([]byte, error) {
	out.Cells = cells
	out.Proposal = testedProposal(proof.ProposeTestedSet(cells, w.rep.Book.Identity.Tested, w.ask.MinimumEngine))
	data, err := contract.EncodeGrid(model.ProofGrid{Cells: cells, TestedSet: &out.Proposal.Set})
	if err != nil {
		return nil, fmt.Errorf("encode the proof grid: %w", err)
	}
	if _, err := gridDecoder(w.p, w.p.Schema)(data); err != nil {
		return nil, fmt.Errorf("the grid the run made is not one it could read back: %w", err)
	}
	return data, nil
}

// TestedProposal is the tested set a grid's cells propose (S7): the set,
// what it says against the identity's set, each for the person who says yes
// at release, and why part of it is not proposed. None refuses.
type TestedProposal struct {
	Set      model.Tested `json:"set"`
	Findings []TestedNote `json:"findings"`
	Unknown  string       `json:"unknown,omitempty"`
}

// TestedNote is one finding of a proposal: what it says, whether it is of a
// tool or an adapter, and which.
type TestedNote struct {
	Says    string `json:"says"`
	Of      string `json:"of"`
	Name    string `json:"name,omitempty"`
	Version string `json:"version"`
}

// testedProposal is proof's proposal as Prove answers it.
func testedProposal(pr proof.Proposal) TestedProposal {
	out := TestedProposal{Set: pr.Set, Unknown: pr.Unknown}
	for _, f := range pr.Findings {
		out.Findings = append(out.Findings, TestedNote{Says: string(f.Kind), Of: f.Of, Name: f.Name, Version: f.Version})
	}
	return out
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

// sayOneFile says, before a case is run, each pair of several files whose
// tool's plugin takes none: the run's findings come when every case has run.
func (w proveWriting) sayOneFile() {
	if w.ask.Hint == nil {
		return
	}
	for _, j := range w.planned.Jobs {
		for _, c := range j.Cases {
			if !j.Trees && c.Pair.Tree() && c.Binding.Rung != model.MaxRung && c.Binding.PairPath != "" {
				w.ask.Hint(fmt.Sprintf("rule %s, pair %d: %v", c.Rule, c.Binding.Pair, proof.OneFileAlone(j.Tool)))
			}
		}
	}
}
