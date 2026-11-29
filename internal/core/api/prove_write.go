package coreapi

import (
	"bytes"
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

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
	out.Proposal = testedProposal(proof.ProposeTestedSet(cells, book.Identity.Tested, engine))
	return contract.EncodeGrid(model.ProofGrid{Cells: cells, TestedSet: &out.Proposal.Set})
}

// testedProposal is proof's proposal as Prove answers it.
func testedProposal(pr proof.Proposal) TestedProposal {
	out := TestedProposal{Set: pr.Set, Unknown: pr.Unknown}
	for _, f := range pr.Findings {
		out.Findings = append(out.Findings, TestedNote{Says: string(f.Kind), Of: f.Of, Name: f.Name, Version: f.Version})
	}
	return out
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
