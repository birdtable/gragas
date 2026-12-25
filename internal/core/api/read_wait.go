package coreapi

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReadWait is how long one command waits, over all its reads, for a root that
// another run holds, and how long cache clear and prove --apply wait for the
// root lock. A read starts a tool, which may take half of it.
const ReadWait = 60 * time.Second

// readStep is how long a read waits between two tries.
const readStep = 250 * time.Millisecond

// Reads is how the read runs of one command take their turn on a root: the
// journal's Begin decides, and the root lock only orders those that wait. One
// Reads is one command's, so the bound is the command's and not each read's,
// and its turn on the root is taken by one read at a time.
type Reads struct {
	Lock port.Lock
	// Bound is what is left of the command's wait, and Step the wait between
	// two tries.
	Bound, Step time.Duration
	// Waiting, when set, is called once, after a quarter of the wait.
	Waiting func()
	// Unreleased, when set, is told of a root lock that could not be put
	// back. The read it was held for stands.
	Unreleased func(error)
	// Blocked is that the sandbox setting is netblock, so a run of a sandboxed
	// read is held by the network block.
	Blocked bool

	// runs keeps reads apart when Blocked: host/tool grants a held run its
	// folders on the ground that no program without a block is alive.
	runs sync.RWMutex
	// answers is the plugin calls already answered in this command.
	answers *answers
	// calls and programs are the command's bounds of plugin calls and of
	// programs at once.
	calls, programs slots

	holds  bool
	waited time.Duration
	said   bool
}

// NewReads is the Reads of a command that holds no root lock.
func NewReads(l port.Lock) *Reads {
	return &Reads{Lock: l, Bound: ReadWait, Step: readStep, answers: &answers{kept: map[canon.Digest]*keptAnswer{}},
		calls: make(slots, mostAtOnce), programs: make(slots, mostAtOnce)}
}

// Holding is r for a command that holds the root lock itself. Its caller says
// so from where the take succeeded: what Take answers is the same for this
// run's own hold and another's, so it is never guessed from that.
func (r *Reads) Holding() *Reads {
	if r == nil {
		return nil
	}
	r.holds = true
	return r
}

// journal is fj with a Begin that takes its turn. A nil Reads leaves fj as it
// is.
func (r *Reads) journal(ctx context.Context, fj port.FileJournal) port.FileJournal {
	if r == nil {
		return fj
	}
	return readJournal{FileJournal: fj, ctx: ctx, reads: r}
}

type readJournal struct {
	port.FileJournal
	ctx   context.Context
	reads *Reads
}

// Begin begins the run, trying again while another run is in the way and the
// command's wait lasts. With the root lock in hand, its own or taken here, a
// dead read's run is rolled back before the try. A take that fails for any
// reason is not the read's answer: Begin decides. A dead read's run is not
// waited for where its roll-back fails, or where the lock cannot be taken at
// all.
func (j readJournal) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	turn := &turn{reads: j.reads}
	for {
		locked, refused := turn.take(j.ctx, root)
		var rolled error
		if locked && j.dead(root) {
			rolled = rollBackRead(j.FileJournal, root)
		}
		ch, err := j.FileJournal.Begin(root, run, extra)
		if err == nil {
			return &heldRead{FileChange: ch, put: turn.put}, nil
		}
		openRun := errors.Is(err, port.ErrRunOpen) && rolled == nil && !refused
		inWay := errors.Is(err, port.ErrHeld) || openRun && (!locked || j.dead(root))
		if !inWay || !j.pause() {
			turn.put()
			return nil, errors.Join(err, rolled)
		}
	}
}

// turn is one read's hold of the root lock, taken where it is free.
type turn struct {
	reads *Reads
	hold  model.Hold
	taken bool
}

// take takes the lock where this command has it in neither way. It answers
// whether the lock is in hand, and whether the take failed for another reason
// than that it is held.
func (t *turn) take(ctx context.Context, root model.Root) (locked, refused bool) {
	if !t.reads.holds && !t.taken {
		h, err := t.reads.Lock.Take(ctx, root, model.RootLock)
		if err == nil {
			t.hold, t.taken = h, true
		}
		refused = err != nil && !errors.Is(err, port.ErrHeld)
	}
	return t.reads.holds || t.taken, refused
}

// put puts back a lock take took.
func (t *turn) put() {
	if !t.taken {
		return
	}
	t.taken = false
	if err := t.reads.Lock.Release(t.hold); err != nil && t.reads.Unreleased != nil {
		t.reads.Unreleased(err)
	}
}

// rollBackRead rolls a dead read's run back. A read that lives holds its run,
// so Recover refuses it, which is no failure here.
func rollBackRead(fj port.FileJournal, root model.Root) error {
	if err := fj.Recover(root); err != nil && !errors.Is(err, port.ErrHeld) {
		return fmt.Errorf("the run of a read that ended could not be rolled back: %w", err)
	}
	return nil
}

// dead is whether the root's journal holds a dead read's run and no other.
// A listing that fails finds none.
func (j readJournal) dead(root model.Root) bool {
	runs, err := j.Runs(root)
	return err == nil && onlyRead(runs)
}

// pause waits one step of the command's wait; false ends the tries, the wait
// used up or the command's ctx ended.
func (j readJournal) pause() bool {
	r := j.reads
	if r.Bound <= 0 || j.ctx.Err() != nil {
		return false
	}
	step := max(min(r.Step, r.Bound), 1)
	t := time.NewTimer(step)
	defer t.Stop()
	select {
	case <-j.ctx.Done():
		return false
	case <-t.C:
	}
	r.Bound -= step
	r.waited += step
	if !r.said && r.waited >= r.Bound/3 && r.Waiting != nil {
		r.said = true
		r.Waiting()
	}
	return true
}

// heldRead is a read's run, the root lock put back once its end is written.
type heldRead struct {
	port.FileChange
	put func()
}

func (h *heldRead) Done() error {
	defer h.put()
	return h.FileChange.Done()
}

func (h *heldRead) RollBack() error {
	defer h.put()
	return h.FileChange.RollBack()
}

// onlyRead is whether the one open run of runs is a read's that kept no file
// and carries no plan: its record's detail an object with the one member
// read, a string that is not empty. What cannot be decoded is no read. Such a
// run has nothing to put back, whether its process lives or not.
func onlyRead(runs []model.FileRun) bool {
	var open []model.FileRun
	for _, run := range runs {
		if run.Outcome == "" {
			open = append(open, run)
		}
	}
	if len(open) != 1 || len(open[0].Kept) != 0 || apply.ExtraOf(open[0]).Plan != "" {
		return false
	}
	v, err := canon.Decode(open[0].Extra)
	if err != nil {
		return false
	}
	o, ok := v.(canon.Object)
	if !ok {
		return false
	}
	detail, ok := o["detail"].(canon.Object)
	if !ok || len(detail) != 1 {
		return false
	}
	tool, ok := detail["read"].(canon.String)
	return ok && tool != ""
}

// take is the root lock, waited for up to r's bound; a nil r does not wait.
// What the wait here used is not taken off the bound, so a later read of the
// same command may wait as long again.
func (r *Reads) take(ctx context.Context, l port.Lock, root model.Root) (model.Hold, error) {
	if r == nil {
		return l.Take(ctx, root, model.RootLock)
	}
	return waitForRoot(r.Bound, r.Waiting)(ctx, l, root)
}

// settleDeadRead rolls back the run a dead read left and answers an
// OpenRecordError where a run is open after it: a live read of an engine that
// takes no lock, or a run that writes. Its caller holds the root lock, so a
// read that held it is dead.
func settleDeadRead(fj port.FileJournal, root model.Root) error {
	runs, err := fj.Runs(root)
	if err == nil && onlyRead(runs) {
		if err := rollBackRead(fj, root); err != nil {
			return err
		}
		runs, err = fj.Runs(root)
	}
	if err != nil {
		return fmt.Errorf("read the standing of runs: %w", err)
	}
	for _, run := range runs {
		if run.Outcome == "" {
			return &OpenRecordError{Run: run.ID}
		}
	}
	return nil
}
