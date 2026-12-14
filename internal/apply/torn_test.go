package apply_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// tornLine is the line the killed run appends to history.jsonl.
const tornLine = `{"n":2}`

// tornRun is run-0 killed once it has replaced rules/a.yaml and appended
// tornLine to history.jsonl.
func tornRun(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.interrupt("run-0", 2, f.plan(
		edit{path: "rules/a.yaml", data: "status: retired\n"},
		edit{path: "history.jsonl", data: tornLine, appendLine: true},
	).spec())
	return f
}

// TestARunKilledAfterItsAppendIsRolledBackByTheNextRun: run-0 is killed once
// its append to history.jsonl landed. The next writing command rolls it
// back through the journal: history.jsonl and rules/a.yaml are as they were,
// run-0 is named as recovered, and no run is left open. The control is the
// same history cut by a person, a version the run never left, which the
// roll-back does not overwrite: the command ends failed, kind recover, and
// the run stays open. What a torn write looks like at every byte is the
// journal's own, held by its contract tests. Risk: a crash mid-append that
// leaves the root needing a person to copy files back by hand, or a
// person's edit that is overwritten.
func TestARunKilledAfterItsAppendIsRolledBackByTheNextRun(t *testing.T) {
	t.Parallel()
	before := `{"n":1}` + "\n"
	t.Run("the next run rolls it back", func(t *testing.T) {
		t.Parallel()
		f := tornRun(t)
		if got := f.content("history.jsonl"); got != before+tornLine+"\n" {
			t.Fatalf("history.jsonl = %q, want the line the kill left", got)
		}
		o := f.run(f.plan(edit{path: "rules/b.yaml", data: "status: trial\n"}).spec())
		wantDone(t, o)
		if want := []apply.Recovery{{Run: "run-0", Command: "gragas test --apply"}}; !slices.Equal(o.Recovered, want) {
			t.Errorf("recovered %+v, want %+v", o.Recovered, want)
		}
		if got := f.content("history.jsonl"); got != before {
			t.Errorf("history.jsonl = %q, want it put back to %q", got, before)
		}
		if got := f.content("rules/a.yaml"); got != "status: active\n" {
			t.Errorf("rules/a.yaml = %q, want it put back", got)
		}
		if open := f.open(); len(open) != 0 {
			t.Errorf("open runs %v remain", open)
		}
	})
	t.Run("a person's version is not overwritten", func(t *testing.T) {
		t.Parallel()
		f := tornRun(t)
		f.change("history.jsonl", `{"n":9}`+"\n")
		o := f.run(f.plan(edit{path: "rules/b.yaml", data: "status: trial\n"}).spec())
		if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailRecover || o.Cause == nil {
			t.Fatalf("ended %q %+v, want failed, kind recover", o.Word, o.Failure)
		}
		if !strings.Contains(o.Cause.Error(), "run-0") || !errors.Is(o.Cause, port.ErrFileChanged) {
			t.Errorf("the cause does not name run-0 and the changed file: %v", o.Cause)
		}
		if got := f.content("history.jsonl"); got != `{"n":9}`+"\n" {
			t.Errorf("history.jsonl = %q, want the person's version", got)
		}
		if open := f.open(); !slices.Equal(open, []string{"run-0"}) {
			t.Errorf("open runs %v, want run-0 still", open)
		}
	})
}
