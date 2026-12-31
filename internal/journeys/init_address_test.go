package journeys

import (
	"strings"
	"testing"
)

// TestInitOverAnAddressPrintsBothWorkflowFilesWhole: init in a project on GitHub
// Actions with no package manager, its rulebook at an ssh address, prints the
// workflow that runs check and the weekly one that asks for a newer release, each
// whole. The same project with a package.json gets the first alone. The ssh is a
// stand-in that connects to nothing, and no plugin is approved.
// Risk: the weekly file is made and lost before it is printed, so no person ever
// sees it; or a project that takes the rulebook as a package is told to save it.
// Planted failure: the files made again of the lines alone, or the condition on
// package.json left out.
func TestInitOverAnAddressPrintsBothWorkflowFilesWhole(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"] = "80"
	knownHosts(t, env)
	setPrograms(t, env, map[string]string{"git": journeyGit(t), "ssh": standInSSH(t, releaseRepo(t, env))})
	args := []string{"init", "--kind", "project", "--rulebook", "example", "--from", sshSource, "--version", "1.0.0", "--tags", "part:go"}
	const (
		check  = "Or save .github/workflows/gragas.yml whole:\n  | name: gragas\n"
		weekly = "Save .github/workflows/gragas-upgrade.yml whole too:\n  | name: gragas-upgrade\n"
		asks   = "\n  |         run: gragas upgrade\n"
	)
	project := map[string]string{".github/workflows/ci.yml": "on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"}

	dir := newFolder(t)
	put(t, dir, project)
	got := run(t, dir, env, args...)
	if got.code != 6 {
		t.Fatalf("exit %d, want the plan's 6\n%s%s", got.code, got.stdout, got.stderr)
	}
	for _, want := range []string{check, weekly, asks} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("init does not print %q", want)
		}
	}
	goldenShown(t, "init-address", scrub(transcript(args, got), dir))

	packaged := newFolder(t)
	put(t, packaged, project)
	put(t, packaged, map[string]string{"package.json": "{}\n"})
	got = run(t, packaged, env, args...)
	if got.code != 6 || !strings.Contains(got.stdout, check) || strings.Contains(got.stdout, "gragas-upgrade") {
		t.Errorf("with a package.json: exit %d, want 6, the first file and no weekly one\n%s%s", got.code, got.stdout, got.stderr)
	}
}
