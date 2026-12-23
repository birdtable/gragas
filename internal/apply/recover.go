package apply

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// An Interrupted is an open run of a root: one that began in the file
// journal and never ended, because it was killed, lost its power or could
// not finish its own roll-back (architecture 5.2, A37).
type Interrupted struct {
	// Run is its run id, Command the command as it was typed and Plan its
	// plan digest, as its extra gave them.
	Run     string
	Command string
	Plan    string
}

// A Recovery is one open run a writing command rolled back before its own
// plan, for it to say so.
type Recovery struct {
	// Run and Command are the interrupted run's.
	Run     string
	Command string
}

// ExtraOf is the extra run began with, read back. An extra that does not
// read as one is the zero value: the run is still listed by its id.
func ExtraOf(run model.FileRun) model.RunExtra {
	v, err := canon.Decode(run.Extra)
	o, ok := v.(canon.Object)
	if len(run.Extra) == 0 || err != nil || !ok {
		return model.RunExtra{}
	}
	str := func(k string) string {
		if s, isStr := o[k].(canon.String); isStr {
			return string(s)
		}
		return ""
	}
	e := model.RunExtra{
		Command: str("command"), Plan: str("plan"), Engine: str("engine"), Word: str("word"),
		File: str("file"), Agreed: str("agreed"), Planned: str("planned"),
	}
	if ids, isList := o["recovered"].(canon.Array); isList {
		for _, id := range ids {
			if s, isStr := id.(canon.String); isStr {
				e.Recovered = append(e.Recovered, string(s))
			}
		}
	}
	if d, has := o["detail"]; has {
		if b, err := canon.Encode(d, canon.Canonical); err == nil {
			e.Detail = b
		}
	}
	return e
}

// Open answers the open runs of root, oldest first: each run of the file
// journal with no outcome. A run that was ended done is closed, so rolling
// back leaves the root before the plan or after it, the two states A37
// allows.
func Open(_ context.Context, p port.Ports, root model.Root) ([]Interrupted, error) {
	runs, err := p.FileJournal.Runs(root)
	if err != nil {
		return nil, fmt.Errorf("the journal could not be read: %w", err)
	}
	return openOf(runs), nil
}

// openOf is the runs with no outcome, oldest first: Runs answers the newest
// first.
func openOf(runs []model.FileRun) []Interrupted {
	var out []Interrupted
	for _, run := range slices.Backward(runs) {
		if run.Outcome != "" {
			continue
		}
		e := ExtraOf(run)
		out = append(out, Interrupted{Run: run.ID, Command: e.Command, Plan: e.Plan})
	}
	return out
}

// recoverOpen rolls back the open run of the root under this run's lock,
// through the file journal's Recover, before the run plans. One that cannot
// be rolled back ends this run "failed" and stays open; nothing of this
// run's own is written. Each run rolled back is named in this run's extra.
//
// A run id the journal holds already is refused first: a run id names one
// run.
func (r *run) recoverOpen() (Outcome, bool) {
	runs, err := r.p.FileJournal.Runs(r.root)
	if err != nil {
		return r.fail(FailJournal, fmt.Errorf("the journal could not be read: %w", err)), false
	}
	if slices.ContainsFunc(runs, func(run model.FileRun) bool { return run.ID == r.s.Run }) {
		return r.fail(FailWiring, fmt.Errorf("run id %s is in the journal already, and a run id names one run", r.s.Run)), false
	}
	open := openOf(runs)
	if len(open) == 0 {
		return Outcome{}, true
	}
	err = r.p.FileJournal.Recover(r.root)
	if errors.Is(err, port.ErrNotOwner) {
		return r.notMine(fmt.Errorf("%s was interrupted and is still open: %w", runsOf(open, r.s.Said), err)), false
	}
	if err != nil {
		return r.fail(FailRecover, fmt.Errorf("%s was interrupted and is still open: %w", runsOf(open, r.s.Said), err)), false
	}
	for _, o := range open {
		r.out.Recovered = append(r.out.Recovered, Recovery{Run: o.Run, Command: o.Command})
		r.recovered = append(r.recovered, o.Run)
	}
	return Outcome{}, true
}

// undo rolls this run back through its live change, the file journal's
// roll-back, and ends failed as it was ending. A roll-back that cannot finish
// leaves the run open for the next command that writes here, and says why.
func (r *run) undo() Outcome {
	err := r.ch.RollBack()
	r.ch = nil
	if err != nil {
		r.out.Cause = errors.Join(r.out.Cause,
			fmt.Errorf("the roll-back did not finish, and the run stays open for the next command that writes here: %w", err))
		return r.out
	}
	r.out.RolledBack = true
	return r.out
}

// A Check is the open-record check of one command (A37): the run id a
// failure carries, the command as it was typed, for the hint of busy, and
// the line that recovers an interrupted run, which "not ready" names as its
// hint. The recovery line is the caller's to give, never prose made here.
type Check struct {
	Run     string
	Command string
	Recover string
	// Said is a Spec's Said.
	Said func(command string) string
}

// Ready is the check every composition makes before it reads a root (A37,
// architecture 5.2): ok when no record of the root is open. An open record
// whose root lock another run holds is that run writing now, and ends
// "busy". One whose lock is free was interrupted, which the journal read
// again under the lock confirms, and ends "not ready", naming each such run
// and with c.Recover as the line to type: a reading command never reads a
// half-applied tree. The lock is put back before Ready answers. A refusal
// changes nothing, so it writes nothing: the open run blocks every Begin.
func Ready(ctx context.Context, p port.Ports, root model.Root, c Check) (Outcome, bool) {
	r := &run{ctx: ctx, p: p, root: root, s: Spec{Run: c.Run, Command: c.Command}, out: Outcome{Run: c.Run}}
	if c.Run == "" || c.Command == "" || c.Recover == "" {
		return r.fail(FailWiring, errors.New("the check needs a run id, the command and the line that recovers")), false
	}
	st, err := Stand(ctx, p, root)
	if se, ok := errors.AsType[*StandError](err); ok {
		return r.fail(se.Kind, se.Err), false
	}
	if err != nil {
		return r.notMine(err), false
	}
	switch {
	case len(st.Open) == 0:
		return r.out, true
	case st.Held != nil:
		return r.refusal(model.Busy, st.Says(c.Said), nil,
			"wait for the other run to end, then type "+c.Command+" again"), false
	}
	return r.refusal(model.NotReady, st.Says(c.Said), nil, c.Recover), false
}

// A Standing is what the journal and the root lock say of a root's open
// records (A37, architecture 5.2): none, a run writing the root now, or runs
// that were interrupted.
type Standing struct {
	// Open are the runs with a record and no close, oldest first. None is a
	// root a command may read.
	Open []Interrupted
	// Held is what the lock said of its holder when another run holds the
	// root lock: Open is that run writing now, busy, and not interrupted.
	Held error
}

// Says is the sentence of a standing with open runs: busy or interrupted,
// naming each run, its command as said gives it (a Spec's Said).
func (s Standing) Says(said func(command string) string) string {
	if s.Held != nil {
		return s.Held.Error() + ": " + runsOf(s.Open, said) + " is writing this root now"
	}
	return runsOf(s.Open, said) + " was interrupted and its record is open, so the files may be half written"
}

// A StandError is a standing that could not be found, and the kind of
// failure it is: the journal could not be read, or the lock could not be
// taken or put back.
type StandError struct {
	Kind model.Kind
	Err  error
}

func (e *StandError) Error() string { return e.Err.Error() }
func (e *StandError) Unwrap() error { return e.Err }

// Stand is the standing of root, and writes nothing: the journal's open
// runs, and when there are any, whether a run holds the root lock now. One
// that does is writing them; when the lock is free it is taken, the journal
// is read again under it, so a run that closed in between is not called
// interrupted, and the lock is put back. Ready is Stand and its refusal;
// a reading command asks Stand alone. A folder of another account
// is the lock's port.ErrNotOwner, as it is; any other failure is a
// *StandError.
func Stand(ctx context.Context, p port.Ports, root model.Root) (Standing, error) {
	open, err := Open(ctx, p, root)
	if err != nil {
		return Standing{}, &StandError{FailJournal, err}
	}
	if len(open) == 0 {
		return Standing{}, nil
	}
	hold, err := p.Lock.Take(ctx, root, model.RootLock)
	switch {
	case errors.Is(err, port.ErrHeld):
		return Standing{Open: open, Held: err}, nil
	case errors.Is(err, port.ErrNotOwner):
		return Standing{}, err
	case err != nil:
		return Standing{}, &StandError{FailLock, err}
	}
	open, err = Open(ctx, p, root)
	if rerr := p.Lock.Release(hold); rerr != nil {
		return Standing{}, &StandError{FailLock, errors.Join(fmt.Errorf("the lock could not be put back: %w", rerr), err)}
	}
	if err != nil {
		return Standing{}, &StandError{FailJournal, err}
	}
	return Standing{Open: open}, nil
}

// runsOf names the open runs, oldest first: "run <id> (<command>)", with each
// command as said gives it (a Spec's Said).
func runsOf(open []Interrupted, said func(command string) string) string {
	names := make([]string, 0, len(open))
	for _, o := range open {
		command := o.Command
		if said != nil {
			command = said(command)
		}
		names = append(names, fmt.Sprintf("run %s (%s)", o.Run, command))
	}
	return strings.Join(names, " and ")
}
