package root

// The lock and the run record around a run that writes (cli.commands.3),
// through the ports cmd/gragas fills. A run that writes holds the run lock
// of its root for its life, so two writing runs of one root never write at
// once and runs of two roots never wait on each other; each line of the run
// log, which every root's runs append to, is written under the log lock,
// waited for and held for the lines being written and no longer.
//
// A line whose wait for the lock fails is kept, and written, in the order the
// lines came, under the next hold that is taken, so the closing line's hold
// leaves the record whole (cli.commands.3). The opening line is the one that
// is not kept, on purpose: the run's id comes of it, and the run's files name
// that id from their first write, so a record opened later would carry an id
// they do not name. A run whose wait for Begin fails writes with no record,
// as one whose Begin cannot write does, and finish says so.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/legacy"
)

// LogWait is how long a run waits for another that holds the log lock
// before it gives up this wait: another run holds it only while it writes
// its own lines. The adapter's Wait holds the Lock's own mutex for as long as
// it waits, so every other Take, Wait and Release on the same Lock waits with
// it, up to LogWait. The recorder is the only waiter of a run, and calls the
// Lock from one goroutine; a second waiter would need a Lock of its own.
const LogWait = 5 * time.Second

// recorder is this process's run, once it is known to be one that writes.
type recorder struct {
	cfg     config.Config
	folders port.Tree
	lock    port.Lock
	runs    legacy.Runs
	argv    []string
	build   string
	// ctx is the run's, from claim, with its cancel cut away: a run stopped
	// with Ctrl+C still closes its record.
	ctx  context.Context
	held model.Hold
	h    legacy.Run
	// kept are the lines of the record not yet written, oldest first.
	kept []func()
	// waitErr is the last wait for the log lock that failed, said at finish
	// when a line is still unwritten, and releaseErr the first release of it
	// that failed.
	waitErr, releaseErr error
}

// claim takes the run lock of the root and opens the run's record, before
// the first write. The record opens here rather than at the first change,
// so a run that writes and then fails has an id to quote. dir is the
// folder -C names, "" when the command has no -C, which is the working
// folder, and the lock holds the state folder apart from it. It returns the
// ending of the run when it may not write, nil when it may.
func (r *recorder) claim(ctx context.Context, dir string) *ending {
	if r.held != (model.Hold{}) {
		return nil
	}
	if r.cfg.StateDir == "" {
		why, fix := noStateFolder()
		return &ending{word: model.NotReady, what: why, next: fix}
	}
	root, err := r.folders.Open(dir)
	if err != nil {
		return &ending{word: model.Failed, what: "the folder " + dirName(dir) + " the run writes in could not be opened: " + err.Error()}
	}
	h, err := r.lock.Take(ctx, root, model.RunLock)
	switch {
	case err != nil && ctx.Err() != nil:
		// Stopped before the lock was taken: nothing was taken, begun or
		// written.
		again := joinArgv(r.argv)
		return &ending{word: model.Failed, what: "stopped by a signal before the run lock was taken; nothing was written. Run it again: `" + again + "`", next: again}
	case errors.Is(err, port.ErrCarried):
		// The state folder lies in a folder another person may have
		// written: nothing was taken or begun, and the run is refused, not
		// failed, as a lock another account owns is. The refusal names the
		// folder and the fix.
		return &ending{word: model.Refused, what: err.Error(), next: carriedFix + joinArgv(r.argv)}
	case errors.Is(err, port.ErrHeld):
		return &ending{word: model.Busy, what: "another gragas run is writing in " + string(root) + " (" + err.Error() + ")", next: "let it finish, then run this again: " + joinArgv(r.argv)}
	case errors.Is(err, port.ErrNotOwner):
		// The lock is in a folder another account owns: nothing was taken,
		// and nothing is recorded, as busy.
		return &ending{word: model.Refused, what: err.Error(), next: "run this again as the account that owns that folder: " + joinArgv(r.argv)}
	case err != nil:
		return &ending{word: model.Failed, what: "the run lock of " + string(root) + " could not be taken: " + err.Error()}
	}
	r.held, r.ctx = h, context.WithoutCancel(ctx)
	r.underLog(ctx, func() { r.h = r.runs.Begin(r.cfg.RunLog(), r.argv, r.build) })
	return nil
}

// dirName is dir as the run named it, the working folder for "".
func dirName(dir string) string {
	if dir == "" {
		return "."
	}
	return dir
}

// logged writes one line of the run log, after every line kept before it. A
// wait for the log lock that fails writes none of them and keeps them all.
func (r *recorder) logged(ctx context.Context, line func()) {
	r.kept = append(r.kept, line)
	r.underLog(ctx, r.replay)
}

// replay writes the kept lines, oldest first. A line leaves the list before it
// is written, so one that panics is not written again by the run's last line.
func (r *recorder) replay() {
	for len(r.kept) > 0 {
		line := r.kept[0]
		r.kept = r.kept[1:]
		line()
	}
}

// underLog runs write under the log lock, waiting up to LogWait for another
// run that holds it. ctx's cancel is cut away, so a run stopped by a signal
// still writes its last line. A wait that fails runs nothing.
func (r *recorder) underLog(ctx context.Context, write func()) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), LogWait)
	defer cancel()
	h, err := r.lock.Wait(ctx, r.held.Root, model.LogLock)
	if err != nil {
		r.waitErr = err
		return
	}
	// Released by defer, so a write that panics leaves the lock free for
	// the run's last line, which the panic's ending writes.
	defer func() {
		if err := r.lock.Release(h); err != nil && r.releaseErr == nil {
			r.releaseErr = err
		}
	}()
	write()
}

// change records a write that is really made.
func (r *recorder) change(line string) {
	if r.h != nil {
		r.logged(r.ctx, func() { r.h.Change(line) })
	}
}

// id is the run's id, "" when nothing is recorded.
func (r *recorder) id() string {
	if r.h == nil {
		return ""
	}
	return r.h.ID()
}

// finish closes the record with the word the run ended on, and drops the lock.
// died is the last error said when no closing word was drawn. warn says what
// could not be recorded or released.
func (r *recorder) finish(ctx context.Context, code int, ended *ending, died string, warn func(format string, a ...any)) {
	if r.h != nil {
		word, what := "", ""
		switch {
		case ended != nil:
			word, what = string(ended.word), ended.what
		case code != exit.Done && died != "":
			word, what = string(model.Failed), died
		}
		r.logged(ctx, func() { r.h.Finish(code, word, what) })
		if err := r.h.Err(); err != nil {
			warn("this run's record could not be written to %s: %v", r.cfg.RunLog(), err)
		}
	}
	switch {
	case r.h == nil && r.waitErr != nil:
		warn("this run has no record: its opening line was not written to %s: %v", r.cfg.RunLog(), r.waitErr)
	case len(r.kept) > 0:
		warn("the last %d lines of this run's record were not written to %s: %v", len(r.kept), r.cfg.RunLog(), r.waitErr)
	}
	if r.releaseErr != nil {
		warn("the log lock could not be released: %v", r.releaseErr)
	}
	if r.held != (model.Hold{}) {
		if err := r.lock.Release(r.held); err != nil {
			warn("the run lock of %s could not be released: %v", r.held.Root, err)
		}
	}
}

// carriedFix is the start of the line a run refused on port.ErrCarried ends
// on, the recorder's and cache list's alike; the run's own argv follows it.
const carriedFix = "point the state folder at a folder outside every project and outside gragas's cache, then run this again: "

// joinArgv is argv as a person types it again.
func joinArgv(argv []string) string { return strings.Join(argv, " ") }

// wayBack records how the run is put back, for a person to read in the
// record.
func (r *recorder) wayBack(u legacy.Undo) {
	if r.h != nil {
		r.logged(r.ctx, func() { r.h.WayBack(u) })
	}
}
