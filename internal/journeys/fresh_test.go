package journeys

import (
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestFreshIsAnsweredByNoApply: init, preset and upgrade given --fresh and
// --apply together, each against its golden, written only with -update by a
// person who reads the diff (cli.look.8). Each is refused as usage and writes
// nothing: only a yes at a terminal replaces a changed placed file.
// Risk: a flag that answers the question --fresh asks.
func TestFreshIsAnsweredByNoApply(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	for _, command := range []string{"init", "preset", "upgrade"} {
		t.Run(command, func(t *testing.T) {
			dir := newFolder(t)
			args := []string{command, "--fresh", "--apply"}
			r := run(t, dir, env, args...)
			ends(t, command+" --fresh --apply", r, 2, "fresh", "apply")
			uitest.Golden(t, command+"-fresh-apply-80", scrub(transcript(args, r), dir))
		})
	}
}
