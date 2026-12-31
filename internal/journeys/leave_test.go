package journeys

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

// TestLeaveIsPlannedThenTakesOnlyWhatGragasWrote: the built binary in a project
// with a pin, a lock, two placed files the lock lists and a file of its own.
// leave shows what would go and writes nothing; with --apply every file gragas
// wrote is gone and the project's own are byte for byte as before. Risk: a plan
// that writes, or a leave that takes a file of the project's.
func TestLeaveIsPlannedThenTakesOnlyWhatGragasWrote(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = "80", ""
	dir := behindRepo(t, nextRelease(t, parentFiles(t)))
	placeFiles(t, dir)
	put(t, dir, map[string]string{"README.md": "the project's own\n"})
	before := filesBelow(t, dir)
	own := maps.Clone(before)
	maps.DeleteFunc(own, func(p, _ string) bool { return strings.Contains(filepath.ToSlash(p), "/.gragas/") })

	ends(t, "leave", run(t, dir, env, "leave"), 6, "declined", "remove .gragas/lock.json")
	if now := filesBelow(t, dir); !maps.Equal(now, before) {
		t.Fatalf("leave with no --apply wrote: %v", now)
	}
	ends(t, "leave --apply", run(t, dir, env, "leave", "--apply"), 0, "done")
	if now := filesBelow(t, dir); !maps.Equal(now, own) {
		t.Fatalf("after leave --apply the project holds\n%v\nwant its own files alone\n%v", now, own)
	}
}
