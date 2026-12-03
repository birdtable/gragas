package main

import (
	"context"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// takenJournal takes every record and holds none: the stages read only what
// was appended.
type takenJournal struct{ port.Journal }

func (takenJournal) Append(context.Context, model.Root, model.Record) error { return nil }

// TestAClosedReadRunLeavesTheRunBeforeItsIntent: a plugin read's run, its
// intent and its close with no file written, leaves nothing open, so the
// boundaries after its close are before the write's intent, and the write's
// own intent moves the run on. Risk: a kill after the read closed judged as
// after an intent, wanting an open run the journal rightly does not hold
// (prove's version read, before its write).
func TestAClosedReadRunLeavesTheRunBeforeItsIntent(t *testing.T) {
	t.Parallel()
	b := &bounds{stop: -1}
	j := countingJournal{Journal: takenJournal{}, b: b}
	for _, rec := range []model.Record{
		{Run: "read-1", Kind: model.KindIntent},
		{Run: "read-1", Kind: model.KindStart},
		{Run: "read-1", Kind: model.KindClose},
		{Run: "write-1", Kind: model.KindIntent},
	} {
		if err := j.Append(t.Context(), "", rec); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{
		stageBeforeIntent, stageAfterIntent, // the read's intent
		stageAfterIntent, stageAfterIntent, // its start
		stageAfterIntent, stageBeforeIntent, // its close
		stageBeforeIntent, stageAfterIntent, // the write's intent
	}
	if !slices.Equal(b.stages, want) {
		t.Errorf("the stages are %v, want %v", b.stages, want)
	}
}
