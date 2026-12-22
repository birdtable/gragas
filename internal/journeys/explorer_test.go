package journeys

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// Risk: an explorer of working files that does not say it is unreleased, or a
// second write that changes a folder already right.
func TestExplorerWritesARulebookMarkedUnreleased(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--strength", "must", "--statement", "Return errors, do not panic.", "--apply"); r.code != 0 {
		t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	args := []string{"explorer", "--packaging", "standalone", "--out", "site"}
	ends(t, "explorer", fixedClockRun(t, dir, "200", args...), 0, "done", "the rules of the working files, unreleased")
	if page := read(t, dir, "site/index.html"); !strings.Contains(page, `"released":false`) || !strings.Contains(page, "go.errors.1") {
		t.Errorf("the page does not hold the rows, marked unreleased:\n%s", page)
	}
	before := tree(t, dir)
	ends(t, "explorer again", fixedClockRun(t, dir, "200", args...), 0, "done", "0 files written, 0 removed")
	if !maps.Equal(before, tree(t, dir)) {
		t.Error("a second write changed the folder")
	}
	said := fixedClockRun(t, dir, "80", append(args, "--json")...)
	if said.code != 0 {
		t.Fatalf("explorer --json: exit %d\n%s%s", said.code, said.stdout, said.stderr)
	}
	uitest.Golden(t, "explorer-json", transcript(append(args, "--json"), said))
}

// Risk: a folder with neither a rulebook nor a pin gets an empty explorer.
func TestExplorerWithoutARulebookIsNotReady(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := newFolder(t)
	ends(t, "explorer", fixedClockRun(t, dir, "80", "explorer", "--packaging", "standalone", "--out", "site"), 4, "not ready", "gragas init")
	ends(t, "explorer with no packaging", run(t, dir, env, "explorer", "--out", "site"), 2, "usage", "--packaging")
	for _, cols := range []string{"40", "60", "80"} {
		env["COLUMNS"] = cols
		uitest.Golden(t, "explorer-help-"+cols, transcript([]string{"explorer", "--help"}, run(t, dir, env, "explorer", "--help")))
	}
}
