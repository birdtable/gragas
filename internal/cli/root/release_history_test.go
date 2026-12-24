package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/port"
)

// TestAReleaseOpensGitOnlyForARowThatNamesTests: the program's own world has no
// history, so release opens one where a row of checkers.jsonl names tests, and
// none where no row does: that release is refused for the tests, with no git
// call. Planted: PlanRelease given the world's history; git opened always.
func TestAReleaseOpensGitOnlyForARowThatNamesTests(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		cut   string
		ends  int
		opens []string
	}{
		"a row with tests":    {"", exit.Done, []string{"release"}},
		"a row without tests": {`,"tests":"a.test.mjs"`, exit.Refused, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			row := strings.Replace(checkerRow(t, "wrapcheck-plugin"), c.cut, "", 1)
			r := releasingOver(t, "/out/a", map[string]string{"checkers.jsonl": row}, "release", "--releases", "/out/a", "--apply")
			held := r.p.World.History
			r.p.World.History = NoHistory{}
			var opens []string
			r.p.History = func(run string) (port.History, error) {
				opens = append(opens, run)
				return held, nil
			}
			if code := r.run(); code != c.ends || !slices.Equal(opens, c.opens) {
				t.Errorf("exit %d, git opened for %q; want %d and %q\n%s", code, opens, c.ends, c.opens, r.told())
			}
		})
	}
}
