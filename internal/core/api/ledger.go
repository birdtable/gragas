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

// skipLedger is the pin, which waive adds a skip line to. It is spliced, so it
// need be in no form of gragas's.
func skipLedger(p port.Ports) ledgerKind[model.Pin, model.WaiveRule, project.Waived] {
	return ledgerKind[model.Pin, model.WaiveRule, project.Waived]{
		what: "pin", fields: project.WaiveFields,
		parse: func(file string, data []byte) (model.Pin, error) { return project.ParsePin(p.FileNames, file, data) },
		apply: func(pin model.Pin, req model.WaiveRule, rules []model.Rule, today, _ string) (project.Waived, error) {
			return project.Waive(pin.Skips, req, rules, today)
		},
		inForm: func(string, []byte, model.Pin) error { return nil },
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

// LedgerAsk is where a ledger command is asked to change the project: the
// project found from Start, its pin at PinFile, read through Project. Waive
// and Baseline each take one, with the entry they are asked for.
type LedgerAsk struct {
	Start, PinFile string
	Project        ProjectAsk
}

// at is where la reads for the ledger whose file the project names name,
// each refusal's error beginning with label.
func (la LedgerAsk) at(name, label string) ledgerAt {
	return ledgerAt{start: la.Start, pinFile: la.PinFile, pask: la.Project, name: name, label: label}
}

// ledgerAt is where a ledger command reads: the project found from start, its
// pin at pinFile, read through pask, and the ledger's file name there. label
// begins every refusal's error ("waive go.errors.1").
type ledgerAt struct {
	start, pinFile string
	pask           ProjectAsk
	name, label    string
}

// ledgerRead is one reading of a ledger: the file as it was read and what
// the request makes of it, G.
type ledgerRead[G any] struct {
	ledgerFile
	got G
}

// ledgerAsk is one ledger command's ask: the ledger kind, where it is
// read, and the request req.
type ledgerAsk[F, Q any, G interface{ Unchanged() bool }] struct {
	kind ledgerKind[F, Q, G]
	at   ledgerAt
	req  Q
	// held refuses a request the project found cannot hold, before its
	// release is read; nil refuses none.
	held func(project.Loaded) error
}

// readLedger reads the ledger la asks for, and what its request makes of it: the project
// at its lock, the rules of the release the lock names and the ledger as the
// tree holds it. A file that does not parse is not ready, as for every
// command that reads it; an absent one holds no records. A change writes the
// file whole, so a file not in gragas's own form is refused; a request that
// changes nothing writes nothing. A release gragas refuses is a *ledgerStop;
// one that is not there is not ready.
func readLedger[F, Q any, G interface{ Unchanged() bool }](ctx context.Context, p port.Ports, ask model.ChangeAsk, la ledgerAsk[F, Q, G], mask func(string) string) (ledgerRead[G], error) {
	k, at, req := la.kind, la.at, la.req
	var got G
	var none ledgerRead[G]
	if err := ctx.Err(); err != nil {
		return none, err
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return none, err
	}
	if at.name == "" {
		return none, fmt.Errorf("the command names no %s file", k.what)
	}
	today := p.Clock.Now().UTC().Format("2006-01-02")
	if err := k.fields(req, today); err != nil {
		return none, refusedAt(at.label, err, mask)
	}
	l, err := loadAtLock(ctx, p, at.start, at.pinFile, at.pask)
	if hint, refused := copyHint(err); refused {
		return none, &ledgerStop{msg: Reason(err), wayOn: toType(hint), cause: err} // masked where it was loaded
	}
	if err != nil {
		return none, err
	}
	if la.held != nil {
		if err := la.held(l); err != nil {
			return none, err
		}
	}
	book, err := bookAtLock(ctx, p, l, at.pask)
	if RefusedRelease(err) {
		return none, &ledgerStop{msg: saidSentence(Reason(err), mask), wayOn: advise(saidSentence(lockedHint(err, l), mask)), cause: err}
	}
	if err != nil {
		return none, err
	}
	r := ledgerFile{root: l.Root, file: path.Join(l.Folder, at.name)}
	// a second record beside an old one would leave the old one's content behind
	if old, there := oldRecord(p.Tree, l, at.name); there {
		return none, fmt.Errorf("%s: %w", at.label, &unreadRecord{msg: saidSentence(unread(old), mask), wayOn: advise(saidSentence(carryOver(old, r.file), mask))})
	}
	var have F
	r.data, err = p.Tree.Read(l.Root, r.file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		r.data = nil
	case err == nil:
		r.exists = true
		if have, err = k.parse(r.file, r.data); err != nil {
			return none, projectNotReady(maskedRefusal(p.Owned, at.pask.NamesFile, err))
		}
	default:
		return none, fmt.Errorf("read %s: %w", r.file, err)
	}
	if got, err = k.apply(have, req, book.Rules, today, who); err != nil {
		return none, refusedAt(at.label, err, mask)
	}
	if r.exists && !got.Unchanged() {
		if err := k.inForm(r.file, r.data, have); err != nil {
			return none, refusedAt(at.label, err, mask)
		}
	}
	return ledgerRead[G]{ledgerFile: r, got: got}, nil
}

// refusedAt is err under label, each word its refusals quote as mask has it.
func refusedAt(label string, err error, mask func(string) string) error {
	quotes, _ := apart(err)
	for _, q := range quotes {
		q.Mask(mask)
	}
	return fmt.Errorf("%s: %w", label, err)
}

// ledgerWrite is how a ledger command plans and writes what its request
// makes of the file, G: the plan of a reading for the command named, the
// bytes it writes the file with, and the closing words. A plan may
// read more than the ledger (waive opens the plugins for their suppression),
// so it takes the plan's context and may end it with an error. The names list
// hides its names in what a screen shows of the plan, and in the closing words.
type ledgerWrite[G any] struct {
	plan    func(ctx context.Context, r ledgerRead[G], command string, mask func(string) string) (model.Plan, error)
	render  func(was []byte, g G) ([]byte, error)
	closing func(g G, say func(string) string) string
	// unchanged, when set, is what a run with nothing to write still names.
	unchanged func(r ledgerRead[G], mask func(string) string) string
}

// ledgerChange is the change la asks of its ledger, as rw plans and writes
// it: read once to find the root and the file, and again inside
// the plan, so the plan is the file as it stands at the lock. A refusal of the request ends it before any plan,
// and a names list that cannot be read before the request is looked at.
func ledgerChange[F, Q any, G interface{ Unchanged() bool }](ctx context.Context, p port.Ports, ask model.ChangeAsk, la ledgerAsk[F, Q, G], rw ledgerWrite[G]) (*Change, *model.Refusal, error) {
	mask, err := planWords(p.Owned, la.at.pask.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	first, err := readLedger(ctx, p, ask, la, mask)
	if r, refused, err := ledgerRefusal(err); refused || err != nil {
		return nil, r, err
	}
	var cur ledgerRead[G]
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.file},
		Plan: func(ctx context.Context) (model.Plan, error) {
			r, err := readLedger(ctx, p, ask, la, mask)
			if err != nil {
				return model.Plan{}, err
			}
			cur = r
			return rw.plan(ctx, r, ask.Command, mask)
		},
		Render: func(d model.Delta) ([]model.Target, error) {
			if len(d.Changes) == 0 {
				return nil, nil
			}
			data, err := rw.render(cur.data, cur.got)
			if err != nil {
				return nil, pinRefused(err)
			}
			t := model.Target{Path: cur.file, Data: data}
			if cur.exists {
				t.Before = apply.DigestBytes(cur.data)
			}
			return []model.Target{t}, nil
		},
	}
	ch := NewChange(p, first.root, spec)
	ch.closing = func() (string, string) { return rw.closing(cur.got, mask), "" }
	if rw.unchanged != nil {
		ch.unchanged = func() string { return rw.unchanged(cur, mask) }
	}
	return ch, nil, nil
}

// pinRefused is err as a refusal where a writer of the pin refused the file,
// and err itself otherwise.
func pinRefused(err error) error {
	if fe, ok := errors.AsType[*project.FileError](err); ok {
		return &apply.RefusedError{Reason: fe.Error()}
	}
	return err
}

// ledgerRefusal is err as the refusal a ledger command ends on: a field of
// the request is usage, and the rest, a rule the release does not hold and
// a release gragas refuses among them, refused.
func ledgerRefusal(err error) (*model.Refusal, bool, error) {
	var msg string
	var way wayOn
	var field bool
	if wr, ok := errors.AsType[*project.WaiveRefused](err); ok {
		msg, way, field = wr.Msg, wayOn{wr.Hint, wr.Advice}, wr.Field
	} else if br, ok := errors.AsType[*project.BaselineRefused](err); ok {
		msg, way, field = br.Msg, wayOn{br.Hint, br.Advice}, br.Field
	} else if ur, ok := errors.AsType[*unreadRecord](err); ok {
		msg, way = ur.msg, ur.wayOn
	} else if stop, ok := errors.AsType[*ledgerStop](err); ok {
		msg, way = stop.msg, stop.wayOn
	} else {
		return nil, false, err
	}
	w := model.Refused
	if field {
		w = model.Usage
	}
	return way.refusal(w, msg)
}
