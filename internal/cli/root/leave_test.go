package root

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/exit"
)

// TestAProjectLeavesAndIsSetUpAgain: a project init set up shows what a leaving
// takes and writes nothing, then leaves with --apply: the folder holds what it
// held before init, and the source is asked for nothing. A second leave ends done
// with nothing to do. The same init then sets the project up again, to the same
// pin and the same lock as the first time.
//
// Risk: a leaving that fetches, that leaves a record an init after it stops on,
// or that a person can run once and never be sure of.
func TestAProjectLeavesAndIsSetUpAgain(t *testing.T) {
	t.Parallel()
	set := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply"}
	j, _ := releasedInit(t, nil, set...)
	before := folderFiles(t, j)
	runs := func(want int, args ...string) string {
		t.Helper()
		told, shown := len(j.told()), len(sayOf(j))
		j.p.Args = args
		code := j.run()
		said := j.told()[told:] + sayOf(j)[shown:]
		if code != want {
			t.Fatalf("gragas %v ends %d, want %d\n%s", args, code, want, said)
		}
		return said
	}
	setUp := append([]string{"init", "--kind", "project"}, set...)
	runs(exit.Done, setUp...)
	held := folderFiles(t, j)
	if len(held) <= len(before) {
		t.Fatalf("init wrote nothing to leave: %v", slices.Sorted(maps.Keys(held)))
	}

	asked := countsAsks(j)
	said := runs(exit.Declined, "leave")
	for _, want := range []string{"remove " + pinPath, "remove " + agentLockPath, "folders left empty", "gragas leave --apply"} {
		if !strings.Contains(said, want) {
			t.Errorf("the plan lacks %q:\n%s", want, said)
		}
	}
	if now := folderFiles(t, j); !maps.Equal(now, held) {
		t.Fatalf("the plan of a leaving changed the folder: %v", slices.Sorted(maps.Keys(now)))
	}
	// a machine that never fetched the release: the plan says so, and the project
	// can still leave
	j.sc.out.Seed(config.ReleasesDir(j.p.Config.CacheDir), nil)
	if said := inOneLine(runs(exit.Declined, "leave")); !strings.Contains(said, "which rules held here could not be read") {
		t.Errorf("the plan does not say that the release could not be read:\n%s", said)
	}
	if said := inOneLine(runs(exit.Done, "leave", "--apply")); !strings.Contains(said, "nothing is left in .gragas/") {
		t.Errorf("the run does not name the folder it emptied:\n%s", said)
	}
	if now := folderFiles(t, j); !maps.Equal(now, before) {
		t.Errorf("after the leaving the folder holds %v, want %v", slices.Sorted(maps.Keys(now)), slices.Sorted(maps.Keys(before)))
	}
	if said := runs(exit.Done, "leave", "--apply"); !strings.Contains(said, "nothing to do") {
		t.Errorf("a second leaving says:\n%s", said)
	}
	if r, n := asked.releases.Load(), asked.tags.Load(); r != 0 || n != 0 {
		t.Errorf("the leaving asked the source for %d releases and %d tags, want none", r, n)
	}

	runs(exit.Done, setUp...)
	again := folderFiles(t, j)
	for _, at := range []string{pinPath, agentLockPath} {
		if again[at] != held[at] {
			t.Errorf("%s after a second init is\n%s\nwant\n%s", at, again[at], held[at])
		}
	}
}
