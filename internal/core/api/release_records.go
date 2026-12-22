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
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReleaseRecords is the change that writes plan's records to the rulebook in
// ask.Root: the version and the tested set of the bundle, into rulebook.yaml
// or the tables that hold them, and the release's history entry. It is made
// after the folder is written, and applied by --apply alone.
func ReleaseRecords(ctx context.Context, p port.Ports, ask model.ChangeAsk, plan ReleasePlan) (*Change, error) {
	first, _, err := readRecords(ctx, p, ask)
	if err != nil {
		return nil, err
	}
	cur := first
	files, history := first.releaseFiles(), path.Join(first.Dir, format.HistoryFile)
	tested := plan.Bundle.Book.Identity.Tested
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: append(slices.Clone(files), history),
		Plan: func(ctx context.Context) (model.Plan, error) {
			l, who, err := readRecords(ctx, p, ask)
			if err != nil {
				return model.Plan{}, err
			}
			cur = l
			inputs := make([]model.Input, len(files))
			for i, file := range files {
				inputs[i] = model.Input{Path: file}
				data, err := p.Tree.Read(ask.Root, file)
				switch {
				case err == nil:
					inputs[i].Digest = apply.DigestBytes(data)
				// The identity file is there; a table of what was tested may not be.
				case i == 0 || !errors.Is(err, fs.ErrNotExist):
					return model.Plan{}, fmt.Errorf("read %s: %w", file, err)
				}
			}
			y := model.Yes{Who: who, At: p.Clock.Now().UTC().Unix(), Command: ask.Command}
			written := make([]string, 0, len(files)+1)
			written = append(written, files[0]+": version "+plan.Version+" and the tested set")
			for _, file := range files[1:] {
				written = append(written, file+": what the release was tested on")
			}
			return model.Plan{
				Command: ask.Command, Yes: &y,
				Inputs: inputs,
				Delta: model.Delta{Changes: []model.Change{
					{Entity: "release:" + plan.Version, After: string(model.Active)},
					{Entity: "identity:version", Before: l.Book.Identity.Version, After: plan.Version},
				}},
				Sections: []model.Section{{Title: "what is written where", Lines: append(written, history+": appends one entry (release)")}},
			}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) {
			t, err := cur.releaseTargets(p.Tree, ask.Root, plan.Version, tested)
			if err != nil {
				return nil, fmt.Errorf("write the release's version into %s: %w", files[0], err)
			}
			return t, nil
		},
		Record: func(y model.Yes) (model.Target, error) {
			return recordRelease(p, ask.Root, cur.Loaded, release.Written(plan.Version))(y)
		},
	}
	return NewChange(p, ask.Root, spec), nil
}

// readRecords loads the book the records are written to, and who they
// record as making them.
func readRecords(ctx context.Context, p port.Ports, ask model.ChangeAsk) (writtenBook, string, error) {
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return writtenBook{}, "", err
	}
	l, err := loadWritten(ctx, p, ask.Root, names)
	if err != nil {
		return writtenBook{}, "", err
	}
	who, err := recorded(ask.Who)
	return l, who, err
}
