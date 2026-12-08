package coreapi

// gragas waive: the plan that adds one waiver to the project's waivers file
// (spec 16.6), checked against the release the project's lock names. The
// waiver is the team's record of an exception, so it is recorded for any
// rule, a must rule too; gragas never writes the tool's own suppression.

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

// WaiveAsk is what a waive is asked: the project found from Start, its pin at
// PinFile, read through Project, and the waiver Rule asks for.
type WaiveAsk struct {
	Start, PinFile string
	Project        ProjectAsk
	Rule           model.WaiveRule
}

// waiving is one reading of the project for a waive: where the waivers file
// is, the bytes it was read from and what the request makes of it.
type waiving struct {
	root   model.Root
	file   string
	data   []byte
	exists bool
	got    project.Waived
}

// Waive is the change that adds the waiver wa.Rule asks for to the project
// wa names. A request with a field missing or not what
// the waivers file holds is refused as usage, and a rule no id or alias of
// the locked release names is refused, as is a waivers file not in
// gragas's own form when a waiver is to be added; neither reads further. An active
// waiver of the same rule and path is a plan with nothing to do.
func Waive(ctx context.Context, p port.Ports, ask model.ChangeAsk, wa WaiveAsk) (*Change, *model.Refusal, error) {
	first, err := readWaiving(ctx, p, ask, wa)
	if r, refused, err := waiveRefusal(err); refused || err != nil {
		return nil, r, err
	}
	var cur waiving
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.file},
		Plan: func(ctx context.Context) (model.Plan, error) {
			w, err := readWaiving(ctx, p, ask, wa)
			if err != nil {
				return model.Plan{}, err
			}
			cur = w
			return w.plan(ask.Command), nil
		},
		Render: func(d model.Delta) ([]model.Target, error) {
			if len(d.Changes) == 0 {
				return nil, nil
			}
			t := model.Target{Path: cur.file, Data: project.RenderWaivers(cur.got.Next)}
			if cur.exists {
				t.Before = apply.DigestBytes(cur.data)
			}
			return []model.Target{t}, nil
		},
	}
	ch := NewChange(p, first.root, spec)
	ch.closing = func() (string, string) {
		return "waiver " + cur.got.Waiver.ID + " is recorded for " + cur.got.Waiver.Rule, ""
	}
	return ch, nil, nil
}

// waiveRefusal is err as the refusal a waive ends on: a field of the request
// is usage, and a rule the release does not hold refused.
func waiveRefusal(err error) (*model.Refusal, bool, error) {
	wr, ok := errors.AsType[*project.WaiveRefused](err)
	if !ok {
		return nil, false, err
	}
	w := model.Refused
	if wr.Field {
		w = model.Usage
	}
	r, nerr := model.NewRefusal(w, wr.Msg, nil, wr.Hint)
	if nerr != nil {
		nerr = fmt.Errorf("make the refusal: %w", nerr)
	}
	return &r, true, nerr
}

// readWaiving reads what the waive wa asks plans against: the project at its
// lock, the rules of the release the lock names and the waivers file as the
// tree holds it. A waivers file that does not parse is not ready, as for every
// command that reads it; an absent one holds no waivers.
func readWaiving(ctx context.Context, p port.Ports, ask model.ChangeAsk, wa WaiveAsk) (waiving, error) {
	pask, req := wa.Project, wa.Rule
	if err := ctx.Err(); err != nil {
		return waiving{}, err
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return waiving{}, err
	}
	if pask.Files.Waivers == "" {
		return waiving{}, errors.New("the command names no waivers file")
	}
	today := p.Clock.Now().UTC().Format("2006-01-02")
	// the fields first: a request that cannot be a waiver reads nothing
	if err := project.WaiveFields(req, today); err != nil {
		return waiving{}, fmt.Errorf("waive %s: %w", req.Rule, err)
	}
	l, err := loadAtLock(ctx, p, wa.Start, wa.PinFile, pask)
	if err != nil {
		return waiving{}, err
	}
	book, err := bookAtLock(ctx, p, l, pask)
	if err != nil {
		return waiving{}, err
	}
	w := waiving{root: l.Root, file: path.Join(l.Folder, pask.Files.Waivers)}
	var have model.Waivers
	w.data, err = p.Tree.Read(l.Root, w.file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		w.data = nil
	case err == nil:
		w.exists = true
		if have, err = project.ParseWaivers(w.file, w.data); err != nil {
			return waiving{}, projectNotReady(err)
		}
	default:
		return waiving{}, fmt.Errorf("read %s: %w", w.file, err)
	}
	if w.got, err = project.Waive(have, req, book.Rules, today, who); err != nil {
		return waiving{}, fmt.Errorf("waive %s: %w", req.Rule, err)
	}
	// a waiver to add writes the file whole, so a file not in gragas's own
	// form is refused; one already there writes nothing
	if w.exists && w.got.Already { // RED: a new waiver written into any file
		if err := project.WaiversInForm(w.file, w.data, have); err != nil {
			return waiving{}, fmt.Errorf("waive %s: %w", req.Rule, err)
		}
	}
	return w, nil
}

// plan is the plan of w: nothing to do when an active waiver covers the rule
// and the path already, and otherwise the one waiver added. The delta names
// the waiver by its id and rule, never its path: a path names the project's
// files, and the delta is what the journal keeps (S13).
func (w waiving) plan(command string) model.Plan {
	in := model.Input{Path: w.file}
	if w.exists {
		in.Digest = apply.DigestBytes(w.data)
	}
	out := model.Plan{Command: command, Inputs: []model.Input{in}}
	if w.got.Already {
		return out
	}
	x := w.got.Waiver
	out.Delta = model.Delta{Changes: []model.Change{{Entity: "waiver:" + x.ID, Field: "rule", After: x.Rule}}}
	lines := []string{
		"waiver " + x.ID + ": " + x.Rule + " waived for " + x.Path,
		"kind " + string(x.Kind) + ", owner " + x.Owner + ", expires " + x.Expiry,
	}
	if x.Ticket != "" {
		lines = append(lines, "ticket "+x.Ticket)
	}
	lines = append(lines, "created by "+x.Created.By+" on "+x.Created.On)
	where := w.file + ": one waiver added"
	if !w.exists {
		where = w.file + ": made, with one waiver"
	}
	out.Sections = []model.Section{
		{Title: "what changes", Lines: lines},
		{Title: "reason", Lines: []string{x.Reason}},
		{Title: "suppression", Lines: []string{
			"no plugin of this release gives the text of its tool's suppression yet, so none is printed",
			"write the tool's own suppression for " + x.Path + " by hand, citing " + x.ID + ", so a reader finds the waiver",
		}},
		{Title: "what is written where", Lines: []string{where}},
	}
	return out
}
