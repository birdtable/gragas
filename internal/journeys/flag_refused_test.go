package journeys

import (
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestTheRefusedFlagGoldens: what check says of a run point it does not know,
// and init of places with nothing else to set up, in a folder that holds no
// project. Neither writes anything.
//
// Risk: one of the two flags changes or goes and no golden shows it.
func TestTheRefusedFlagGoldens(t *testing.T) {
	t.Parallel()
	for name, line := range map[string][]string{
		"check-run-point-refused-80": {"check", "--run-point", "never"},
		"init-places-refused-80":     {"init", "--places", "the old code"},
	} {
		env := ruleEnv(t)
		env["COLUMNS"] = "80"
		r := run(t, t.TempDir(), env, line...)
		if r.code == 0 {
			t.Errorf("%v was not refused\n%s%s", line, r.stdout, r.stderr)
		}
		uitest.Golden(t, name, transcript(line, r))
	}
}
