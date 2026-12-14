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
