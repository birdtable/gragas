package coreapi

import (
	"testing"
	"testing/fstest"
)

// TestTheScheduledWorkflowIsForAProjectWithNoPackageManager: init prints the weekly
// workflow whole for a project on GitHub Actions with no package manager, and
// for no other. Risk: a project that takes the rulebook as a package gets a job
// that does not look at that package, or a runner is sent to a folder of one machine.
// Planted failure: any one of the conditions left out.
func TestTheScheduledWorkflowIsForAProjectWithNoPackageManager(t *testing.T) {
	t.Parallel()
	const ci, source = ".github/workflows/x.yml", "https://example.com/book.git"
	below := holding(ci)
	below.above, below.below = fstest.MapFS{}, "sub"
	for name, c := range map[string]struct {
		files   wired
		source  string
		printed bool
	}{
		"no package manager":           {holding(ci), source, true},
		"a Go module":                  {holding(ci, "go.mod"), source, true},
		"an ssh address":               {holding(ci), "ssh://git@example.com/book.git", true},
		"a lock file of npm":           {holding(ci, "package-lock.json"), source, false},
		"two managers' lock files":     {holding(ci, "yarn.lock", "pnpm-lock.yaml"), source, false},
		"a package.json with no lock":  {holding(ci, "package.json"), source, false},
		"no workflow":                  {holding(".gitlab-ci.yml"), source, false},
		"below its repository's root":  {below, source, false},
		"a source on this machine":     {holding(ci), "../book.git", false},
		"no source":                    {holding(ci), "", false},
		"a file of that name is there": {holding(ci, upgradeWorkflowFile), source, false},
	} {
		got := c.files.upgradeWorkflow(ProjectWiringAsk{Source: c.source, Words: ShippedWords()})
		if !c.printed {
			if len(got) != 0 {
				t.Errorf("%s: %+v, want no file", name, got)
			}
			continue
		}
		if len(got) != 1 || got[0].File != ".github/workflows/gragas-upgrade.yml" || got[0].Text != ShippedWords().read.UpgradeWorkflow || got[0].Text == "" {
			t.Errorf("%s: %+v, want the whole workflow", name, got)
		}
	}
	if got := holding(ci).upgradeWorkflow(ProjectWiringAsk{Source: source}); len(got) != 0 {
		t.Errorf("without the words: %+v, want no file", got)
	}
}
