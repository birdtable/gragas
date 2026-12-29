package coreapi_test

import (
	"path"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
)

// TestCheckKeepsTheExplainIndexOnItsFirstNeed: the first check writes the
// index of the pinned release under the cache folder, which it makes; a second
// check over the same lock and manifests leaves the kept index as it was;
// a change to a manifest has the next check write it again.
func TestCheckKeepsTheExplainIndexOnItsFirstNeed(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{
		"Taskfile.yml": taskfileWith, ".gragas/lock.json": "lock\n", "pkg/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
	}, "go")
	l.Pin.Version = "1.0.0"
	walkedPin(t, w, &l)
	home := w.Seed("/kept", map[string]string{})
	w.Instant(time.Unix(1_800_000_000, 0))
	a := asked()
	a.Files = coreapi.ProjectNames{Lock: ".gragas/lock.json", Manifest: ".gragas/manifest.json"}
	a.Kept = coreapi.Kept{Parent: "/kept", Name: "cache", Version: "1.0.0", Rel: func(kind, d string) string { return kind + "/" + d },
		Abs: func(rel string) string { return path.Join("/kept/cache", rel) }}
	file := "cache/" + path.Join("explain", digest.Hex([]byte(l.Root)))
	heldAs(t, w, &l, &a, "1.0.0", projBook(goRules(rule("go.errors.1", "active", "task", "lint"))))
	walkedPin(t, w, &l)

	check := func() string {
		t.Helper()
		if _, err := checkIn(t, w, l, a); err != nil {
			t.Fatal(err)
		}
		got, ok := w.File(home, file)
		if !ok {
			t.Fatalf("no index at %s", file)
		}
		w.SeedOutside(path.Join("/kept", file), got)
		return got
	}
	first := check()
	if !strings.Contains(first, "go.errors.1") || !strings.Contains(first, "task:lint") || !strings.Contains(first, "pkg/.gragas/manifest.json") {
		t.Fatalf("the index = %q, want the rule, its entry and the manifest", first)
	}
	w.Instant(time.Unix(1_800_000_100, 0))
	if again := check(); again != first {
		t.Errorf("a check over the same lock and manifests wrote the index again:\n%s\nwas\n%s", again, first)
	}
	w.Seed(string(l.Root), map[string]string{
		"Taskfile.yml": taskfileWith, ".gragas/lock.json": "lock\n", "pkg/.gragas/manifest.json": jsonLine("format: 1\nname: changed\nparts: [go]\n"),
	})
	if after := check(); after == first {
		t.Errorf("a changed manifest left the index as it was")
	}
}

// keptWorld is a project whose book is a release when release is set, a
// folder of the repository otherwise, with a cache folder at /kept, kept for
// a build whose version has spaces, as every real build's has.
func keptWorld(t *testing.T, release bool) (projWorld, project.Loaded, coreapi.ProjectAsk, func() (string, bool)) {
	t.Helper()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{
		"Taskfile.yml": taskfileWith, ".gragas/lock.json": "lock\n", "pkg/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
	}, "go")
	if release {
		l.Pin.Version = "1.0.0"
		walkedPin(t, w, &l)
	}
	home := w.Seed("/kept", map[string]string{})
	w.Instant(time.Unix(1_800_000_000, 0))
	a := asked()
	a.Files = coreapi.ProjectNames{Lock: ".gragas/lock.json", Manifest: ".gragas/manifest.json"}
	a.Kept = coreapi.Kept{Parent: "/kept", Name: "cache", Version: coreapi.CacheVersion("v0.1.0 (81254d2) go1.27.4"),
		Rel: func(kind, d string) string { return kind + "/" + d }, Abs: func(rel string) string { return path.Join("/kept/cache", rel) }}
	if release {
		heldAs(t, w, &l, &a, "1.0.0", projBook(goRules(rule("go.errors.1", "active", "task", "lint"))))
		walkedPin(t, w, &l)
	}
	file := "cache/" + path.Join("explain", digest.Hex([]byte(l.Root)))
	kept := func() (string, bool) {
		got, ok := w.File(home, file)
		if ok {
			w.SeedOutside(path.Join("/kept", file), got)
		}
		return got, ok
	}
	return w, l, a, kept
}

// TestAKeptIndexOfARealBuildIsWarm: for a build whose version has spaces,
// kept through CacheVersion, a second check later over the same release
// leaves the index as it was, and another release's content hash has it
// written again.
func TestAKeptIndexOfARealBuildIsWarm(t *testing.T) {
	t.Parallel()
	w, l, a, kept := keptWorld(t, true)
	if _, err := checkIn(t, w, l, a); err != nil {
		t.Fatal(err)
	}
	first, ok := kept()
	if !ok {
		t.Fatal("the first check kept no index")
	}
	w.Instant(time.Unix(1_800_000_100, 0))
	if _, err := checkIn(t, w, l, a); err != nil {
		t.Fatal(err)
	}
	if again, _ := kept(); again != first {
		t.Fatalf("a second check wrote the index again, so it was never warm:\n%s\nwas\n%s", again, first)
	}
	other := projBook(goRules(rule("go.errors.1", "active", "task", "lint")))
	other["NOTES.md"] = "another release\n"
	heldAs(t, w, &l, &a, "1.0.0", other)
	walkedPin(t, w, &l)
	if _, err := checkIn(t, w, l, a); err != nil {
		t.Fatal(err)
	}
	if after, _ := kept(); after == first {
		t.Errorf("another release's content hash left the index as it was")
	}
}

// TestAFolderBookKeepsNoIndex: a book that is a folder of the repository
// may have a statement edited by hand with no history line, so no index is
// kept for it, before the edit or after.
func TestAFolderBookKeepsNoIndex(t *testing.T) {
	t.Parallel()
	w, l, a, kept := keptWorld(t, false)
	if _, err := checkIn(t, w, l, a); err != nil {
		t.Fatal(err)
	}
	if got, ok := kept(); ok {
		t.Fatalf("a folder book kept an index:\n%s", got)
	}
	w.Seed(string(l.Rulebook), projBook(goRules(changed(rule("go.errors.1", "active", "task", "lint"), func(r *model.Rule) { r.Statement = "Hold lint everywhere." }))))
	if _, err := checkIn(t, w, l, a); err != nil {
		t.Fatal(err)
	}
	if got, ok := kept(); ok {
		t.Errorf("a folder book kept an index after a hand edit:\n%s", got)
	}
}
