package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const now = 1_800_000_000

// ask is the two kinds, the journal built, in the state and cache folders the
// test seeds; the journal's runs are those of no root.
func ask(state, cache string) coreapi.CacheAsk { return askOf("", state, cache) }

// askOf is ask with the runs of root read for the journal row.
func askOf(root model.Root, state, cache string) coreapi.CacheAsk {
	return coreapi.CacheAsk{Root: root, Keep: "30d", KeepSeconds: 30 * 86400, Kinds: []coreapi.CacheKind{
		{Name: "journal", Holds: "copies and ended runs", Dir: state, Names: []string{"*.files/copies/*/*"}, Journal: true, Built: true},
		{Name: "explain", Holds: "the index", Dir: cache, Names: []string{"explain/*"}},
	}}
}

// TestListingTellsClosedRunsFromOpenOnes: the oldest entry is the oldest
// ended run, dated by when it began (ruling 4), an open run is counted and
// never dates the journal, and a file the kind does not name is not counted.
// Risk: clear later removing evidence.
func TestListingTellsClosedRunsFromOpenOnes(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a.txt": "old"})
	j.run("r1", "done", 1000, put("a.txt", "new"))
	j.run("r3", "rolled back", 1300)
	j.run("r2", "", 1200, put("a.txt", "half"))
	j.w.Seed("/state", map[string]string{
		"aa.files/copies/r1/1": "old",
		"runs.jsonl":           "not the journal's",
		"gragas.lock":          "",
	})
	j.w.Seed("/cache", map[string]string{})
	got, err := coreapi.CacheList(t.Context(), j.ports, askOf(j.root, "/state", "/cache"))
	if err != nil {
		t.Fatal(err)
	}
	k := got.Kinds[0]
	if k.Files != 1 || k.Size == nil || *k.Size != 3 {
		t.Errorf("journal files %d, size %v: want the one copy, not the run log or the lock", k.Files, k.Size)
	}
	if k.Oldest == nil || *k.Oldest != 1000 || k.Age == nil || *k.Age != now-1000 {
		t.Errorf("oldest %v age %v, want the first run's beginning, 1000", k.Oldest, k.Age)
	}
	if k.Open == nil || *k.Open != 1 {
		t.Errorf("open %v, want r2 alone", k.Open)
	}
	if k.ClearedAfter != "30d" || got.Keep != "30d" {
		t.Errorf("cleared after %q", k.ClearedAfter)
	}
	ex := got.Kinds[1]
	if ex.Files != 0 || ex.Size == nil || *ex.Size != 0 || ex.Oldest != nil || ex.OldestNote == "" {
		t.Errorf("explain: %+v, want empty with a reason for the null", ex)
	}
}

// TestAJournalRowCoversTheWorkingRootsRunsAlone (ruling 8): the runs another
// root holds are not counted in this root's row, and with no root the row
// has no runs. Risk: a row that says another project's open run is open
// here.
func TestAJournalRowCoversTheWorkingRootsRunsAlone(t *testing.T) {
	t.Parallel()
	j := newJournalWorld(t, map[string]string{"a.txt": "old"})
	j.run("r1", "done", 1000, put("a.txt", "new"))
	other := j.w.Seed("/work/other", map[string]string{"b.txt": "old"})
	extra, _ := apply.ExtraBytes(model.RunExtra{Command: "gragas test"})
	ch, err := j.ports.FileJournal.Begin(other, "o1", extra)
	if err != nil {
		t.Fatal(err)
	}
	if err := ch.Replace("b.txt", []byte("new"), ""); err != nil {
		t.Fatal(err)
	}
	j.w.Kill(other)
	j.w.Seed("/state", map[string]string{"aa.files/copies/r1/1": "old"})
	j.w.Seed("/cache", map[string]string{})
	got, err := coreapi.CacheList(t.Context(), j.ports, askOf(j.root, "/state", "/cache"))
	if err != nil || got.Kinds[0].Open == nil || *got.Kinds[0].Open != 0 || got.Kinds[0].Oldest == nil || *got.Kinds[0].Oldest != 1000 {
		t.Fatalf("this root's row: %+v, %v, want no open run and 1000 as the oldest", got.Kinds[0], err)
	}
	none, err := coreapi.CacheList(t.Context(), j.ports, ask("/state", "/cache"))
	if err != nil || none.Kinds[0].Open == nil || *none.Kinds[0].Open != 0 || none.Kinds[0].Oldest != nil {
		t.Fatalf("the row with no root: %+v, %v, want no runs", none.Kinds[0], err)
	}
}

// failingRuns is a FileJournal whose Runs fails with err, as a state folder a
// clone carries does with port.ErrCarried.
type failingRuns struct {
	port.FileJournal
	err error
}

func (f failingRuns) Runs(model.Root) ([]model.FileRun, error) { return nil, f.err }

// TestAJournalTheFileJournalRefusesEndsTheListing: a state folder the file
// journal refuses (carried by the clone) or a cancel it meets ends the
// listing on that error, before any file there is counted, and the control,
// the same folder with a readable journal, lists. Risk: a refused state
// folder listed as if it were the machine's.
func TestAJournalTheFileJournalRefusesEndsTheListing(t *testing.T) {
	t.Parallel()
	for name, cause := range map[string]error{
		"carried":   fmt.Errorf("the state folder lies in the project: %w", port.ErrCarried),
		"cancelled": fmt.Errorf("journal runs: %w", context.Canceled),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := newJournalWorld(t, map[string]string{"a.txt": "old"})
			j.w.Seed("/state", map[string]string{"aa.files/copies/r1/1": "x"})
			j.w.Seed("/cache", map[string]string{"explain/index": "x"})
			a := askOf(j.root, "/state", "/cache")
			if _, err := coreapi.CacheList(t.Context(), j.ports, a); err != nil {
				t.Fatalf("control: %v, want a listing", err)
			}
			ports := j.ports
			ports.FileJournal = failingRuns{ports.FileJournal, cause}
			if _, err := coreapi.CacheList(t.Context(), ports, a); !errors.Is(err, cause) {
				t.Errorf("CacheList = %v, want it to end on %v", err, cause)
			}
		})
	}
}

// TestAKindWithNoFolderIsNullWithAReason: a machine with no state folder has
// an unknown size, not a zero.
func TestAKindWithNoFolderIsNullWithAReason(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Instant(time.Unix(now, 0))
	got, err := coreapi.CacheList(t.Context(), w.Ports(), ask("", ""))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range got.Kinds {
		if k.Size != nil || k.SizeNote == "" || k.Oldest != nil {
			t.Errorf("%s: %+v, want null with a reason", k.Kind, k)
		}
	}
}

// listFails is a Tree whose List fails, as a folder the account cannot read would: doubles, not permission bits.
type listFails struct {
	port.Tree
	err error
}

func (l listFails) List(model.Root, string, model.Scope) ([]model.Entry, error) { return nil, l.err }

// TestAnUnreadableFolderFailsTheListing: a List that fails is an error, never a folder that holds nothing. Risk: a cache that cannot be read
// listed as empty, so a person trusts a size of 0.
func TestAnUnreadableFolderFailsTheListing(t *testing.T) {
	t.Parallel()
	cause := errors.New("the disk said no")
	for name, wrap := range map[string]func(port.Tree) port.Tree{
		"list": func(t port.Tree) port.Tree { return listFails{t, cause} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.Instant(time.Unix(now, 0))
			w.Seed("/state", map[string]string{"aa.files/copies/r1/1": "x"})
			w.Seed("/cache", map[string]string{})
			ports := w.Ports()
			ports.Tree = wrap(ports.Tree)
			if _, err := coreapi.CacheList(t.Context(), ports, ask("/state", "/cache")); !errors.Is(err, cause) {
				t.Errorf("error %v, want the disk's", err)
			}
		})
	}
}

// TestAScratchFolderCountsEveryFileBelowIt: the scratch kind's name stops at
// a slash, so the files below a folder a run made are counted by the kind's
// Nested form, and a file the name does not reach is not. Risk: a listing
// that says "nothing is kept" over a cache full of fixtures.
func TestAScratchFolderCountsEveryFileBelowIt(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Instant(time.Unix(now, 0))
	w.Seed("/cache", map[string]string{
		"scratch/run-1/a.go":       "xx",
		"scratch/run-1/src/b.go":   "yyy",
		"scratch/run-2/src/d/e.go": "z",
		"scratch/stray":            "w",
		"explain/index":            "not scratch",
	})
	scratch := func(nested bool) coreapi.CacheAsk {
		return coreapi.CacheAsk{Keep: "30d", KeepSeconds: 30 * 86400, Kinds: []coreapi.CacheKind{
			{Name: "scratch", Holds: "run folders", Dir: "/cache", Names: []string{"scratch/*"}, Built: true, Nested: nested}}}
	}
	got, err := coreapi.CacheList(t.Context(), w.Ports(), scratch(true))
	if err != nil {
		t.Fatal(err)
	}
	if k := got.Kinds[0]; k.Files != 4 || k.Size == nil || *k.Size != 7 {
		t.Errorf("nested: %d files of %v bytes, want 4 files of 7 bytes: three below a run folder and the stray file", k.Files, k.Size)
	}
	flat, err := coreapi.CacheList(t.Context(), w.Ports(), scratch(false))
	if err != nil {
		t.Fatal(err)
	}
	if k := flat.Kinds[0]; k.Files != 1 {
		t.Errorf("not nested: %d files, want the stray file alone, which is the miss the Nested form fixes", k.Files)
	}
}
