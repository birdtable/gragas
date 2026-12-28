package journeys

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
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

// TestCheckHoldsPlacedAgentFilesOnAMachineThatApprovedNoHarness: a project
// whose agent files are placed is checked on a machine that approved nothing.
// The files cannot be held to the release there, so check ends not ready and
// gives the line that approves the harness. Before anything is placed, the same
// kind of machine says nothing of agent files and ends done. In a fresh clone
// of the project on such a machine, the approval check prints, shown and then
// taken with its digest, ends the check done with nothing left unheld.
//
// Risk: an edited agent file goes unseen under a check that ends done.
func TestCheckHoldsPlacedAgentFilesOnAMachineThatApprovedNoHarness(t *testing.T) {
	t.Parallel()
	author, _, _, dir := onBuiltRelease(t, takesFromNone, harnessAdded)
	// a machine with the same project, the release fetched and nothing approved
	unapproved := func() result {
		t.Helper()
		env := maps.Clone(author)
		shortFolders(t, env)
		ends(t, "fetch", run(t, dir, env, "fetch", "--apply"), 0, "is fetched")
		return run(t, dir, env, "check")
	}
	const line = "the agent files were not held"
	none := unapproved()
	ends(t, "check with nothing placed", none, 0, "done")
	if strings.Contains(flat(none.stdout+none.stderr), line) {
		t.Errorf("with nothing placed check speaks of agent files\n%s%s", none.stdout, none.stderr)
	}

	env := maps.Clone(author)
	ends(t, "fetch", run(t, dir, env, "fetch", "--apply"), 0, "is fetched")
	shown := run(t, dir, env, "plugin", "approve", "--from-lock")
	// the line holds the one digest over all the plugins; a row holds one plugin's
	digest := lockLine.FindStringSubmatch(strings.Join(strings.Fields(shown.stdout+shown.stderr), " "))
	if digest == nil {
		t.Fatalf("the approval shows no digest\n%s%s", shown.stdout, shown.stderr)
	}
	ends(t, "the approval", run(t, dir, env, "plugin", "approve", "--from-lock", "--digest", digest[1], "--apply"), 0, "done")
	asPlanned(t, dir, env, "init --agents", "init", "--agents", moveHarness)

	ends(t, "check with files placed", unapproved(), 4, line,
		"gragas plugin approve "+moveHarness+"@"+moveHarnessVersion)

	// a fresh clone on another machine: the printed line is what cures it
	commitAll(t, dir, author)
	clone, env := t.TempDir(), maps.Clone(author)
	shortFolders(t, env)
	gitIn(t, clone, env, "clone", "-q", dir, ".")
	gittest.SetConfig(t, clone, "gc.auto", "0")
	gittest.SetConfig(t, clone, "maintenance.auto", "false")
	ends(t, "fetch in the clone", run(t, clone, env, "fetch", "--apply"), 0, "is fetched")
	ref := moveHarness + "@" + moveHarnessVersion
	ends(t, "check in the clone", run(t, clone, env, "check"), 4, line, "gragas plugin approve "+ref)
	screen := run(t, clone, env, "plugin", "approve", ref)
	ends(t, "the printed approval's screen", screen, 0, ref)
	sum := recordDigest.FindString(screen.stdout + screen.stderr)
	if sum == "" {
		t.Fatalf("the printed approval shows no digest\n%s%s", screen.stdout, screen.stderr)
	}
	ends(t, "the printed approval", run(t, clone, env, "plugin", "approve", ref, "--digest", sum, "--apply"), 0, "done")
	cured := run(t, clone, env, "check")
	ends(t, "check after the approval", cured, 0, "done")
	if strings.Contains(flat(cured.stdout+cured.stderr), line) {
		t.Errorf("after the approval check still speaks of agent files\n%s%s", cured.stdout, cured.stderr)
	}
}
