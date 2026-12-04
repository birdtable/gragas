package journeys

import (
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestTheStatusGoldens: status in a project that pins a folder of its
// repository, as a pipe at 80, 60 and 40 columns, each against its golden,
// written only with -update by a person who reads the diff (cli.look.8).
// Risk: an answer that changes shape unseen, with no golden to show it.
func TestTheStatusGoldens(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepo(t, "gate")
	for _, cols := range []string{"80", "60", "40"} {
		t.Run("status-"+cols, func(t *testing.T) {
			e := map[string]string{"COLUMNS": cols}
			for k, v := range env {
				e[k] = v
			}
			r := run(t, dir, e, "status")
			got := "$ gragas status\n--- stdout\n" + r.stdout + "--- stderr\n" + r.stderr
			uitest.Golden(t, "status-"+cols, strings.ReplaceAll(got, dir, "<project>"))
		})
	}
}
