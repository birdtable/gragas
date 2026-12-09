package coreapi

// gragas baseline: the plan that records one baseline in the project's
// baselines file, or lowers the count of one recorded (spec 16.7), checked
// against the release the project's lock names. The count is the person's:
// gragas runs no tool to count it, and a count may only fall
// (gates.ratchets.1). A tool's own baseline file is read, never written (S60).

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// BaselineAsk is what a baseline is asked: the project found from Start, its
// pin at PinFile, read through Project, and the count Count asks for.
type BaselineAsk struct {
	Start, PinFile string
	Project        ProjectAsk
	Count          model.CountBaseline
}

// baselining is one reading of the project for a baseline: where the
// baselines file is, the bytes it was read from and what the request makes
// of it.
type baselining struct {
	root   model.Root
	file   string
	data   []byte
	exists bool
	got    project.Counted
}

// Baseline is the change that records the baseline ba.Count asks for in the
// project ba names, or lowers the one of its id. A request with a field
// missing or not what the baselines file holds is refused as usage; a rule
// no id or alias of the locked release names, a count above the recorded
// one, a later zero-by, a baseline the tool's own file counts and a
// baselines file not in gragas's own form when it is to change are refused;
// none reads further. A request that changes nothing is a plan with nothing
// to do.
func Baseline(ctx context.Context, p port.Ports, ask model.ChangeAsk, ba BaselineAsk) (*Change, *model.Refusal, error) {
	first, err := readBaselining(ctx, p, ask, ba)
	if r, refused, err := baselineRefusal(err); refused || err != nil {
		return nil, r, err
	}
	var cur baselining
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.file},
		Plan: func(ctx context.Context) (model.Plan, error) {
			b, err := readBaselining(ctx, p, ask, ba)
			if err != nil {
				return model.Plan{}, err
			}
			cur = b
			return b.plan(ask.Command), nil
		},
		Render: func(d model.Delta) ([]model.Target, error) {
			if len(d.Changes) == 0 {
				return nil, nil
			}
			t := model.Target{Path: cur.file, Data: project.RenderBaselines(cur.got.Next)}
			if cur.exists {
				t.Before = apply.DigestBytes(cur.data)
			}
			return []model.Target{t}, nil
		},
	}
	ch := NewChange(p, first.root, spec)
	ch.closing = func() (string, string) {
		x := cur.got.Baseline
		if cur.got.Closed() {
			return "baseline " + x.ID + " is closed at zero for " + x.Rule, ""
		}
		return "baseline " + x.ID + " is recorded at " + strconv.Itoa(x.Count) + " for " + x.Rule, ""
	}
	return ch, nil, nil
}

// baselineRefusal is err as the refusal a baseline ends on: a field of the
// request is usage, and the rest refused.
func baselineRefusal(err error) (*model.Refusal, bool, error) {
	br, ok := errors.AsType[*project.BaselineRefused](err)
	if !ok {
		return nil, false, err
	}
	w := model.Refused
	if br.Field {
		w = model.Usage
	}
	r, nerr := model.NewRefusal(w, br.Msg, nil, br.Hint)
	if nerr != nil {
		nerr = fmt.Errorf("make the refusal: %w", nerr)
	}
	return &r, true, nerr
}

// readBaselining reads what the baseline ba asks plans against: the project
// at its lock, the rules of the release the lock names and the baselines file
// as the tree holds it. A baselines file that does not parse is not ready,
// as for every command that reads it; an absent one holds no baselines.
func readBaselining(ctx context.Context, p port.Ports, ask model.ChangeAsk, ba BaselineAsk) (baselining, error) {
	pask, req := ba.Project, ba.Count
	if err := ctx.Err(); err != nil {
		return baselining{}, err
	}
	who, err := recorded(ask.Who)
	if err != nil {
		return baselining{}, err
	}
	if pask.Files.Baselines == "" {
		return baselining{}, errors.New("the command names no baselines file")
	}
	today := p.Clock.Now().UTC().Format("2006-01-02")
	// the fields first: a request that cannot be a baseline reads nothing
	if err := project.BaselineFields(req, today); err != nil {
		return baselining{}, fmt.Errorf("baseline %s: %w", req.ID, err)
	}
	l, err := loadAtLock(ctx, p, ba.Start, ba.PinFile, pask)
	if err != nil {
		return baselining{}, err
	}
	book, err := bookAtLock(ctx, p, l, pask)
	if err != nil {
		return baselining{}, err
	}
	b := baselining{root: l.Root, file: path.Join(l.Folder, pask.Files.Baselines)}
	var have model.Baselines
	b.data, err = p.Tree.Read(l.Root, b.file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		b.data = nil
	case err == nil:
		b.exists = true
		if have, err = project.ParseBaselines(b.file, b.data); err != nil {
			return baselining{}, projectNotReady(err)
		}
	default:
		return baselining{}, fmt.Errorf("read %s: %w", b.file, err)
	}
	if b.got, err = project.CountBaseline(have, req, book.Rules, today, who); err != nil {
		return baselining{}, fmt.Errorf("baseline %s: %w", req.ID, err)
	}
	// a change writes the file whole, so a file not in gragas's own form is
	// refused; a request that changes nothing writes nothing
	if b.exists && !b.got.Already {
		if err := project.BaselinesInForm(b.file, b.data, have); err != nil {
			return baselining{}, fmt.Errorf("baseline %s: %w", req.ID, err)
		}
	}
	return b, nil
}

// plan is the plan of b: nothing to do when the request changes nothing the
// file holds, and otherwise the one baseline recorded or changed. The delta
// names the baseline by its id and what changed, never a path: a path names
// the project's files, and the delta is what the journal keeps (S13).
func (b baselining) plan(command string) model.Plan {
	in := model.Input{Path: b.file}
	if b.exists {
		in.Digest = apply.DigestBytes(b.data)
	}
	out := model.Plan{Command: command, Inputs: []model.Input{in}}
	if b.got.Already {
		return out
	}
	x, was := b.got.Baseline, b.got.Was
	entity := "baseline:" + x.ID
	var changes []model.Change
	var lines []string
	where := b.file + ": baseline " + x.ID + " changed"
	switch {
	case !b.got.Recorded:
		changes = append(changes, model.Change{Entity: entity, Field: "count", After: strconv.Itoa(x.Count)})
		lines = append(lines, "baseline "+x.ID+": "+x.Rule+" counted for "+x.Tool+" at "+strconv.Itoa(x.Count),
			"owner "+x.Owner+", zero by "+x.ZeroBy)
		where = b.file + ": one baseline added"
		if !b.exists {
			where = b.file + ": made, with one baseline"
		}
	default:
		lines = append(lines, "baseline "+x.ID+": "+x.Rule+" counted for "+x.Tool)
		if x.Count != was.Count {
			changes = append(changes, model.Change{Entity: entity, Field: "count", Before: strconv.Itoa(was.Count), After: strconv.Itoa(x.Count)})
			lines = append(lines, "count "+strconv.Itoa(was.Count)+" -> "+strconv.Itoa(x.Count))
		}
		if x.Owner != was.Owner {
			changes = append(changes, model.Change{Entity: entity, Field: "owner", Before: was.Owner, After: x.Owner})
			lines = append(lines, "owner "+was.Owner+" -> "+x.Owner)
		}
		if x.ZeroBy != was.ZeroBy {
			changes = append(changes, model.Change{Entity: entity, Field: "zero_by", Before: was.ZeroBy, After: x.ZeroBy})
			lines = append(lines, "zero by "+was.ZeroBy+" -> "+x.ZeroBy)
		}
	}
	state := "open: the count may only shrink"
	if b.got.Closed() {
		state = "closed at zero: the record stays"
	}
	lines = append(lines, "state "+state, "last counted by "+x.Counted.By+" on "+x.Counted.On)
	out.Delta = model.Delta{Changes: changes}
	out.Sections = []model.Section{
		{Title: "what changes", Lines: lines},
		{Title: "what is written where", Lines: []string{where}},
	}
	return out
}
