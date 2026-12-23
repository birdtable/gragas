package coreapi

// The accept form of docs (docs/spec.md S74): the plan of one yes to what the
// profile leaves out. The yes is a line of the history, and the manifest names
// who gave it and when.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ErrDocsOutside is an accept form whose folder no write can hold together
// with the history.
var ErrDocsOutside = errors.New("--accept-omissions records the yes in the history, in one write with the manifest, so --out has to lie below the folder that holds the history")

// nothingToAccept ends an accept form that has nothing to ask, as done.
type nothingToAccept struct{}

func (nothingToAccept) Error() string {
	return "nothing to accept: the folder has no omission that wants a yes"
}

func (nothingToAccept) Unwrap() error { return ErrNothingToUpgrade }

// docsAcceptance is what one yes would write.
type docsAcceptance struct {
	record  docsHistory
	last    model.RenderingManifest
	before  model.Digest
	base    string
	profile string
	// shown is the profile as a screen may say it.
	shown  string
	fields []string
}

// DocsAccept is the change that records the yes to the fields the profile
// leaves out of the export in req's folder. It writes the manifest and the
// history line, and no page.
func DocsAccept(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.DocsRequest, releases Releases, contracts port.Schema) (*Change, *model.Refusal, error) {
	who, err := recorded(ask.Who)
	if err != nil {
		return nil, nil, err
	}
	docs := docsAsk{DocsRequest: req, releases: releases, contracts: contracts, line: ask.Line}
	first, err := readAcceptance(ctx, p, docs)
	if err != nil {
		return nil, nil, err
	}
	manifest, history := path.Join(first.base, RenderingManifestFile), first.record.file
	// The time is taken once: the manifest holds it, so a plan made again under
	// the lock has the bytes of the one that was shown.
	at := p.Clock.Now().Unix()
	var cur docsAcceptance
	var data []byte
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{manifest, history},
		Plan: func(ctx context.Context) (model.Plan, error) {
			made, err := readAcceptance(ctx, p, docs)
			if err != nil {
				return model.Plan{}, &apply.RefusedError{Reason: err.Error(), Hint: "run the command again", Advice: true}
			}
			cur = made
			if data, err = made.manifest(who, at); err != nil {
				return model.Plan{}, err
			}
			return made.plan(ask.Command, who, at), nil
		},
		Render: func(model.Delta) ([]model.Target, error) {
			return []model.Target{{Path: manifest, Before: cur.before, Data: data}}, nil
		},
		Record: func(y model.Yes) (model.Target, error) {
			e := format.Entry{
				Kind: model.DocsKind, Entity: "docs:" + cur.profile,
				Changed: []model.FieldChange{{Field: omissionsField, After: model.Digest(OmissionDigest(cur.fields))}},
			}
			if cur.record.rulebook {
				e.After = model.Lifecycle{Status: model.Active}
			}
			return format.YesRecord(p.Tree, p.Schema, cur.record.root, history, e)(y)
		},
	}
	return NewChange(p, first.record.root, spec), nil, nil
}

// readAcceptance reads what a yes would accept: the fields the pages leave out
// now, for a folder that holds an export of the same profile.
func readAcceptance(ctx context.Context, p port.Ports, ask docsAsk) (docsAcceptance, error) {
	var none docsAcceptance
	want, names, err := readDocs(ctx, p, ask)
	if err != nil {
		return none, err
	}
	noExport := docsNotReady("%s holds no export of the profile %s: run gragas docs into it first", textSaid(names, copyPath(ask.Out)), textSaid(names, want.profile))
	folder, err := p.Tree.Open(ask.Out)
	if err != nil {
		return none, noExport
	}
	base, err := belowHistory(p, want.record.root, folder)
	if err != nil {
		return none, err
	}
	last, err := ReadRenderingManifest(p, folder)
	if err != nil {
		return none, maskErr(names, docsNotReady("%w", err))
	}
	if last == nil || len(last.Renderings) == 0 || last.Profile != want.profile {
		return none, noExport
	}
	if err := notOurs(last, want.nav); err != nil {
		return none, maskErr(names, docsNotReady("%w", err))
	}
	data, held, err := docsHeld(p, folder, RenderingManifestFile)
	if err != nil || !held {
		return none, errors.Join(noExport, err)
	}
	left := map[string]bool{}
	for _, page := range want.pages {
		for _, field := range page.Rendering.Omitted {
			left[field] = true
		}
	}
	got := docsAcceptance{record: want.record, last: *last, before: apply.DigestBytes(data), base: base,
		profile: want.profile, shown: textSaid(names, want.profile), fields: slices.Sorted(maps.Keys(left))}
	if len(got.fields) == 0 || slices.ContainsFunc(last.Accepted, func(a model.Acceptance) bool {
		return slices.Equal(a.Fields, got.fields) && recordedYes(got.profile, a, got.record.entries)
	}) {
		return none, nothingToAccept{}
	}
	return got, nil
}

// plan is the plan of the yes of who at the time at, given to command. It is
// made of the true profile, and the names list has its say in what is shown.
func (a docsAcceptance) plan(command, who string, at int64) model.Plan {
	const title = "left out by the profile "
	return model.Plan{
		Command: command,
		Delta: model.Delta{Changes: []model.Change{{Entity: "profile:" + a.profile, Field: "accepted omissions",
			After: strings.Join(a.fields, ", ")}}},
		Yes:      &model.Yes{Who: who, At: at, Command: command},
		Sections: []model.Section{{Title: title + a.profile, Lines: a.fields, Shown: &model.Section{Title: title + a.shown}}},
	}
}

// belowHistory is folder as a path below root, the root that holds the
// history.
func belowHistory(p port.Ports, root, folder model.Root) (string, error) {
	if folder == root {
		return "", nil
	}
	rel, err := p.Tree.Within(root, string(folder))
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrDocsOutside, err)
	}
	return rel, nil
}

// manifest is the manifest with the yes of who at the time at. An entry that no
// line of the history says accepts nothing and is taken out.
func (a docsAcceptance) manifest(who string, at int64) ([]byte, error) {
	m := a.last
	m.Accepted = append(slices.DeleteFunc(slices.Clone(m.Accepted), func(e model.Acceptance) bool {
		return !recordedYes(a.profile, e, a.record.entries)
	}), model.Acceptance{Fields: a.fields, Set: OmissionDigest(a.fields), Who: who,
		When: time.Unix(at, 0).UTC().Format("2006-01-02T15:04:05Z")})
	return EncodeRenderingManifest(&a.last, m)
}
