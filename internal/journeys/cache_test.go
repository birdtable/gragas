package journeys

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"
)

// folders are fresh state and cache folders, so a golden never holds what
// another journey left in the shared ones. Their root's path holds no test's
// name (filestest.Private), so a release fetched into the cache stays inside
// Windows' 260-character path whatever the test is called: a pack file's
// path under a long test's t.TempDir went past it, and git refused to write it.
func folders(t *testing.T) (env map[string]string, state string) {
	t.Helper()
	root := filestest.Private(t)
	env = map[string]string{stateKey: filepath.Join(root, "state"), cacheKey: filepath.Join(root, "cache")}
	return env, appFolders(t, env).State
}

// TestTheCacheListGoldens: cache list on an empty machine and its help, as a
// pipe at 80, 60 and 40 columns, each against its golden, written only with
// -update by a person who reads the diff (cli.look.8). Risk: a listing that
// changes shape unseen.
func TestTheCacheListGoldens(t *testing.T) {
	t.Parallel()
	repo := fixture(t)
	for _, cols := range []string{"80", "60", "40"} {
		for _, tc := range []struct {
			name string
			args []string
		}{
			{"cache-list", []string{"cache", "list"}},
			{"cache-help", []string{"cache", "--help"}},
		} {
			t.Run(tc.name+"-"+cols, func(t *testing.T) {
				env, _ := folders(t)
				env["COLUMNS"] = cols
				r := run(t, repo, env, tc.args...)
				got := "$ gragas " + strings.Join(tc.args, " ") + "\n--- stdout\n" + r.stdout + "--- stderr\n" + r.stderr
				uitest.Golden(t, tc.name+"-"+cols, got)
			})
		}
	}
}

// TestCacheListJSONIsOneDocumentAndNullsSayWhy: --json is one document with a
// schema number; an empty machine holds nothing (size 0), a figure with no
// answer is null, and the reason is beside it (cli.output.9).
func TestCacheListJSONIsOneDocumentAndNullsSayWhy(t *testing.T) {
	t.Parallel()
	env, _ := folders(t)
	r := run(t, fixture(t), env, "cache", "list", "--json")
	if r.code != 0 {
		t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	var doc struct {
		Schema float64 `json:"schema"`
		Keep   string  `json:"keep"`
		Kinds  []struct {
			Kind       string   `json:"kind"`
			Size       *float64 `json:"size"`
			Oldest     *float64 `json:"oldest"`
			OldestNote string   `json:"oldest_note"`
		} `json:"kinds"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, r.stdout)
	}
	// Eight kinds: the tools kind of a grant's cache_vars, the store's speed
	// copies and the kept plugin answers are listed.
	if doc.Schema != 1 || doc.Keep != "30d" || len(doc.Kinds) != 8 {
		t.Fatalf("schema %v keep %q kinds %d", doc.Schema, doc.Keep, len(doc.Kinds))
	}
	for _, k := range doc.Kinds {
		if k.Size == nil || *k.Size != 0 || k.Oldest != nil || k.OldestNote == "" {
			t.Errorf("%s: %+v, want size 0 and a null oldest with its reason", k.Kind, k)
		}
	}
	uitest.Golden(t, "json-cache-list", r.stdout)
}

// snapshot is every path under dirs with its kind, and a file's size and
// modification time, so a file made, changed, touched or removed, and a folder
// made, show. A folder's own size and time are not read: what a system keeps
// there is its own (a size of blocks or entries, a time it moves when a name is
// added), and a name added or removed shows as a path.
// Each path's own record is read with Lstat, not the walk's entry: a file
// system may answer the entry from the folder's copy, brought up to date
// later, as when a reader opens the file, so a run that only read would show
// as a change.
func snapshot(t *testing.T, dirs ...string) []string {
	t.Helper()
	var out []string
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if errors.Is(err, os.ErrNotExist) && p == dir {
				out = append(out, p+" absent")
				return filepath.SkipDir
			}
			if err != nil {
				return err
			}
			info, err := os.Lstat(p)
			if err != nil {
				return err
			}
			if d.IsDir() {
				out = append(out, p+" dir")
				return nil
			}
			out = append(out, fmt.Sprintf("%s file size=%d mtime=%d", p, info.Size(), info.ModTime().UnixNano()))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// TestCacheListReadsAndWritesNothing: against a state folder that holds the
// working folder's file journal with an open run, and a cache folder that
// holds a file, list counts them and leaves both folders exactly as it found
// them: no file made, changed, touched or removed, and no folder made, the
// journal folder of a root no run has begun in among them. It reads through
// the Tree and never writes (the persisted-files test of the issue follows
// with clear, the only cache command that writes). Risk: a listing that
// creates the folder it lists.
func TestCacheListReadsAndWritesNothing(t *testing.T) {
	t.Parallel()
	env, state := folders(t)
	cache := appFolders(t, env).Cache
	repo := fixture(t)
	plantRuns(t, repo, state, []plantedRun{genRun("r1", "open", "a.txt", "half")})
	put(t, state, map[string]string{"unrelated.keep-me": "x"})
	put(t, cache, map[string]string{"explain/index": "index"})
	// A folder that is not there stays not there.
	absent := filepath.Join(filepath.Dir(cache), "never-made")
	before := snapshot(t, state, cache, absent)
	for _, at := range []string{repo, fixture(t)} {
		r := run(t, at, env, "cache", "list", "--json")
		if r.code != 0 {
			t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
		var doc struct {
			Kinds []struct {
				Kind  string `json:"kind"`
				Files int    `json:"files"`
				Open  *int   `json:"open"`
			} `json:"kinds"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
			t.Fatal(err)
		}
		open := map[string]int{repo: 1}[at]
		if j := doc.Kinds[0]; j.Kind != "journal" || j.Files == 0 || j.Open == nil || *j.Open != open {
			t.Errorf("journal row %+v from %s, want the journal's files and %d open runs, the folder's own", j, at, open)
		}
		if e := doc.Kinds[1]; e.Kind != "explain" || e.Files != 1 {
			t.Errorf("explain row %+v, want the one file of the cache folder", e)
		}
	}
	if after := snapshot(t, state, cache, absent); !slices.Equal(before, after) {
		t.Errorf("a list changed what it read:\nbefore %v\nafter  %v", before, after)
	}
}

// TestCacheClearRemovesEverySpeedCopy: a clear takes every copy of a
// rulebook's tables, its digest and the file a killed write left aside, a copy
// written just now among them, counts them in its plan, and follows no link:
// a link at a copy's name and at a version's stay, with what they lead to.
// Risk: a rulebook still in the cache after a person cleared it, or a clear
// that removes a file outside it.
func TestCacheClearRemovesEverySpeedCopy(t *testing.T) {
	t.Parallel()
	env, _ := folders(t)
	cache := appFolders(t, env).Cache
	outside := filestest.Private(t)
	put(t, outside, map[string]string{"kept.duckdb": "not the cache's"})
	put(t, cache, map[string]string{
		"copy/v1/a.duckdb": "tables", "copy/v1/a.duckdb.sha256": "digest", "copy/v1/.b.duckdb.0123.tmp": "half",
		"copy/v0/c.duckdb": "older", "copy/v1/lock": "",
	})
	testenv.Link(t, filepath.Join(outside, "kept.duckdb"), filepath.Join(cache, "copy", "v1", "link.duckdb"))
	testenv.Link(t, outside, filepath.Join(cache, "copy", "v2"))
	repo := fixture(t)

	plan := run(t, repo, env, "cache", "clear", "--json")
	if plan.code != 0 || !strings.Contains(plan.stdout, `"copies": 4`) {
		t.Fatalf("the plan: exit %d, want 4 copies\n%s%s", plan.code, plan.stdout, plan.stderr)
	}
	got := run(t, repo, env, "cache", "clear", "--apply", "--json")
	if got.code != 0 || !strings.Contains(got.stdout, `"copies": 4`) {
		t.Fatalf("the clear: exit %d, want 4 copies removed\n%s%s", got.code, got.stdout, got.stderr)
	}
	for _, name := range []string{"v1/a.duckdb", "v1/a.duckdb.sha256", "v1/.b.duckdb.0123.tmp", "v0/c.duckdb"} {
		if _, err := os.Lstat(filepath.Join(cache, "copy", name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there: %v", name, err)
		}
	}
	for _, p := range []string{filepath.Join(cache, "copy", "v1", "link.duckdb"), filepath.Join(cache, "copy", "v2"), filepath.Join(cache, "copy", "v1", "lock"), filepath.Join(outside, "kept.duckdb")} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("%s was removed: %v", p, err)
		}
	}
}

// put writes files under dir, making the folders between.
func put(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, p, []byte(body))
	}
}

// TestThePopulatedCacheListGoldens: the listing over a state folder that
// holds the working folder's file journal, two closed runs and one still
// open with the copies they kept, and another folder's journal with a run
// open, and a cache folder that holds an entry of a kind that dates nothing.
// At 80, 60 and 40 columns, each against its golden, written only with
// -update by a person who reads the diff. The file journal dates a run by
// the clock it began at, so the oldest's date is masked. Risk: a listing
// whose populated shape, or whose count of another folder's runs, changes
// unseen.
func TestThePopulatedCacheListGoldens(t *testing.T) {
	t.Parallel()
	date := regexp.MustCompile(`\b2[0-9]{3}-[0-9]{2}-[0-9]{2}\b`)
	for _, cols := range []string{"80", "60", "40"} {
		t.Run("cache-list-populated-"+cols, func(t *testing.T) {
			t.Parallel()
			env, state := folders(t)
			repo, other := fixture(t), fixture(t)
			put(t, repo, map[string]string{"a.txt": "a file a run replaced"})
			plantRuns(t, repo, state, []plantedRun{genRun("r1", "done", "a.txt", "new"), genRun("r3", "done", "b.txt", "made"), genRun("r2", "open", "a.txt", "half")})
			plantRuns(t, other, state, []plantedRun{genRun("r9", "open", "c.txt", "half")})
			put(t, appFolders(t, env).Cache, map[string]string{"explain/index": "an index of some length, kept for explain"})
			env["COLUMNS"] = cols
			r := run(t, repo, env, "cache", "list")
			if r.code != 0 {
				t.Fatalf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
			}
			uitest.Golden(t, "cache-list-populated-"+cols, date.ReplaceAllString("$ gragas cache list\n--- stdout\n"+r.stdout+"--- stderr\n"+r.stderr, "YYYY-MM-DD"))
		})
	}
}
