package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestAHarnessOfABuiltReleaseIsOffUntilTheProjectOptsIn: gragas release ships
// the harness plugin of the rulebook's lock, and says so in its plan. On a
// machine that approved nothing, a project on that release is checked with the
// harness off: nothing of it is written, and no approval is asked for. Opting in
// asks for one. The approval over the project's lock shows the harness's row,
// where it writes and that it is off, and only its digest then opts in.
//
// Risk: a harness that comes with a release writes for an agent before a person
// on that machine said yes to it. Planted: a row of the lock taken for an opt-in,
// and the harness left out of the release.
func TestAHarnessOfABuiltReleaseIsOffUntilTheProjectOptsIn(t *testing.T) {
	t.Parallel()
	author, _, first, dir := onBuiltRelease(t, takesFromNone, harnessAdded)
	at := "plugins/" + moveHarness + "/" + moveHarnessVersion + "/"
	var ships []string
	for name := range first.files {
		if strings.HasPrefix(name, "plugins/") {
			ships = append(ships, name)
		}
	}
	slices.Sort(ships)
	if want := []string{at + "plugin.json", at + "plugin.wasm"}; !slices.Equal(ships, want) {
		t.Fatalf("the release ships %q, want %q", ships, want)
	}

	// another person's machine: the same project, no approval and no release yet
	env := maps.Clone(author)
	shortFolders(t, env)
	ends(t, "fetch", run(t, dir, env, "fetch", "--apply"), 0, "is fetched")
	folder := filepath.Join(dir, ".helper")
	off := func(when string) {
		t.Helper()
		if _, err := os.Lstat(folder); !os.IsNotExist(err) {
			t.Fatalf("%s the harness's folder is there: %v", when, err)
		}
	}
	checked(t, dir, env, "with the harness off")
	off("after check")
	ends(t, "init --agents with no approval", run(t, dir, env, "init", "--agents", moveHarness, "--apply"), 4, "is not approved")
	off("after an opt-in nobody approved")

	shown := run(t, dir, env, "plugin", "approve", "--from-lock")
	ends(t, "the approval's screen", shown, 0, moveHarness+"@"+moveHarnessVersion, ".helper")
	// the screen breaks its lines, so they are joined before they are read
	screen := strings.Join(strings.Fields(shown.stdout+shown.stderr), " ")
	line := lockLine.FindStringSubmatch(screen)
	if line == nil || !strings.Contains(screen, "nothing of it is written until the project opts in") {
		t.Fatalf("the approval does not say the harness is off, or ends on no line with a digest\n%s", screen)
	}
	ends(t, "the approval", run(t, dir, env, "plugin", "approve", "--from-lock", "--digest", line[1], "--apply"), 0, "done")
	off("after the approval")

	asPlanned(t, dir, env, "init --agents", "init", "--agents", moveHarness)
	if _, err := os.Stat(filepath.Join(folder, "RULES.md")); err != nil {
		t.Errorf("init --agents wrote no index: %v", err)
	}
	checked(t, dir, env, "with the harness on")
}
