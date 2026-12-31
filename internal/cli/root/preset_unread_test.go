package root

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/exit"
)

// TestAPresetInAProjectUnderAListThatFailsToReadEndsNotReady: preset in a
// project, under --check and under --apply ends not ready on the list, with the
// list's path unsaid and nothing of the answer said.
//
// Risk: a job reads exit 1, as of a run that failed, where the machine is not
// ready. Planted: the error of the read given back as it is.
func TestAPresetInAProjectUnderAListThatFailsToReadEndsNotReady(t *testing.T) {
	t.Parallel()
	for where, made := range map[string]func(*testing.T) *journalProcess{"a placed file": presetPinned, "no placed file": func(t *testing.T) *journalProcess {
		t.Helper()
		j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
		if code := j.run(); code != exit.Done {
			t.Fatalf("init ends %d\n%s", code, j.told())
		}
		return j
	}} {
		for _, args := range [][]string{{"preset"}, {"preset", "--check"}, {"preset", "--apply"}} {
			t.Run(where+" "+strings.Join(args, " "), func(t *testing.T) {
				t.Parallel()
				j := made(t)
				stdout, stderr, shown := len(j.sc.output()), len(j.sc.diag.Said), len(sayOf(j))
				names := filepath.Join(testenv.TempDir(t), "names")
				j.p.World.Owned = namesUnreadable{j.p.World.Owned, names}
				j.p.Config.NamesFile = names
				j.p.Args = args
				code := j.run()
				all := fmt.Sprintf("closing %q\nstdout:\n%s\nstderr:\n%s\nshown:\n%s", j.sc.closing(),
					j.sc.output()[stdout:], strings.Join(j.sc.diag.Said[stderr:], "\n"), sayOf(j)[shown:])
				if code != exit.NotReady || !strings.Contains(all, "the names file could not be read") ||
					strings.Contains(all, names) || strings.Contains(all, presetNamed) {
					t.Errorf("exit %d:\n%s", code, all)
				}
			})
		}
	}
}
