package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// refusingLock is a lock whose every take ends in err.
type refusingLock struct {
	port.Lock
	err error
}

func (l refusingLock) Take(context.Context, model.Root, model.Lock) (model.Hold, error) {
	return model.Hold{}, l.err
}

// TestAFixtureIsWrittenAsARunOfItsFolder: with Apply the documents are written
// as one run of the folder's file journal, named by the command it was asked
// as; a folder a stopped run left half written is put back first and written
// whole; and a second write over the same documents makes no run, for nothing
// differs. Risk: a kill between two files that nothing can roll back.
func TestAFixtureIsWrittenAsARunOfItsFolder(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a.json": "old", "b.json": "{}"})
	j.w.SeedAssets(map[string]string{contract.FixtureDir + "/a.json": "new", contract.FixtureDir + "/b.json": "{}", contract.FixtureDir + "/pages/c.md": "c"})
	j.run("run-open", "", now, put("a.json", "half"))
	ask := coreapi.FixtureAsk{Out: workDir, Apply: true, Command: "gragas contract fixture --out d", Run: "fixture-1", Engine: "t"}
	got, err := coreapi.ContractFixture(t.Context(), j.ports, ask)
	if err != nil || !got.Wrote || len(got.Files) != 3 {
		t.Fatalf("the fixture: %+v, %v", got, err)
	}
	for p, want := range map[string]string{"a.json": "new", "b.json": "{}", "pages/c.md": "c"} {
		if data, _ := j.w.File(j.root, p); data != want {
			t.Errorf("%s holds %q, want %q", p, data, want)
		}
	}
	if open := j.kept("run-open"); open.Outcome == "" {
		t.Errorf("the stopped run is still open: %+v", open)
	}
	run := j.kept("fixture-1")
	kept := map[string]string{}
	for _, k := range run.Kept {
		kept[k.Path] = k.At
	}
	if _, unchanged := kept["b.json"]; run.Outcome != model.RunDone || kept["a.json"] == "" || unchanged {
		t.Errorf("the run ended %q and kept %v, want it done with the old a.json kept and b.json not in it", run.Outcome, kept)
	}
	ask.Run = "fixture-2"
	if again, err := coreapi.ContractFixture(t.Context(), j.ports, ask); err != nil || !again.Wrote {
		t.Errorf("the second write: %+v, %v", again, err)
	}
	runs, err := j.ports.FileJournal.Runs(j.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range runs {
		if r.ID == "fixture-2" {
			t.Errorf("a write that changes nothing made a run: %+v", r)
		}
	}
}

// TestAFixtureThatMayNotWriteSaysWhichWord: a folder another run holds is
// ErrFolderBusy, and one another account owns is a refusal with its word and
// the step that fixes it; neither writes anything.
func TestAFixtureThatMayNotWriteSaysWhichWord(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  error
		busy bool
		word model.Word
	}{
		"held by another run":  {port.ErrHeld, true, model.Busy},
		"owned by another one": {port.ErrNotOwner, false, model.Refused},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := newJournalWorld(t, map[string]string{"a.json": "old"})
			j.w.SeedAssets(map[string]string{contract.FixtureDir + "/a.json": "new"})
			j.ports.Lock = refusingLock{Lock: j.ports.Lock, err: fmt.Errorf("planted: %w", tc.err)}
			got, err := coreapi.ContractFixture(t.Context(), j.ports, coreapi.FixtureAsk{Out: workDir, Apply: true, Command: "gragas contract fixture", Run: "fixture-1", Engine: "t"})
			ref, refused := coreapi.AsRefusal(err)
			if got.Wrote || !refused || ref.Word() != tc.word || len(ref.Steps()) == 0 || errors.Is(err, coreapi.ErrFolderBusy) != tc.busy {
				t.Errorf("the fixture: %+v, %v (refusal %+v), want %s", got, err, ref, tc.word)
			}
			if data, _ := j.w.File(j.root, "a.json"); data != "old" {
				t.Errorf("a.json holds %q, want it untouched", data)
			}
		})
	}
}
