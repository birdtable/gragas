package coreapi

// withdraw: the plan that adds one release of this rulebook to its withdrawn
// list (S11), with its history entry. The list is read unsigned and written
// with no signature (release-pin-by-hash): its trust is the rulebook's own
// repository. A withdrawal is never taken back (A9), so the change names the
// release, which the form asks for besides the yes (cli.commands.3).

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// withdrawing is one reading of the rulebook for a withdraw: the book, the
// list as the tree holds it and the bytes it was read from.
type withdrawing struct {
	l      format.Loaded
	list   release.Withdrawn
	data   []byte
	exists bool
	listed bool
	entry  release.Withdrawal
	at     model.Yes
}

// Withdraw is the change that withdraws req.Release from the rulebook in
// ask.Root. A release this rulebook has no tag v<release> for, a reason the
// list cannot hold and a list that does not parse are refused; a release
// the list withdraws already is a plan with nothing to do.
func Withdraw(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.WithdrawRelease) (*Change, *model.Refusal, error) {
	first, err := readWithdrawal(ctx, p, ask, req)
	if r, refused, err := refusalOf(err); refused || err != nil {
		return nil, r, err
	}
	history := path.Join(first.l.Dir, format.HistoryFile)
	var cur withdrawing
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{release.WithdrawnPath, history}, Name: req.Release,
		Plan: func(ctx context.Context) (model.Plan, error) {
			w, err := readWithdrawal(ctx, p, ask, req)
			if err != nil {
				return model.Plan{}, err
			}
			cur = w
			return w.plan(ask.Command, history), nil
		},
		Render: func(d model.Delta) ([]model.Target, error) {
			if len(d.Changes) == 0 {
				return nil, nil
			}
			next, err := release.WithWithdrawal(cur.list, cur.entry)
			if err != nil {
				return nil, fmt.Errorf("add the withdrawal: %w", err)
			}
			t := model.Target{Path: release.WithdrawnPath, Data: next}
			if cur.exists {
				t.Before = apply.DigestBytes(cur.data)
			}
			return []model.Target{t}, nil
		},
		Record: func(y model.Yes) (model.Target, error) {
			r := lifecycle.WithdrawRecord(req.Release)
			return format.HistoryRecord(p.Tree, p.Schema, ask.Root, cur.l, format.Entry{
				Kind: r.Kind, Entity: r.Entity, Before: r.Before, After: r.After,
			})(y)
		},
	}
	ch := NewChange(p, ask.Root, spec)
	ch.closing = func() (string, string) { return "release " + req.Release + " is withdrawn", "" }
	return ch, nil, nil
}

// readWithdrawal reads what a withdraw of req plans against: the book, for
// its history, the rulebook's tags and the withdrawn list as the tree holds
// it. An absent list withdraws nothing.
func readWithdrawal(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.WithdrawRelease) (withdrawing, error) {
	line := "gragas withdraw " + req.Release + ` --reason "<one sentence>"`
	if err := release.Reason(req.Reason); err != nil {
		return withdrawing{}, &lifecycle.Refusal{Msg: err.Error(), Hint: line, Word: model.Usage}
	}
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return withdrawing{}, err
	}
	l, err := format.LoadWith(ctx, p.Tree, p.Schema, ask.Root, format.Options{Names: names})
	if nr, ok := errors.AsType[*format.NotReady](err); ok {
		return withdrawing{}, fmt.Errorf("%w: %w", ErrNotReady, nr)
	}
	if err != nil {
		return withdrawing{}, fmt.Errorf("load the book: %w", err)
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return withdrawing{}, err
	}
	tags, err := p.History.Tags(ctx, ask.Root)
	if err != nil {
		return withdrawing{}, fmt.Errorf("read the rulebook's tags: %w", err)
	}
	if !slices.ContainsFunc(tags, func(t model.Tag) bool { return t.Name == "v"+req.Release }) {
		return withdrawing{}, &lifecycle.Refusal{
			Msg:  fmt.Sprintf("%s is not a release of this rulebook: it has no tag v%s, and a rulebook withdraws only its own releases", req.Release, req.Release),
			Hint: "git tag --list 'v*'"}
	}
	w := withdrawing{l: l}
	w.data, err = p.Tree.Read(ask.Root, release.WithdrawnPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		w.data, err = nil, nil
	case err == nil:
		w.exists = true
		if w.list, err = release.ParseWithdrawn(w.data); err != nil {
			return withdrawing{}, &lifecycle.Refusal{Msg: err.Error(), Hint: "fix " + release.WithdrawnPath + " by hand, then withdraw again"}
		}
	}
	if err != nil {
		return withdrawing{}, fmt.Errorf("read the withdrawn list: %w", err)
	}
	now := p.Clock.Now().UTC()
	w.entry, w.listed = release.Listed(w.list, req.Release)
	if !w.listed {
		w.entry = release.Withdrawal{Release: req.Release, Reason: req.Reason, Date: now.Format("2006-01-02")}
	}
	w.at = model.Yes{Who: who, At: now.Unix(), Command: ask.Command}
	return w, nil
}

// plan is the plan of w: nothing to do when the list withdraws the release
// already, and otherwise one entry added and the history line.
func (w withdrawing) plan(command, history string) model.Plan {
	in := []model.Input{{Path: release.WithdrawnPath}}
	if w.exists {
		in[0].Digest = apply.DigestBytes(w.data)
	}
	y := w.at
	out := model.Plan{Command: command, Inputs: in, Yes: &y}
	if w.listed {
		return out
	}
	e := w.entry
	out.Delta = model.Delta{Changes: []model.Change{{Entity: "withdrawn:" + e.Release, After: e.Reason}}}
	out.Sections = []model.Section{
		{Title: "what changes", Lines: []string{"release " + e.Release + ": published, then withdrawn on " + e.Date}},
		{Title: "reason", Lines: []string{e.Reason}},
		{Title: "what is written where", Lines: []string{
			release.WithdrawnPath + ": one entry added",
			history + ": appends one entry (withdraw)",
		}},
	}
	return out
}
