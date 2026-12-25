package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestAHarnessTakenInAndOutSaysCIsLine: the plan of init --agents that adds the
// harness's row to the lock says the line CI approves the plugins with, and the
// plan of init --no-agents that takes the row out again says that the line goes.
// Where a names list hides the harness no digest over it is said, and where the
// release ships the harness its row stays, and neither plan says a line.
//
// Risk: a job that is refused after a harness came or went, and nothing said so.
// Planted: the section left out of each of the two plans; the list not asked.
func TestAHarnessTakenInAndOutSaysCIsLine(t *testing.T) {
	t.Parallel()
	const title, line = "the plugins on CI", "gragas plugin approve --from-lock --digest sha256:"
	j := withHarness(t, nil)
	lock := j.file(agentLockPath)
	before, rest, opened := strings.Cut(lock, `"plugins":[`)
	row, _, closed := strings.Cut(rest, `]`)
	if !opened || !closed || row == "" {
		t.Fatalf("the lock holds no row: %s", lock)
	}
	relock(t, j, before+`"plugins":[`+row, before+`"plugins":[`)
	if got := inOneLine(runs(t, j, exit.Declined, "init", "--agents", "helper")); !strings.Contains(got, title) || !strings.Contains(got, line) {
		t.Errorf("the plan that takes it in does not say CI's line:\n%s", got)
	}
	if code, got := saidFrom(j, "helper", []string{"init", "--agents", "helper"}); code != exit.Declined || !strings.Contains(got, title) || strings.Contains(inOneLine(got), line) {
		t.Errorf("exit %d under a list that hides it, want %d and no digest:\n%s", code, exit.Declined, got)
	}
	j.p.Config.NamesFile = ""
	runs(t, j, exit.Done, "init", "--agents", "helper", "--apply")
	if got := inOneLine(runs(t, j, exit.Declined, "init", "--no-agents", "helper")); !strings.Contains(got, title) || !strings.Contains(got, "out of your CI") {
		t.Errorf("the plan that takes it out does not say that CI's line goes:\n%s", got)
	}

	shipped := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	in := runs(t, shipped, exit.Declined, "init", "--agents", "helper")
	runs(t, shipped, exit.Done, "init", "--agents", "helper", "--apply")
	out := runs(t, shipped, exit.Declined, "init", "--no-agents", "helper")
	if strings.Contains(in, title) || strings.Contains(out, title) {
		t.Errorf("a row that stays has a line for CI:\n%s\n%s", in, out)
	}
}
