package coreapi_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// unended is a journal whose runs never get their end, as a process that is
// killed leaves them.
type unended struct{ port.FileJournal }

func (u unended) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	ch, err := u.FileJournal.Begin(root, run, extra)
	return noEnd{ch}, err
}

type noEnd struct{ port.FileChange }

func (noEnd) Done() error     { return nil }
func (noEnd) RollBack() error { return nil }

// deadRecordAsk is a recording whose reads wait a short bound.
func deadRecordAsk(w *porttest.World, root model.Root, run string, apply bool) coreapi.PluginRecordAsk {
	reads := coreapi.NewReads(w.Ports().Lock)
	reads.Bound, reads.Step = 5*time.Millisecond, time.Millisecond
	ask := changeAsk(root, "gragas plugin record author/p/1.0.0")
	ask.Run = run
	return coreapi.PluginRecordAsk{Ask: ask, Dir: "/repo/author/p/1.0.0", Op: "entries", Apply: apply, Reads: reads}
}

// TestARecordingRollsBackTheStepsOfOneThatDied (architecture 5.2): a recording
// killed while its tool runs leaves the run of its steps open, a read's that
// kept no file. The next recording, applied or not, rolls it back and goes on,
// with no journal recover between, and leaves no run open and the root lock
// free. A run that writes, left open, is not the recording's to roll back: it
// ends naming the line that does, and the run stays open.
// Risk: a kill after which no recording can be made until a person recovers
// the journal by hand, or a recording that clears another command's half
// written files.
func TestARecordingRollsBackTheStepsOfOneThatDied(t *testing.T) {
	t.Parallel()
	for _, apply := range []bool{true, false} {
		w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) {
			return plugin.PlanResponse{Final: true}, nil
		})
		dying := w.Ports()
		dying.FileJournal = unended{dying.FileJournal}
		if _, _, err := coreapi.PluginRecord(t.Context(), dying, deadRecordAsk(w, root, "run-1", true)); err != nil {
			t.Fatal(err)
		}
		w.Kill(root)
		if open := openRuns(t, w, root); len(open) != 1 {
			t.Fatalf("the killed recording left %v open, want the run of its steps", open)
		}
		ch, ref, err := coreapi.PluginRecord(t.Context(), w.Ports(), deadRecordAsk(w, root, "run-2", apply))
		if err != nil || ref != nil || ch == nil {
			t.Fatalf("apply %t: the next recording = %v, %+v, %v, want a change", apply, ch, ref, err)
		}
		if open := openRuns(t, w, root); len(open) != 0 {
			t.Errorf("apply %t: open runs %v, want none", apply, open)
		}
		hold, err := w.Ports().Lock.Take(t.Context(), root, model.RootLock)
		if err != nil {
			t.Fatalf("apply %t: the root lock after the recording: %v", apply, err)
		}
		if err := w.Ports().Lock.Release(hold); err != nil {
			t.Fatal(err)
		}
	}

	w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		return plugin.PlanResponse{Final: true}, nil
	})
	if _, err := w.Ports().FileJournal.Begin(root, "rule-1", extraOf(t, model.RunExtra{Command: "gragas rule new", Plan: "ab"})); err != nil {
		t.Fatal(err)
	}
	w.Kill(root)
	_, _, err := coreapi.PluginRecord(t.Context(), w.Ports(), deadRecordAsk(w, root, "run-1", true))
	if err == nil || !strings.Contains(err.Error(), coreapi.RecoverLine) {
		t.Errorf("a recording over a writer's open run: %v, want an error naming %s", err, coreapi.RecoverLine)
	}
	if open := openRuns(t, w, root); len(open) != 1 || open[0] != "rule-1" {
		t.Errorf("open runs %v, want the writer's alone", open)
	}
}

// authorDir is the author's folder of recordWorld, a root of its own.
const authorDir model.Root = "/repo/author/p/1.0.0"

var errKilled = errors.New("the process is gone")

// dyingIn is a journal whose changes of root die after their first file: no
// later call does anything, their own roll-back among them. wrote is the path
// of that file.
type dyingIn struct {
	port.FileJournal
	root  model.Root
	wrote *string
}

func (d dyingIn) Begin(root model.Root, run string, extra []byte) (port.FileChange, error) {
	ch, err := d.FileJournal.Begin(root, run, extra)
	if err != nil || root != d.root {
		return ch, err
	}
	return dyingChange{ch, d.wrote}, nil
}

type dyingChange struct {
	port.FileChange
	wrote *string
}

func (d dyingChange) Replace(path string, data []byte, holds string) error {
	if *d.wrote != "" {
		return errKilled
	}
	*d.wrote = path
	return d.FileChange.Replace(path, data, holds)
}

func (dyingChange) Append(string, []byte) error { return errKilled }
func (dyingChange) Remove(string) error         { return errKilled }
func (dyingChange) Done() error                 { return errKilled }
func (dyingChange) RollBack() error             { return errKilled }

// TestARecordingRollsBackOneThatDiedInTheAuthorsFolder (architecture 5.2): the
// author's folder is a root with a journal of its own. A recording killed after
// its first file there leaves that file and an open run; the next recording
// into the folder, of another case, puts the file back as it was, leaves no run
// open and writes its own case.
// Risk: a folder that keeps half of a recording nobody finished, beside the
// case of the next one, and is published so.
func TestARecordingRollsBackOneThatDiedInTheAuthorsFolder(t *testing.T) {
	t.Parallel()
	w, root := staleWorld(t)
	wrote := ""
	dying := w.Ports()
	dying.FileJournal = dyingIn{dying.FileJournal, authorDir, &wrote}
	ch, ref, err := coreapi.PluginRecord(t.Context(), dying, staleAsk(root, "7", "run-1", true))
	if err != nil || ref != nil {
		t.Fatalf("PluginRecord: %v, %+v", err, ref)
	}
	ch.Apply(t.Context(), "")
	w.Kill(authorDir)
	if _, there := w.File(authorDir, wrote); wrote == "" || !there {
		t.Fatalf("the killed recording wrote %q, there %t, want its first file left", wrote, there)
	}
	if open := openRuns(t, w, authorDir); len(open) != 1 || open[0] != "run-1" {
		t.Fatalf("the killed recording left %v open in the author's folder, want run-1", open)
	}

	ch, ref, err = coreapi.PluginRecord(t.Context(), w.Ports(), staleAsk(root, "9", "run-2", true))
	if err != nil || ref != nil {
		t.Fatalf("the next recording: %v, %+v", err, ref)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Errorf("the next recording ends on %+v, want done", out)
	}
	if data, there := w.File(authorDir, wrote); there {
		t.Errorf("%s of the killed recording is still there: %q", wrote, data)
	}
	if open := openRuns(t, w, authorDir); len(open) != 0 {
		t.Errorf("open runs in the author's folder %v, want none", open)
	}
	if !there(t, w, "9-entries-0-0.stdout") {
		t.Error("the next recording wrote no case of its own")
	}
}
