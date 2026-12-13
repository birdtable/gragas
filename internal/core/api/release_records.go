package coreapi

// release records: the source-side half of a release's yes. Once the folder
// is written and summed, the rulebook takes the release's version and the
// tested set it fixed into rulebook.yaml, and one history entry, through the
// one write path. gragas commits none of it: the owner lands the files by a
// pull request like any other change.

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReleaseRecords is the change that writes plan's records to the rulebook in
// ask.Root: the version and the tested set of the bundle into rulebook.yaml,
// and the release's history entry. It is made after the folder is written,
// and applied by --apply alone.
func ReleaseRecords(ctx context.Context, p port.Ports, ask model.ChangeAsk, plan ReleasePlan) (*Change, error) {
	first, _, err := readRecords(ctx, p, ask)
	if err != nil {
		return nil, err
	}
	cur := first
	var data []byte
	identity, history := path.Join(first.Dir, format.IdentityFile), path.Join(first.Dir, format.HistoryFile)
	tested := plan.Bundle.Book.Identity.Tested
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{identity, history},
		Plan: func(ctx context.Context) (model.Plan, error) {
			l, who, err := readRecords(ctx, p, ask)
			if err != nil {
				return model.Plan{}, err
			}
			cur = l
			if data, err = p.Tree.Read(ask.Root, identity); err != nil {
				return model.Plan{}, fmt.Errorf("read %s: %w", identity, err)
			}
			y := model.Yes{Who: who, At: p.Clock.Now().UTC().Unix(), Command: ask.Command}
			return model.Plan{
				Command: ask.Command, Yes: &y,
				Inputs: []model.Input{{Path: identity, Digest: apply.DigestBytes(data)}},
				Delta: model.Delta{Changes: []model.Change{
					{Entity: "release:" + plan.Version, After: string(model.Active)},
					{Entity: "identity:version", Before: l.Book.Identity.Version, After: plan.Version},
				}},
				Sections: []model.Section{{Title: "what is written where", Lines: []string{
					identity + ": version " + plan.Version + " and the tested set",
					history + ": appends one entry (release)",
				}}},
			}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) {
			t, err := format.IdentityAtRelease(p.Tree, ask.Root, cur, plan.Version, tested)
			if err != nil {
				return nil, fmt.Errorf("write the release's version into %s: %w", format.IdentityFile, err)
			}
			return []model.Target{t}, nil
		},
		Record: func(y model.Yes) (model.Target, error) {
			r := lifecycle.ReleaseRecord(plan.Version)
			return format.HistoryRecord(p.Tree, p.Schema, ask.Root, cur, format.Entry{
				Kind: r.Kind, Entity: r.Entity, Before: r.Before, After: r.After,
			})(y)
		},
	}
	return NewChange(p, ask.Root, spec), nil
}

// readRecords loads the book the records are written to, and who they
// record as making them.
func readRecords(ctx context.Context, p port.Ports, ask model.ChangeAsk) (format.Loaded, string, error) {
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return format.Loaded{}, "", err
	}
	l, err := format.LoadWith(ctx, p.Tree, p.Schema, ask.Root, format.Options{Names: names})
	if nr, ok := errors.AsType[*format.NotReady](err); ok {
		return format.Loaded{}, "", fmt.Errorf("%w: %w", ErrNotReady, nr)
	}
	if err != nil {
		return format.Loaded{}, "", fmt.Errorf("load the book: %w", err)
	}
	who, err := recorded(ask.Who)
	return l, who, err
}
