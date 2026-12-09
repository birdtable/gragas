package coreapi

// The project's ledgers, its own record files, the waivers and baselines
// files: each is changed by one command (waive, baseline) that reads it at
// the project's lock, plans against the release the lock names, and writes
// it whole.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ledgerFile is one reading of a project's ledger: the root the lock is
// in, the file's path there, the bytes it was read from and whether it was
// there.
type ledgerFile struct {
	root   model.Root
	file   string
	data   []byte
	exists bool
}

// ledger is r itself, so a reading that embeds it is a ledger reading.
func (r ledgerFile) ledger() ledgerFile { return r }

// input is the file as the plan read it: its path, and its digest when it
// was there.
func (r ledgerFile) input() model.Input {
	in := model.Input{Path: r.file}
	if r.exists {
		in.Digest = apply.DigestBytes(r.data)
	}
	return in
}

// ledgerKind is one kind of ledger, whose parsed form is F, asked a request
// Q that makes G of it. what is what the command calls the file. fields holds
// the request to the file on the date given, before anything is read, so a
// request that cannot be a record in it reads nothing. parse reads the file,
// apply makes the request of it, and inForm holds a file that is to be
// written whole to gragas's own form.
type ledgerKind[F, Q any, G interface{ Unchanged() bool }] struct {
	what   string
	fields func(req Q, today string) error
	parse  func(file string, data []byte) (F, error)
	apply  func(have F, req Q, rules []model.Rule, today, who string) (G, error)
	inForm func(file string, data []byte, have F) error
}

// waiversLedger is the waivers file, which waive adds to.
func waiversLedger() ledgerKind[model.Waivers, model.WaiveRule, project.Waived] {
	return ledgerKind[model.Waivers, model.WaiveRule, project.Waived]{
		what: "waivers", fields: project.WaiveFields, parse: project.ParseWaivers,
		apply: project.Waive, inForm: project.WaiversInForm,
	}
}

// baselinesLedger is the baselines file, which baseline records in and
// lowers.
func baselinesLedger() ledgerKind[model.Baselines, model.CountBaseline, project.Counted] {
	return ledgerKind[model.Baselines, model.CountBaseline, project.Counted]{
		what: "baselines", fields: project.BaselineFields, parse: project.ParseBaselines,
		apply: project.CountBaseline, inForm: project.BaselinesInForm,
	}
}

// ledgerAt is where a ledger command reads: the project found from start, its
// pin at pinFile, read through pask, and the ledger's file name there. label
// begins every refusal's error ("waive go.errors.1").
type ledgerAt struct {
	start, pinFile string
	pask           ProjectAsk
	name, label    string
}

// readLedger reads the ledger k at at, and what req makes of it: the project
// at its lock, the rules of the release the lock names and the ledger as the
// tree holds it. A file that does not parse is not ready, as for every
// command that reads it; an absent one holds no records. A change writes the
// file whole, so a file not in gragas's own form is refused; a request that
// changes nothing writes nothing.
func readLedger[F, Q any, G interface{ Unchanged() bool }](ctx context.Context, p port.Ports, ask model.ChangeAsk, k ledgerKind[F, Q, G], at ledgerAt, req Q) (ledgerFile, G, error) {
	var got G
	if err := ctx.Err(); err != nil {
		return ledgerFile{}, got, err
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return ledgerFile{}, got, err
	}
	if at.name == "" {
		return ledgerFile{}, got, fmt.Errorf("the command names no %s file", k.what)
	}
	today := p.Clock.Now().UTC().Format("2006-01-02")
	if err := k.fields(req, today); err != nil {
		return ledgerFile{}, got, fmt.Errorf("%s: %w", at.label, err)
	}
	l, err := loadAtLock(ctx, p, at.start, at.pinFile, at.pask)
	if err != nil {
		return ledgerFile{}, got, err
	}
	book, err := bookAtLock(ctx, p, l, at.pask)
	if err != nil {
		return ledgerFile{}, got, err
	}
	r := ledgerFile{root: l.Root, file: path.Join(l.Folder, at.name)}
	var have F
	r.data, err = p.Tree.Read(l.Root, r.file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		r.data = nil
	case err == nil:
		r.exists = true
		if have, err = k.parse(r.file, r.data); err != nil {
			return ledgerFile{}, got, projectNotReady(err)
		}
	default:
		return ledgerFile{}, got, fmt.Errorf("read %s: %w", r.file, err)
	}
	if got, err = k.apply(have, req, book.Rules, today, who); err != nil {
		return ledgerFile{}, got, fmt.Errorf("%s: %w", at.label, err)
	}
	if r.exists && !got.Unchanged() {
		if err := k.inForm(r.file, r.data, have); err != nil {
			return ledgerFile{}, got, fmt.Errorf("%s: %w", at.label, err)
		}
	}
	return r, got, nil
}

// ledgerWrite is how a ledger command plans and writes its reading R: the
// reading made again inside the plan, the plan of a reading, the bytes it
// writes the file whole with, and the closing words.
type ledgerWrite[R interface{ ledger() ledgerFile }] struct {
	read    func(context.Context) (R, error)
	plan    func(R) model.Plan
	render  func(R) []byte
	closing func(R) string
}

// ledgerChange is the change rw makes of the ledger: read once to find
// the root and the file, and again inside the plan, so the plan is the file
// as it stands at the lock. A refusal of the request ends it before any plan.
func ledgerChange[R interface{ ledger() ledgerFile }](ctx context.Context, p port.Ports, ask model.ChangeAsk, rw ledgerWrite[R]) (*Change, *model.Refusal, error) {
	first, err := rw.read(ctx)
	if r, refused, err := ledgerRefusal(err); refused || err != nil {
		return nil, r, err
	}
	var cur R
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.ledger().file},
		Plan: func(ctx context.Context) (model.Plan, error) {
			r, err := rw.read(ctx)
			if err != nil {
				return model.Plan{}, err
			}
			cur = r
			return rw.plan(r), nil
		},
		Render: func(d model.Delta) ([]model.Target, error) {
			if len(d.Changes) == 0 {
				return nil, nil
			}
			f := cur.ledger()
			t := model.Target{Path: f.file, Data: rw.render(cur)}
			if f.exists {
				t.Before = apply.DigestBytes(f.data)
			}
			return []model.Target{t}, nil
		},
	}
	ch := NewChange(p, first.ledger().root, spec)
	ch.closing = func() (string, string) { return rw.closing(cur), "" }
	return ch, nil, nil
}

// ledgerRefusal is err as the refusal a ledger command ends on: a field of
// the request is usage, and the rest, a rule the release does not hold
// among them, refused.
func ledgerRefusal(err error) (*model.Refusal, bool, error) {
	var msg, hint string
	var field bool
	if wr, ok := errors.AsType[*project.WaiveRefused](err); ok {
		msg, hint, field = wr.Msg, wr.Hint, wr.Field
	} else if br, ok := errors.AsType[*project.BaselineRefused](err); ok {
		msg, hint, field = br.Msg, br.Hint, br.Field
	} else {
		return nil, false, err
	}
	w := model.Refused
	if field {
		w = model.Usage
	}
	r, nerr := model.NewRefusal(w, msg, nil, hint)
	if nerr != nil {
		nerr = fmt.Errorf("make the refusal: %w", nerr)
	}
	return &r, true, nerr
}
