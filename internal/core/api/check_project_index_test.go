package coreapi_test

import (
	"path"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
)

// TestCheckKeepsTheExplainIndexOnItsFirstNeed: the first check writes the
// index of the pinned book under the cache folder, which it makes; a second
// check over the same lock and manifests leaves the kept index as it was;
// a change to a manifest has the next check write it again.
func TestCheckKeepsTheExplainIndexOnItsFirstNeed(t *testing.T) {
	t.Parallel()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), map[string]string{
		"Taskfile.yml": taskfileWith, ".gragas/lock.yaml": "lock\n", "pkg/.gragas/manifest.yaml": "parts: [go]\n",
	}, "go")
	home := w.Seed("/kept", map[string]string{})
	w.Instant(time.Unix(1_800_000_000, 0))
	a := asked()
	a.Files = coreapi.ProjectNames{Lock: ".gragas/lock.yaml", Manifest: ".gragas/manifest.yaml"}
	a.Kept = coreapi.Kept{Parent: "/kept", Name: "cache", Version: "1.0.0", Rel: func(kind, d string) string { return kind + "/" + d },
		Abs: func(rel string) string { return path.Join("/kept/cache", rel) }}
	file := "cache/" + path.Join("explain", digest.Hex([]byte(l.Root)))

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
	if !strings.Contains(first, "go.errors.1") || !strings.Contains(first, "task:lint") || !strings.Contains(first, "pkg/.gragas/manifest.yaml") {
		t.Fatalf("the index = %q, want the rule, its entry and the manifest", first)
	}
	w.Instant(time.Unix(1_800_000_100, 0))
	if again := check(); again != first {
		t.Errorf("a check over the same lock and manifests wrote the index again:\n%s\nwas\n%s", again, first)
	}
	w.Seed(string(l.Root), map[string]string{
		"Taskfile.yml": taskfileWith, ".gragas/lock.yaml": "lock\n", "pkg/.gragas/manifest.yaml": "parts: [go, ts]\n",
	})
	if after := check(); after == first {
		t.Errorf("a changed manifest left the index as it was")
	}
}

// TestAnEditOfAFolderBookRebuildsTheIndex: with the book a folder of the
// repository, an edit by a command (the rule's new words, and its line
// appended to the book's history) has the next check write the index again
// with the new words, though the lock and the manifests are as they were.
// The index is kept for a build whose version has spaces, as every real
// build's has, through CacheVersion, and a second check of it is warm.
func TestAnEditOfAFolderBookRebuildsTheIndex(t *testing.T) {
	t.Parallel()
	files := map[string]string{"Taskfile.yml": taskfileWith, ".gragas/lock.yaml": "lock\n", "pkg/.gragas/manifest.yaml": "parts: [go]\n"}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	w.SeedSchemas("v3/history.schema.json")
	home := w.Seed("/kept", map[string]string{})
	w.Instant(time.Unix(1_800_000_000, 0))
	a := asked()
	a.Files = coreapi.ProjectNames{Lock: ".gragas/lock.yaml", Manifest: ".gragas/manifest.yaml"}
	a.Kept = coreapi.Kept{Parent: "/kept", Name: "cache", Version: coreapi.CacheVersion("v0.1.0 (81254d2) go1.27.4"),
		Rel: func(kind, d string) string { return kind + "/" + d }, Abs: func(rel string) string { return path.Join("/kept/cache", rel) }}
	file := "cache/" + path.Join("explain", digest.Hex([]byte(l.Root)))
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
	w.Instant(time.Unix(1_800_000_100, 0))
	if again := check(); again != first {
		t.Fatalf("a second check over an unchanged book wrote the index again, so it was never warm:\n%s\nwas\n%s", again, first)
	}
	edited := strings.Replace(goRules(rule("go.errors.1", "active", "task", "lint")), "Hold lint.", "Hold lint everywhere.", 1)
	if edited == goRules(rule("go.errors.1", "active", "task", "lint")) {
		t.Fatal("the edit changed nothing; the rule's words are not as this test expects")
	}
	w.Seed(string(l.Rulebook), map[string]string{
		"rulebook.yaml": bookIdentity, "structure.yaml": projStructure, "sources.yaml": projSources,
		"language/go/rules/errors.yaml": edited,
		"language/ts/rules/style.yaml":  "format: 3\npart: ts\nconcern: style\nrules: []\n",
		"history.jsonl":                 `{"format":3,"number":1,"kind":"init","entity":"rule:go.errors.1","after":{"status":"proposed"},"who":"team-a","when":"2026-11-01T09:00:00Z","plan":"sha256:0000000000000000000000000000000000000000000000000000000000000000"}` + "\n",
	})
	if after := check(); after == first || !strings.Contains(after, "Hold lint everywhere.") {
		t.Errorf("an edit of the folder book left the index as it was:\n%s", after)
	}
}
