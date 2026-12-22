package journeys

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// farAhead is a clock in the year 2100, at which every closed run a journey
// plants began longer ago than the keep age.
const farAhead = "4102444800"

// oldRuns are the closed runs of a clearRoot, oldest first, and openRun the
// one a crash left open after them.
func oldRuns() []string { return []string{"r1", "r2", "r3"} }

const openRun = "r4"

// A clearRoot is a folder whose journal holds three closed runs past the keep
// age, one of them rolled back, and an open one, on a machine whose cache
// holds a scratch folder a stopped run left and a tool's kept cache folder.
type clearRoot struct {
	*commandRoot
	cache string
	// files is the folder before any clear, and said what journal restore
	// answers for each closed run then.
	files, said map[string]string
}

func newClearRoot(t *testing.T) clearRoot {
	t.Helper()
	dir := newFolder(t)
	env, state := folders(t)
	put(t, dir, map[string]string{"a.txt": "old", "b.txt": "old", "c.txt": "old", "e.txt": "old"})
	one := genRun("r1", "done", "a.txt", "new")
	one.Writes = append(one.Writes, plantedWrite{Path: "b.txt", Data: "new"})
	plantRuns(t, dir, state, []plantedRun{
		one, genRun("r2", "rolled back", "c.txt", "new"), genRun("r3", "done", "d.txt", "made"), genRun(openRun, "open", "e.txt", "half"),
	})
	r := clearRoot{commandRoot: &commandRoot{dir: dir, state: state, env: env, clock: farAhead}, cache: appFolders(t, env).Cache}
	put(t, r.cache, map[string]string{"scratch/run-left/a.txt": "x", "tools/" + strings.Repeat("ab", 16) + "/a.txt": "x"})
	r.files, r.said = r.snapshot(t), map[string]string{}
	for _, id := range oldRuns() {
		r.said[id] = r.restore(t, id)
	}
	return r
}

// restore is what journal restore answers for the run: its exit and its
// document, which says each kept copy, once its bytes are read, and holds
// none of them when one does not hold what the run kept.
func (r clearRoot) restore(t *testing.T, id string) string {
	t.Helper()
	res := r.runTo(t, nil, "journal", "restore", id, "--json")
	return fmt.Sprintf("exit %d\n%s", res.code, res.stdout)
}

// left is what is wrong with the root after a clear was killed: a run that is
// neither as it was nor gone, one forgotten before an older one, the open run
// moved, or a file of the root changed. gone is how many runs are.
func (r clearRoot) left(t *testing.T) (bad []string, gone int) {
	t.Helper()
	listed := r.listed(t, "")
	if listed[openRun] != "open" {
		bad = append(bad, fmt.Sprintf("the open run is %q", listed[openRun]))
	}
	kept := false
	for _, id := range oldRuns() {
		state, there := listed[id]
		switch {
		case !there && kept:
			bad = append(bad, id+" is gone and an older run is not")
		case !there:
			gone++
		case state == "open":
			bad = append(bad, id+" is open")
		case r.restore(t, id) != r.said[id]:
			bad = append(bad, id+" is listed and not whole: journal restore says "+r.restore(t, id))
		}
		kept = kept || there
	}
	if !maps.Equal(r.snapshot(t), r.files) {
		bad = append(bad, "a file of the root changed")
	}
	return bad, gone
}

// finish runs the next clear, and says what it left that a clear removes.
func (r clearRoot) finish(t *testing.T) (bad []string) {
	t.Helper()
	if res := r.runTo(t, nil, "cache", "clear", "--apply"); res.code != 0 {
		return []string{fmt.Sprintf("the next clear: exit %d\n%s%s", res.code, res.stdout, res.stderr)}
	}
	if listed := r.listed(t, ""); len(listed) != 1 || listed[openRun] != "open" {
		bad = append(bad, fmt.Sprintf("the next clear left the runs %v, want the open one alone", listed))
	}
	for _, kind := range []string{"scratch", "tools"} {
		entries, err := os.ReadDir(filepath.Join(r.cache, kind))
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) > 0 {
			bad = append(bad, fmt.Sprintf("the next clear left %v in %s", entries, kind))
		}
	}
	if !maps.Equal(r.snapshot(t), r.files) {
		bad = append(bad, "the next clear changed a file of the root")
	}
	return bad
}

// TestACrashInsideACacheClearLeavesEachRunClosedOrGone is the crash injection
// of cache clear (store.recovery.2), which gate/crash.json names for it: the
// clear, as cmd/gragas wires it, is killed with SIGKILL on each side of the
// removal of every old run, of the scratch folders and of the tools' caches.
// Each old run is then whole, journal restore answering what it did before, or
// gone, the oldest first; the open run is open, no file of the root changed,
// and the next clear ends done with nothing left to remove. Risk: a clear that
// keeps no record of its own and leaves, when it dies, a run a later command
// trips on. Planted: a clear that forgets the newest run first, and, below, a
// copy taken away.
func TestACrashInsideACacheClearLeavesEachRunClosedOrGone(t *testing.T) {
	t.Parallel()
	whole := newClearRoot(t)
	res := whole.runTo(t, nil, "cache", "clear", "--apply")
	stages := boundariesOf(t, res)
	kills := []struct {
		name string
		gone int // how many of the old runs are
	}{
		{"before r1 is removed", 0},
		{"after r1 is removed", 1},
		{"before r2 is removed", 1},
		{"after r2 is removed", 2},
		{"before r3 is removed", 2},
		{"after r3 is removed", 3},
		{"before the scratch folders are swept", 3},
		{"after the scratch folders are swept", 3},
		{"before the tools' caches are swept", 3},
		{"after the tools' caches are swept", 3},
	}
	if res.code != 0 || len(stages) != len(kills) {
		t.Fatalf("a whole clear: exit %d with %d boundaries, want 0 with %d, two for each run and each sweep\n%s%s", res.code, len(stages), len(kills), res.stdout, res.stderr)
	}
	for at, kill := range kills {
		t.Run(kill.name, func(t *testing.T) {
			t.Parallel()
			r := newClearRoot(t)
			r.killAt(t, at, stages[at], "", "cache", "clear", "--apply")
			bad, gone := r.left(t)
			if gone != kill.gone {
				bad = append(bad, fmt.Sprintf("%d of the old runs are gone, want %d", gone, kill.gone))
			}
			if bad = append(bad, r.finish(t)...); len(bad) > 0 {
				t.Error(strings.Join(bad, "\n"))
			}
		})
	}
}

// TestARunHalfForgottenIsRefusedByRestoreAndTheNextClearRemovesIt: a clear
// killed inside the removal of one run leaves it closed with a copy missing
// and one still there. journal restore then ends refused, names the missing
// copy, says no line for either file and changes nothing, the checker of the
// crash test calls the run not whole, and the next clear removes it. Risk: a
// person told to put back half a run.
func TestARunHalfForgottenIsRefusedByRestoreAndTheNextClearRemovesIt(t *testing.T) {
	t.Parallel()
	type restoration struct {
		Files   []struct{ From string } `json:"files"`
		Lines   []string                `json:"lines"`
		Damaged []struct {
			Path string `json:"path"`
			Copy string `json:"copy"`
		} `json:"damaged"`
	}
	r := newClearRoot(t)
	// A restore that is refused says its document as the data of its ending.
	read := func(code int, into any) {
		res := r.runTo(t, nil, "journal", "restore", "r1", "--json")
		if err := json.Unmarshal([]byte(res.stdout), into); err != nil || res.code != code {
			t.Fatalf("journal restore: exit %d, want %d, %v\n%s%s", res.code, code, err, res.stdout, res.stderr)
		}
	}
	var before restoration
	read(0, &before)
	if len(before.Files) != 2 || len(before.Lines) != 2 {
		t.Fatalf("the whole run is said as %+v, want a line for each of its two files", before)
	}
	gone := before.Files[0].From
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	var ending struct {
		Data restoration `json:"data"`
	}
	read(5, &ending)
	after := ending.Data
	if len(after.Damaged) != 1 || after.Damaged[0].Copy != gone || len(after.Files)+len(after.Lines) != 0 {
		t.Errorf("with %s gone, journal restore says %+v, want that copy named and no line", gone, after)
	}
	res := r.runTo(t, nil, "journal", "restore", "r1")
	if said := res.stdout + res.stderr; res.code != 5 || strings.Contains(said, "cp --") || !strings.Contains(said, "is damaged") {
		t.Errorf("exit %d, want 5 with the damage and no line to paste\n%s", res.code, said)
	}
	if bad, _ := r.left(t); len(bad) != 1 || !strings.HasPrefix(bad[0], "r1 is listed and not whole") {
		t.Errorf("the crash test's checker says %q, want r1 not whole and nothing else", bad)
	}
	if bad := r.finish(t); len(bad) > 0 {
		t.Error(strings.Join(bad, "\n"))
	}
}
