package root

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-run/version"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestCacheListSaysAtWhatAgeCacheClearRemovesEachKind: each kind holds an
// entry younger than the keep age. A kind whose entry cache clear removes is
// one cache list says is cleared after 0d, and every other says the keep age.
// A new kind needs a row here. Risk: a listing that says a thing is kept for
// 30 days when the next clear removes it.
func TestCacheListSaysAtWhatAgeCacheClearRemovesEachKind(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"a.txt": "x"}, "cache", "list", "--json")
	j.p.Config.CacheDir = fakeCache()
	young := int64(clock - 60)
	w := j.sc.out

	j.begin("young", "done", young, put("a.txt", "y"))
	w.Seed(fakeState(), map[string]string{})

	d := strings.Repeat("0a", 32)
	build := version.Read().With(version.Stamp{Version: j.p.Stamped, Commit: j.p.Commit}).String()
	indexed := map[string]string{}
	// The 5 is the cache files' format: a file of another one is removed at any
	// age, which turns the rows of these three kinds red.
	for _, kind := range []string{"explain", "config", "answers"} {
		whole := fmt.Sprintf("gragas-cache %s 5 %s %d %s\n{}", kind, coreapi.CacheVersion(build), young, digest.Hex([]byte("{}")))
		indexed[kind+"/"+d] = whole
		w.SeedOutside(j.p.Config.CacheFile(kind+"/"+d), whole)
		// kept as if gragas had written it: a file with no digest is removed
		// at any age too
		if err := w.Ports().Seals.Seal(kind+"/"+d, model.Digest(digest.Prefixed([]byte(whole)))); err != nil {
			t.Fatal(err)
		}
	}
	above := map[string]string{}
	files := map[string]string{"releases/r/f": "x", "scratch/s/f": "x", "copy/v1/x.duckdb": "x", "tools/k/f": "x"}
	for name, content := range indexed {
		files[name] = content
		above[filepath.Base(fakeCache())+"/"+name] = content
	}
	cache := w.Seed(fakeCache(), files)
	parent := w.Seed(filepath.Dir(fakeCache()), above)
	scratch, err := j.p.World.Sandbox.Prepare(t.Context(), model.Prepare{Level: model.Isolated})
	if err != nil {
		t.Fatal(err)
	}
	w.StopScratch(scratch)
	w.KeepCaches(1)

	gone := func(root model.Root, name string) bool {
		_, there := w.File(root, name)
		return !there
	}
	removed := map[string]func() bool{
		"journal": func() bool {
			for _, r := range j.runs() {
				if r.ID == "young" {
					return false
				}
			}
			return true
		},
		"explain":  func() bool { return gone(parent, filepath.Base(fakeCache())+"/explain/"+d) },
		"config":   func() bool { return gone(parent, filepath.Base(fakeCache())+"/config/"+d) },
		"answers":  func() bool { return gone(parent, filepath.Base(fakeCache())+"/answers/"+d) },
		"releases": func() bool { return gone(cache, "releases/r/f") },
		"scratch":  func() bool { _, there := w.Scratch(scratch); return !there },
		"copy":     func() bool { return gone(cache, "copy/v1/x.duckdb") },
		"tools": func() bool {
			left, err := j.p.World.Steps.CachesLeft()
			if err != nil {
				t.Fatal(err)
			}
			return left == 0
		},
	}
	for kind, is := range removed {
		if is() {
			t.Fatalf("%s holds no entry before the clear", kind)
		}
	}

	var out strings.Builder
	j.p.Stdout = &out
	if code := j.run(); code != exit.Done {
		t.Fatalf("list: exit %d, %s", code, j.told())
	}
	var listed model.CacheListing
	if err := json.Unmarshal([]byte(out.String()), &listed); err != nil {
		t.Fatalf("%v:\n%s", err, out.String())
	}
	j.p.Args = []string{"cache", "clear", "--apply"}
	if code := j.run(); code != exit.Done {
		t.Fatalf("clear: exit %d, %s", code, j.told())
	}

	if len(listed.Kinds) != len(removed) {
		t.Errorf("%d kinds listed and %d rows here", len(listed.Kinds), len(removed))
	}
	for _, k := range listed.Kinds {
		is, ok := removed[k.Kind]
		if !ok {
			t.Errorf("%s: a kind with no row here", k.Kind)
			continue
		}
		want := listed.Keep
		if is() {
			want = "0d"
		}
		if k.ClearedAfter != want {
			t.Errorf("%s: cleared after %s, want %s", k.Kind, k.ClearedAfter, want)
		}
	}
}
