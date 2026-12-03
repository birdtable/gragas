package apply_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// editsFirst is a Writer in whose root a person saves their version of path
// just before the held write of it: after a roll-back's check, before its put.
type editsFirst struct {
	port.Writer
	path, theirs string
}

func (w editsFirst) edit(r model.Root, p string) error {
	if p != w.path {
		return nil
	}
	return w.Writer.Replace(r, p, []byte(w.theirs))
}

func (w editsFirst) ReplaceHeld(r model.Root, p string, data []byte, holds model.Digest) error {
	if err := w.edit(r, p); err != nil {
		return err
	}
	return w.Writer.ReplaceHeld(r, p, data, holds)
}

func (w editsFirst) RemoveHeld(r model.Root, p string, holds model.Digest) error {
	if err := w.edit(r, p); err != nil {
		return err
	}
	return w.Writer.RemoveHeld(r, p, holds)
}

// TestAnEditBetweenTheRollBacksCheckAndItsPutStays: a person saves a file
// after the roll-back read it and before it puts it back, a file the run
// replaced and a file the run made. The version stays, the roll-back ends
// failed naming it as changed with the way to keep it, and the record stays
// open. Risk: a person's edit overwritten or removed with nothing said.
func TestAnEditBetweenTheRollBacksCheckAndItsPutStays(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"rules/a.yaml", "state/new.yaml"} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.interrupt("run-0", 2, f.plan(
				edit{path: "rules/a.yaml", data: "status: retired\n"},
				edit{path: "state/new.yaml", data: "made: yes\n"},
			).spec())
			theirs := "mine: yes\n"
			f.p.Writer = editsFirst{Writer: f.p.Writer, path: path, theirs: theirs}
			o := f.run(f.plan(edit{path: "rules/b.yaml", data: "status: trial\n"}).spec())
			if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailRecover || o.Cause == nil {
				t.Fatalf("ended %q %+v, want failed, kind recover", o.Word, o.Failure)
			}
			if said := o.Cause.Error(); !strings.Contains(said, path+" changed since run run-0") || !strings.Contains(said, "To keep your version") {
				t.Errorf("the cause does not name %s as a person's version:\n%s", path, said)
			}
			if got := f.content(path); got != theirs {
				t.Errorf("%s = %q, want the person's %q kept", path, got, theirs)
			}
			if open := f.open(); !slices.Equal(open, []string{"run-0"}) {
				t.Errorf("open records %v, want run-0 still open", open)
			}
		})
	}
}
