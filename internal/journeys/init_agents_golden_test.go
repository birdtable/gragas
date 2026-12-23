package journeys

import (
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestInitAgentsGoldens: in a pinned project, what a person reads from the
// opt-in and the opt-out of a harness the project has no plugin of. Neither
// run adds or approves a plugin. Risk: a flag of the files for agents whose
// ending moves unseen.
func TestInitAgentsGoldens(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"init-agents-unknown":    {"--agents", "nosuch"},
		"init-no-agents-unknown": {"--no-agents", "nosuch", "--apply", "--confirm", "nosuch"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, env := builtProject(t)
			env["COLUMNS"] = "80"
			r := run(t, dir, env, append([]string{"init"}, args...)...)
			t.Logf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
			uitest.Golden(t, name+"-80", runMasked(transcript(append([]string{"init"}, args...), r)))
		})
	}
}
