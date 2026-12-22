package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ApplyRuleStore writes a plan: its tables first, then the entry, all in one
// run of the file journal (architecture 5, step 8). A file that is no longer
// what the plan read is refused and nothing is written over it. A write that
// fails rolls the run back, so each file is as the plan read it and a rule
// line never stays without its entry; a run killed between two of the files is
// open in the journal, and recover rolls it back. A roll-back that fails is
// joined to the cause.
func ApplyRuleStore(ctx context.Context, p port.Ports, root model.Root, plan *model.RuleStorePlan) error {
	return applyWrites(ctx, p, root, journalled{kind: "rule", command: plan.Command, plan: string(plan.Digest)}, plan.Writes)
}

// journalled is what the file journal keeps of a run of writes: the kind that
// names the run, its command and the digest of its plan.
type journalled struct{ kind, command, plan string }

// applyWrites writes each file of writes in one run of the file journal.
func applyWrites(ctx context.Context, p port.Ports, root model.Root, said journalled, writes []model.RuleWrite) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("apply the %s plan: %w", said.kind, err)
	}
	before := make([][]byte, len(writes))
	for i, w := range writes {
		cur, err := p.Tree.Read(root, w.Path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", w.Path, err)
		}
		if digestOrNone(cur) != w.Before {
			return &model.RuleRefused{Msg: w.Path + " changed since the plan was made", Hint: "run the command again to plan it afresh"}
		}
		before[i] = cur
	}
	extra, err := apply.ExtraBytes(model.RunExtra{Command: said.command, Plan: said.plan})
	if err != nil {
		return fmt.Errorf("the %s run could not be journalled: %w", said.kind, err)
	}
	run := fmt.Sprintf("%s-%d-%s", said.kind, p.Clock.Now().UnixNano(), digest.Hex([]byte(said.command))[:8])
	ch, err := p.FileJournal.Begin(root, run, extra)
	if err != nil {
		return fmt.Errorf("the %s run could not be journalled: %w", said.kind, err)
	}
	for i, w := range writes {
		if err := writePlanned(ch, w, before[i]); err != nil {
			err = fmt.Errorf("write %s: %w", w.Path, err)
			if back := ch.RollBack(); back != nil {
				err = errors.Join(err, fmt.Errorf("the %s run could not be rolled back: %w", said.kind, back))
			}
			return err
		}
	}
	if err := ch.Done(); err != nil {
		err = fmt.Errorf("the %s run could not be ended: %w", said.kind, err)
		if back := ch.RollBack(); back != nil {
			err = errors.Join(err, fmt.Errorf("the %s run could not be rolled back: %w", said.kind, back))
		}
		return err
	}
	return nil
}

// writePlanned puts one write of the plan in place through the run, the file
// replaced only while it holds what the plan read. The plan was read from this
// file's bytes, which the digest check holds, so a line goes after them whole.
func writePlanned(ch port.FileChange, w model.RuleWrite, was []byte) error {
	holds := ""
	if was != nil {
		holds = digest.Hex(was)
	}
	if !w.Append {
		return ch.Replace(w.Path, w.Data, holds)
	}
	whole := bytes.Clone(was)
	if len(whole) > 0 && !bytes.HasSuffix(whole, []byte("\n")) {
		whole = append(whole, '\n') // a torn last line is ended first
	}
	return ch.Replace(w.Path, append(whole, w.Data...), holds)
}
