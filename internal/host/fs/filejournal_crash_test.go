package fs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
)

// twoEndedRuns is a journal with two done runs, r1 and r2, that each kept a copy of
// two files, and the paths of r1's copies.
func twoEndedRuns(t *testing.T) (hostfs.FileJournal, model.Root, []string) {
	t.Helper()
	j, tree, _ := fileJournalOf(t)
	root := openRoot(t, tree, "a")
	paths := []string{"a.txt", "b.txt"}
	for _, p := range paths {
		if err := (hostfs.Writer{Tree: tree}).Replace(root, p, []byte("old "+p)); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"r1", "r2"} {
		c, err := j.Begin(root, id, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			if err := c.Replace(p, []byte(id+" "+p), ""); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.Done(); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := j.Runs(root)
	if err != nil || len(runs) != 2 || len(runs[1].Kept) != len(paths) {
		t.Fatalf("Runs = %+v, %v; want two runs of two copies", runs, err)
	}
	return j, root, []string{runs[1].Kept[0].At, runs[1].Kept[1].At}
}

// TestACrashInsideAForgetLeavesTheRunClosedOrGone: Forget of r1 stopped at
// each place it can stop. The journal takes a run's copies away and the run
// out of its list after, so a stop leaves the run with none, one or all of its
// copies gone; each is made by hand, and one more is a real Forget the
// file system refuses once the copies are gone. Every time r1 is listed as
// ended done or not at all, never open; r2 is whole; and the next Forget of
// r1 ends with r2 alone. Risk: a run a killed clear left that reads as open,
// which the next write would roll back into the root.
// Planted: a second Forget refused when a copy is missing.
func TestACrashInsideAForgetLeavesTheRunClosedOrGone(t *testing.T) {
	t.Parallel()
	take := func(n int) func(*testing.T, hostfs.FileJournal, model.Root, []string) {
		return func(t *testing.T, _ hostfs.FileJournal, _ model.Root, copies []string) {
			t.Helper()
			for _, p := range copies[:n] {
				if err := os.Remove(p); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	stops := map[string]func(*testing.T, hostfs.FileJournal, model.Root, []string){
		"the copies and their folder gone": func(t *testing.T, _ hostfs.FileJournal, _ model.Root, copies []string) {
			t.Helper()
			if err := os.RemoveAll(filepath.Dir(copies[0])); err != nil {
				t.Fatal(err)
			}
		},
		// Where a folder's mode does not stop a removal the Forget ends, and
		// the run is gone: the same words hold.
		"stopped by the file system": func(t *testing.T, j hostfs.FileJournal, root model.Root, copies []string) {
			t.Helper()
			above := filepath.Dir(filepath.Dir(copies[0]))
			if err := os.Chmod(above, 0o500); err != nil {
				t.Fatal(err)
			}
			err := j.Forget(root, "r1")
			if cerr := os.Chmod(above, 0o700); cerr != nil {
				t.Fatal(cerr)
			}
			t.Logf("Forget = %v", err)
		},
	}
	for n := range 3 {
		stops[fmt.Sprintf("%d copies gone", n)] = take(n)
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, root, copies := twoEndedRuns(t)
			stop(t, j, root, copies)
			runs, err := j.Runs(root)
			if err != nil || len(runs) == 0 || runs[0].ID != "r2" {
				t.Fatalf("Runs = %+v, %v; want r2 first", runs, err)
			}
			for _, r := range runs {
				if r.Outcome != model.RunDone {
					t.Errorf("run %s reads as %q, want it closed as it was", r.ID, r.Outcome)
				}
			}
			for _, k := range runs[0].Kept {
				if b, err := os.ReadFile(k.At); err != nil || string(b) != "r1 "+k.Path {
					t.Errorf("r2's copy of %s holds %q, %v; want what r1 left", k.Path, b, err)
				}
			}
			if len(runs) == 2 {
				if err := j.Forget(root, "r1"); err != nil {
					t.Fatalf("the next Forget: %v", err)
				}
			}
			if runs, err = j.Runs(root); err != nil || len(runs) != 1 || runs[0].ID != "r2" {
				t.Errorf("after the next Forget Runs = %+v, %v; want r2 alone", runs, err)
			}
		})
	}
}
