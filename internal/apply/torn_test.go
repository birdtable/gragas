package apply_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
)

// tornLine is the short line the torn run appends to history.jsonl.
const tornLine = `{"n":2}`

// tornRun is run-0 interrupted once it has replaced rules/a.yaml and
// appended tornLine to history.jsonl, with history.jsonl then set to data:
// what the append left there.
func tornRun(t *testing.T, data string) *fixture {
	t.Helper()
	f := newFixture(t)
	f.interrupt("run-0", 2, f.plan(
		edit{path: "rules/a.yaml", data: "status: retired\n"},
		edit{path: "history.jsonl", data: tornLine, appendLine: true},
	).spec())
	f.change("history.jsonl", data)
	return f
}

// TestAnAppendCutAtEveryByteIsRolledBackAsTheRunsOwn: run-0 is killed with its
// append to history.jsonl cut short, at every byte boundary of the line and
// its newline. The next writing command reads each cut as the run's own
// torn write, never a person's edit: it puts history.jsonl and rules/a.yaml
// back as they were, ends done naming run-0 as recovered, and leaves no record
// open. Its controls are files the append could not have left, each still a
// person's version that is not overwritten: a byte the line does not have,
// the whole line and more after it, a cut whose lines before are not the
// ones the run kept, and a file cut short into the lines the run kept. Risk: a crash mid-append that leaves the root needing a
// person to copy files back by hand (gragas's own torn write read as a
// person's edit), or a person's edit that is overwritten because it begins as
// the line does.
func TestAnAppendCutAtEveryByteIsRolledBackAsTheRunsOwn(t *testing.T) {
	t.Parallel()
	before := `{"n":1}` + "\n"
	whole := tornLine + "\n"
	for n := range len(whole) + 1 {
		t.Run(fmt.Sprintf("cut at %d", n), func(t *testing.T) {
			t.Parallel()
			f := tornRun(t, before+whole[:n])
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
				t.Errorf("open records %v remain", open)
			}
		})
	}

	for name, data := range map[string]string{
		"a byte the line does not have": before + `{"m`,
		"the line and more":             before + whole + "{",
		"other lines before":            `{"n":9}` + "\n" + whole[:3],
		"a cut into the lines before":   before[:3],
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := tornRun(t, data)
			o := f.run(f.plan(edit{path: "rules/b.yaml", data: "status: trial\n"}).spec())
			if o.Word != model.Failed || o.Failure == nil || o.Failure.Kind() != apply.FailRecover || o.Cause == nil {
				t.Fatalf("ended %q %+v, want failed, kind recover", o.Word, o.Failure)
			}
			if said := o.Cause.Error(); !strings.Contains(said, "history.jsonl changed since run run-0") || !strings.Contains(said, "To keep your version") {
				t.Errorf("the cause does not name history.jsonl as a person's version:\n%s", said)
			}
			if got := f.content("history.jsonl"); got != data {
				t.Errorf("history.jsonl = %q, want the person's %q kept", got, data)
			}
			if open := f.open(); !slices.Equal(open, []string{"run-0"}) {
				t.Errorf("open records %v, want run-0 still open", open)
			}
		})
	}
}
