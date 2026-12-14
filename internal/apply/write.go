package apply

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// extra is the run's extra for Begin, in canonical form: what the run is,
// and the word and file of a run that ends before it writes.
func (r *run) extra(e model.RunExtra) ([]byte, error) {
	e.Command, e.Engine = r.s.Command, r.s.Engine
	if r.plan.Digest != "" {
		e.Plan = string(r.plan.Digest)
	}
	e.Recovered = r.recovered
	return ExtraBytes(e)
}

// ExtraBytes is e in canonical form, each empty field left out: the extra a
// run of the file journal begins with.
func ExtraBytes(e model.RunExtra) ([]byte, error) {
	o := canon.Object{"command": canon.String(e.Command)}
	for k, v := range map[string]string{"plan": e.Plan, "engine": e.Engine, "word": e.Word, "file": e.File, "agreed": e.Agreed, "planned": e.Planned} {
		if v != "" {
			o[k] = canon.String(v)
		}
	}
	if len(e.Recovered) > 0 {
		a := canon.Array{}
		for _, id := range e.Recovered {
			a = append(a, canon.String(id))
		}
		o["recovered"] = a
	}
	if len(e.Detail) > 0 {
		v, err := canon.Decode(e.Detail)
		if err != nil {
			return nil, fmt.Errorf("the run's detail is not one JSON value: %w", err)
		}
		o["detail"] = v
	}
	b, err := canon.Encode(o, canon.Canonical)
	if err != nil {
		return nil, fmt.Errorf("the run's extra has no canonical form: %w", err)
	}
	return b, nil
}

// begin begins this run in the file journal with e as its extra: the intent,
// written before the first effect (architecture 5, step 4).
func (r *run) begin(e model.RunExtra) error {
	b, err := r.extra(e)
	if err != nil {
		return err
	}
	ch, err := r.p.FileJournal.Begin(r.root, r.s.Run, b)
	if err != nil {
		return err
	}
	r.ch = ch
	return nil
}

// done ends the live change done and clears it (go.concurrency.5). A Done
// that fails leaves the change for RollBack alone.
func (r *run) done() error {
	if err := r.ch.Done(); err != nil {
		return fmt.Errorf("the journal could not end the run: %w", err)
	}
	r.ch = nil
	return nil
}

// write makes each file's effect in order, the record of the yes last
// (architecture 5, steps 6 to 8), then holds the tree to the goal and ends
// the run done. Any failure leaves the change live, for apply to roll back.
func (r *run) write() Outcome {
	for _, t := range r.files {
		if err := r.ctx.Err(); err != nil {
			return r.fail(FailCancelled, err)
		}
		if kind, err := r.one(t); err != nil {
			return r.fail(kind, err)
		}
		r.out.Changes = append(r.out.Changes, t.Path)
	}
	if err := r.holds(); err != nil {
		return r.fail(FailGoal, err)
	}
	if err := r.done(); err != nil {
		return r.fail(FailJournal, err)
	}
	r.out.Word = model.Done
	return r.out
}

// one writes a file through the live change, held to what the check read,
// then reads it back and holds it to what was meant (architecture 5, step 8).
func (r *run) one(t model.Target) (model.Kind, error) {
	old := r.seen[t.Path] // read and compared by the check, under this lock
	var err error
	switch {
	case t.Delete:
		err = r.ch.Remove(t.Path)
	case t.Append:
		err = r.ch.Append(t.Path, appended(old.data, t.Data))
	default:
		err = r.ch.Replace(t.Path, t.Data, holdsOf(t.Before))
	}
	if err != nil {
		return FailWrite, fmt.Errorf("%s could not be written: %w", t.Path, err)
	}
	got, err := r.p.Tree.Read(r.root, t.Path)
	switch {
	case t.Delete && errors.Is(err, fs.ErrNotExist):
		return "", nil
	case t.Delete && err == nil:
		return FailVerify, fmt.Errorf("%s is still there after it was removed", t.Path)
	case err != nil:
		return FailRead, fmt.Errorf("%s could not be read back: %w", t.Path, err)
	}
	if !slices.Equal(got, expected(old.data, t)) {
		return FailVerify, fmt.Errorf("%s does not hold what was written", t.Path)
	}
	return "", nil
}

// appended is the bytes an append adds to old: a torn last line ended first,
// then the line and its newline, in one write.
func appended(old, line []byte) []byte {
	var b []byte
	if len(old) > 0 && old[len(old)-1] != '\n' {
		b = append(b, '\n')
	}
	b = append(b, line...)
	return append(b, '\n')
}

// expected is what the file holds once t is written to old: the new bytes,
// or old with the append's bytes, or nothing for a file taken away.
func expected(old []byte, t model.Target) []byte {
	switch {
	case t.Delete:
		return nil
	case t.Append:
		return append(slices.Clone(old), appended(old, t.Data)...)
	}
	return t.Data
}

// refuse ends the run "refused": the tree is as it was.
func (r *run) refuse(observed string, valid []string, hint string) Outcome {
	return r.refusal(model.Refused, observed, valid, hint)
}

// notMine ends the run "refused" on a folder another account owns, the root
// or the state folder, which the lock and the journal write in by its path:
// err says which folder and whose it is.
func (r *run) notMine(err error) Outcome {
	return r.refuse(err.Error(), nil, "type "+r.s.Command+" again as the account that owns that folder")
}

// busy ends the run "busy", with what the lock said of its holder.
func (r *run) busy(held error) Outcome {
	return r.refusal(model.Busy, held.Error(), nil, "wait for the other run to end, then type "+r.s.Command+" again")
}

func (r *run) refusal(w model.Word, observed string, valid []string, hint string) Outcome {
	rf, err := model.NewRefusal(w, observed, valid, hintOr(hint))
	if err != nil {
		return r.fail(FailWiring, err)
	}
	r.out.Word, r.out.Refusal = w, &rf
	return r.out
}

// hintOr is hint, or a line to type when the command gave none: the
// constructor of a refusal wants one (cli.errors.2).
func hintOr(hint string) string {
	if hint == "" {
		return "gragas help"
	}
	return hint
}

// fail ends the run "failed", with its kind and the run id.
func (r *run) fail(kind model.Kind, cause error) Outcome {
	if kind == "" {
		kind = FailWiring
	}
	id := r.s.Run
	if id == "" {
		id = "unknown"
	}
	f, err := model.NewFailure(kind, id)
	if err != nil {
		cause = errors.Join(cause, err)
	}
	r.out.Word, r.out.Failure, r.out.Cause = model.Failed, &f, cause
	return r.out
}

// holdsOf is the condition a replace is held to: the plan's before-digest of
// the file, as the SHA-256 in hex, or none for a file the plan makes. The
// check held the file to it under this lock, and the journal holds it again
// at the write, so an edit made in between is never written over.
func holdsOf(before model.Digest) string {
	return strings.TrimPrefix(string(before), digest.Prefix)
}
