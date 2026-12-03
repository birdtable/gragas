package coreapi_test

import (
	"path"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/config"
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
	home := w.Seed("/home", map[string]string{})
	w.Instant(time.Unix(1_800_000_000, 0))
	a := asked()
	a.Files = coreapi.ProjectNames{Lock: ".gragas/lock.yaml", Manifest: ".gragas/manifest.yaml"}
	a.Kept = coreapi.Kept{Parent: "/home", Name: "cache", Version: "1.0.0", Rel: config.CachePath,
		Abs: func(rel string) string { return path.Join("/home/cache", rel) }}
	file := "cache/" + config.CachePath(config.ExplainFolder, digest.Hex([]byte(l.Root)))

	check := func() string {
		t.Helper()
		if _, err := checkIn(t, w, l, a); err != nil {
			t.Fatal(err)
		}
		got, ok := w.File(home, file)
		if !ok {
			t.Fatalf("no index at %s", file)
		}
		w.SeedOutside(path.Join("/home", file), got)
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
