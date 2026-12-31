package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/exit"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
)

// plantSeeds are runs a plant may be handed: what the journeys write, and
// inputs wrong in each way plant judges, each named by what it holds.
func plantSeeds() []struct{ claim, runs string } {
	return []struct{ claim, runs string }{
		{"what a journey plants", `[{"run":"r1","extra":{"command":"gragas gen --apply"},"writes":[{"path":"a.txt","data":"new"}],"end":"done"}]`},
		{"a done, a rolled back and an open run", `[{"run":"r1","writes":[{"path":"a.txt","data":"a"}],"end":"done"},{"run":"r2","writes":[{"path":"b.txt","data":"b"}],"end":"rolled back"},{"run":"r3","writes":[{"path":"a.txt","remove":true}],"end":"open"}]`},
		{"an open run that is not the last", `[{"run":"r1","end":"open"},{"run":"r2","end":"done"}]`},
		{"an end that is none of the three", `[{"run":"r1","writes":[{"path":"a.txt","data":"a"}],"end":"torn"}]`},
		{"a path that leaves the root", `[{"run":"r1","writes":[{"path":"../out.txt","data":"x"}],"end":"done"}]`},
		{"a run id twice", `[{"run":"r1","end":"done"},{"run":"r1","end":"done"}]`},
		{"a run id that is no name", `[{"run":"../r1","end":"done"}]`},
		{"the removal of a file that is not there", `[{"run":"r1","writes":[{"path":"none.txt","remove":true}],"end":"done"}]`},
		{"an extra that is no object", `[{"run":"r1","extra":[1,2],"end":"done"}]`},
		{"no array", `{"run":"r1"}`},
		{"nothing", ``},
		{"a key twice and a run that is no text", `[{"run":"a","run":7}]`},
	}
}

// plantWorld is a fresh folder holding only the root and the state folder a
// plant is pointed at.
type plantWorld struct{ dir, root, state string }

func newPlantWorld(t *testing.T) plantWorld {
	t.Helper()
	// asked before the plant's release is registered, so the look comes after it
	configtest.NoOpenFiles(t)
	dir := testenv.TempDir(t)
	w := plantWorld{dir: dir, root: filepath.Join(dir, "root"), state: filepath.Join(dir, "state")}
	if err := os.Mkdir(w.root, 0o755); err != nil {
		t.Fatal(err)
	}
	return w
}

// plantInto runs the plant mode on w with runs on its standard input, and
// releases what it holds when the test ends.
func plantInto(t *testing.T, w plantWorld, runs []byte) (int, string) {
	t.Helper()
	var errs bytes.Buffer
	held, code := plant([]string{"-root", w.root, "-state", w.state}, bytes.NewReader(runs), &say{w: &errs})
	// Registered after w's TempDir, so it runs first.
	t.Cleanup(func() {
		if err := held.release(); err != nil {
			t.Error(err)
		}
	})
	return code, errs.String()
}

// runsOf is the runs the root's file journal holds after a plant.
func runsOf(t *testing.T, w plantWorld) []model.FileRun {
	t.Helper()
	tree := &hostfs.Tree{}
	root, err := tree.Open(w.root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tree.Close(); err != nil {
			t.Error(err)
		}
	}()
	runs, err := hostfs.FileJournal{Tree: tree, Dir: w.state}.Runs(root)
	if err != nil {
		t.Fatalf("the runs of the planted journal: %v", err)
	}
	return runs
}

// FuzzPlant (tests.generated.1): whatever the runs on plant's standard input
// are, it does not panic, it ends on done, usage or failed, it writes nothing
// beside the root and the state folder, and a plant that ends done leaves
// the journal holding the runs it was handed, in order, each ended as asked.
func FuzzPlant(f *testing.F) {
	for _, s := range plantSeeds() {
		f.Add([]byte(s.runs))
	}
	f.Fuzz(func(t *testing.T, in []byte) {
		w := newPlantWorld(t)
		code, said := plantInto(t, w, in)
		if code != exit.Done && code != exit.Usage && code != exit.Failed {
			t.Fatalf("plant ended on %d, none of done, usage or failed: %s", code, said)
		}
		entries, err := os.ReadDir(w.dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if e.Name() != "root" && e.Name() != "state" {
				t.Fatalf("plant wrote %s beside the root and the state folder (exit %d)", e.Name(), code)
			}
		}
		if code != exit.Done {
			return
		}
		var asked []plantedRun
		if err := json.NewDecoder(bytes.NewReader(in)).Decode(&asked); err != nil {
			t.Fatalf("plant ended done on runs that are no array of runs: %v", err)
		}
		got := runsOf(t, w)
		if len(got) != len(asked) {
			t.Fatalf("the journal holds %d runs, want the %d planted", len(got), len(asked))
		}
		slices.Reverse(got) // Runs answers from the newest, a plant from the oldest
		for i, r := range asked {
			want := map[string]string{"done": model.RunDone, "rolled back": model.RunRolledBack, "open": ""}[r.End]
			if got[i].ID != r.Run || got[i].Outcome != want {
				t.Fatalf("run %d is %q ended %q, want %q ended %q", i, got[i].ID, got[i].Outcome, r.Run, want)
			}
		}
	})
}

// TestThePlantSeedsReachTheJournal is the anti-vacuity check of FuzzPlant:
// the first seed, which is what a journey plants, ends done with r1 done in
// the journal and a.txt written; the second leaves r3 open and last; and a
// path that leaves the root fails with no run ended done. So the runs are
// made, not refused before the journal.
func TestThePlantSeedsReachTheJournal(t *testing.T) {
	t.Parallel()
	seeds := plantSeeds()

	w := newPlantWorld(t)
	if code, said := plantInto(t, w, []byte(seeds[0].runs)); code != exit.Done {
		t.Fatalf("%s: exit %d: %s", seeds[0].claim, code, said)
	}
	if got := runsOf(t, w); len(got) != 1 || got[0].ID != "r1" || got[0].Outcome != model.RunDone {
		t.Fatalf("%s: the journal holds %+v, want r1 done", seeds[0].claim, got)
	}
	if b, err := os.ReadFile(filepath.Join(w.root, "a.txt")); err != nil || string(b) != "new" {
		t.Fatalf("%s: a.txt = %q, %v, want \"new\"", seeds[0].claim, b, err)
	}

	w = newPlantWorld(t)
	if code, said := plantInto(t, w, []byte(seeds[1].runs)); code != exit.Done {
		t.Fatalf("%s: exit %d: %s", seeds[1].claim, code, said)
	}
	var ids, outcomes []string
	for _, r := range runsOf(t, w) {
		ids, outcomes = append(ids, r.ID), append(outcomes, r.Outcome)
	}
	if !slices.Equal(ids, []string{"r3", "r2", "r1"}) || !slices.Equal(outcomes, []string{"", model.RunRolledBack, model.RunDone}) {
		t.Fatalf("%s: the journal holds %v ended %q, newest first, want r3 open, r2 rolled back, r1 done", seeds[1].claim, ids, outcomes)
	}

	w = newPlantWorld(t)
	if code, said := plantInto(t, w, []byte(seeds[4].runs)); code != exit.Failed {
		t.Fatalf("%s: exit %d, want failed: %s", seeds[4].claim, code, said)
	}
	for _, r := range runsOf(t, w) {
		if r.Outcome == model.RunDone {
			t.Fatalf("%s: run %s ended done", seeds[4].claim, r.ID)
		}
	}
}

// TestAReleasedPlantHoldsNeitherTheRootNorItsRun: after release the plant's
// Tree reads the root no more, and another writer can begin a run there.
// Windows removes no folder held open, on every system the same release.
//
// Planted failure: release without the Close, or without the Done.
func TestAReleasedPlantHoldsNeitherTheRootNorItsRun(t *testing.T) {
	t.Parallel()
	w := newPlantWorld(t)
	var errs bytes.Buffer
	held, code := plant([]string{"-root", w.root, "-state", w.state}, strings.NewReader(plantSeeds()[1].runs), &say{w: &errs})
	if code != exit.Done {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	if err := held.release(); err != nil {
		t.Fatal(err)
	}
	if _, err := held.tree.Read(held.root, "b.txt"); err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Read over the released Tree = %v, want the root not open", err)
	}
	tree := &hostfs.Tree{}
	root, err := tree.Open(w.root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tree.Close(); err != nil {
			t.Error(err)
		}
	}()
	ch, err := hostfs.FileJournal{Tree: tree, Dir: w.state}.Begin(root, "after", nil)
	if err != nil {
		t.Fatalf("Begin after the release = %v, want none", err)
	}
	if err := ch.Done(); err != nil {
		t.Fatal(err)
	}
}
