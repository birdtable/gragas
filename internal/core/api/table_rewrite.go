package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// PlanTableRewrite plans the canonical form of the rulebook's table files: a
// file with a line written in another form is replaced whole, its other lines
// byte for byte. A folder whose rulebook is not kept as tables plans nothing.
func PlanTableRewrite(ctx context.Context, p port.Ports, root model.Root) (model.TableRewrite, error) {
	var plan model.TableRewrite
	if err := ctx.Err(); err != nil {
		return plan, fmt.Errorf("plan the rewrite: %w", err)
	}
	// Where there is no one rulebook, validate has said why.
	at, found := findBook(p.Tree, root)
	if found != nil {
		return plan, nil
	}
	dir := at.dir
	files, err := writtenFiles(p.Tree, root, dir)
	if err != nil {
		return plan, fmt.Errorf("plan the rewrite: %w", err)
	}
	for _, f := range files {
		data, lines, err := canonicalLines(f.Name, f.Data)
		if err != nil {
			return model.TableRewrite{}, fmt.Errorf("%w: %w", port.ErrRulebookRefused, err)
		}
		if lines > 0 {
			plan.Writes = append(plan.Writes, model.RuleWrite{Path: path.Join(dir, f.Name), Data: data, Before: digestOrNone(f.Data)})
			plan.Lines += lines
		}
	}
	return plan, nil
}

// canonicalLines is data, of the file name, with each line that was edited by
// hand in the form gragas writes (lineForm), and how many those are. A line no
// such form can hold stays as it is, and stays a finding. A line with a number
// no form can hold ends the rewrite.
func canonicalLines(name string, data []byte) ([]byte, int, error) {
	var out bytes.Buffer
	n := 0
	for i, line := range fileLines(data) {
		if err := lostNumber(name, i+1, line); err != nil {
			return nil, 0, err
		}
		if written, _ := lineForm(name, line); written != nil {
			out.Write(written)
			n++
			continue
		}
		out.Write(line)
	}
	return out.Bytes(), n, nil
}

// ApplyTableRewrite writes a planned rewrite in one run of the file journal, as
// a rule plan is written (ApplyRuleStore).
func ApplyTableRewrite(ctx context.Context, p port.Ports, root model.Root, plan model.TableRewrite) error {
	var all []byte
	for _, w := range plan.Writes {
		all = append(all, w.Data...)
	}
	err := applyWrites(ctx, p, root, journalled{kind: "rewrite", command: "gragas validate", plan: digest.Hex(all)}, plan.Writes)
	// validate lets a read's run pass as it reads, and meets it here: it ends
	// as an open record does, never as a failed rewrite.
	busy := errors.Is(err, port.ErrHeld)
	if !busy && !errors.Is(err, port.ErrRunOpen) {
		return err
	}
	runs, lerr := p.FileJournal.Runs(root)
	if lerr != nil {
		return errors.Join(err, lerr)
	}
	open := &OpenRecordError{}
	for _, run := range runs {
		if run.Outcome == "" {
			open.Run = run.ID
		}
	}
	// A run that ended before the listing left none to name.
	if busy || open.Run == "" {
		open.Busy = err.Error()
	}
	return open
}

// SaidPaths are the paths of plan's writes, each name of the list at namesFile
// hidden, in their order. The writes' own paths stay as they are.
func SaidPaths(owned port.Owned, namesFile string, plan model.TableRewrite) ([]string, error) {
	mask, err := MaskWords(owned, namesFile)
	if err != nil {
		return nil, err
	}
	said := make([]string, len(plan.Writes))
	for i, w := range plan.Writes {
		said[i] = mask(w.Path)
	}
	return said, nil
}
