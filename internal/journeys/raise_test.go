package journeys

import (
	"maps"
	"testing"
)

// TestRaiseOfARuleThatDoesNotWaitIsRefused: the built binary in a project at a
// release, with nothing of any rule waiting. raise of one of its rules is
// refused, says that nothing waits, and writes nothing, with --apply too. Risk:
// a raise that builds the files again with nothing to take into force.
func TestRaiseOfARuleThatDoesNotWaitIsRefused(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	env["COLUMNS"], env["GRAGAS_NAMES_FILE"] = "80", ""
	old := parentFiles(t)
	source := upgradeRepo(t, env, map[string]map[string]string{"0.9.0": old, "1.0.0": nextRelease(t, old)})
	dir := projectRepo(t, "gate")
	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	fetchRelease(t, dir, source, "0.9.0", env, "std")
	upgradeLock(t, dir, "fixture-parent", "0.9.0", old)
	before := filesBelow(t, dir)

	for _, args := range [][]string{{"raise", "std.errors.1"}, {"raise", "std.errors.1", "--apply"}} {
		ends(t, "raise of a rule that does not wait", run(t, dir, env, args...), 5, "nothing of rule std.errors.1 waits to be raised")
		if now := filesBelow(t, dir); !maps.Equal(now, before) {
			t.Fatalf("%v wrote: %v", args, now)
		}
	}
}
