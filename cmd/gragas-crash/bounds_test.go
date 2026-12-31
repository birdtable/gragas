package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// takenJournal takes every run and holds none: the stages read only what was
// begun and ended.
type takenJournal struct{ port.FileJournal }

func (takenJournal) Begin(model.Root, string, []byte) (port.FileChange, error) {
	return takenChange{}, nil
}

type takenChange struct{ port.FileChange }

func (takenChange) Done() error { return nil }

func (takenChange) Replace(string, []byte, string) error { return nil }

func (takenChange) Remove(string) error { return nil }

// takenWriter takes every delete and does none.
type takenWriter struct{ port.Writer }

func (takenWriter) Remove(model.Root, string) error { return nil }

// TestADeleteOfTheHistoryIsNoRecord: a run that takes the history away among its
// files, as leave does, is between its files after it, whichever way the delete
// goes. Risk: a kill among the deletes that follow judged as after the record,
// where a journal that holds no open run passes.
func TestADeleteOfTheHistoryIsNoRecord(t *testing.T) {
	t.Parallel()
	b := &bounds{stop: -1, record: recordPath, open: true}
	ch, err := countingFileJournal{FileJournal: takenJournal{}, b: b}.Begin("", "write-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	w := countingWriter{Writer: takenWriter{}, b: b}
	for name, remove := range map[string]func(string) error{
		"through the journal": ch.Remove,
		"past the journal":    func(p string) error { return w.Remove("", p) },
	} {
		for _, p := range []string{".gragas/lock.json", ".gragas/" + recordPath, recordPath, ".gragas/pin.json"} {
			if err := remove(p); err != nil {
				t.Fatal(err)
			}
			if got := b.stages[len(b.stages)-1]; got != stageBetween {
				t.Errorf("%s: the stage after the delete of %s is %s, want %s", name, p, got, stageBetween)
			}
		}
	}
}

// TestAHistoryFileOfARunWithNoRecordEndsNothing: a run that keeps no history
// line and writes a rulebook's history file among its others is still between
// its files after it, beside the control that keeps one and is after its
// record. Risk: a kill between two files judged as after the record, where a
// journal that holds no open run passes.
func TestAHistoryFileOfARunWithNoRecordEndsNothing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		noRecord bool
		want     string
	}{
		{"no record", true, stageBetween},
		{"a record", false, stageAfterRecord},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b := &bounds{stop: -1, record: recordPath, open: true, noRecord: c.noRecord}
			ch, err := countingFileJournal{FileJournal: takenJournal{}, b: b}.Begin("", "write-1", nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range []string{"out/a.json", "out/base/" + recordPath, "out/b.json"} {
				if err := ch.Replace(p, nil, ""); err != nil {
					t.Fatal(err)
				}
			}
			if got := b.stages[len(b.stages)-1]; got != c.want {
				t.Errorf("the last stage is %s, want %s", got, c.want)
			}
		})
	}
}

// TestAClosedReadRunLeavesTheRunBeforeItsIntent: a plugin read's run, begun
// and ended done with no file written, leaves nothing open, so the
// boundaries after its end are before the write's intent, and the write's
// own Begin moves the run on. Risk: a kill after the read ended judged as
// after an intent, wanting an open run the journal rightly does not hold
// (prove's version read, before its write).
func TestAClosedReadRunLeavesTheRunBeforeItsIntent(t *testing.T) {
	t.Parallel()
	b := &bounds{stop: -1}
	j := countingFileJournal{FileJournal: takenJournal{}, b: b}
	read, err := j.Begin("", "read-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := read.Done(); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Begin("", "write-1", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{
		stageBeforeIntent, stageAfterIntent, // the read's Begin
		stageAfterIntent, stageBeforeIntent, // its Done
		stageBeforeIntent, stageAfterIntent, // the write's Begin
	}
	if !slices.Equal(b.stages, want) {
		t.Errorf("the stages are %v, want %v", b.stages, want)
	}
}
