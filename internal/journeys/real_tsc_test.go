package journeys

import "testing"

// TestRealPluginsTscReadsABaseInAPackageBeside: the journey of
// TestCheckReadsATscBaseInAPackageBeside with the real tsc plugin of
// gragas-plugins: a rule set in the base beside is held, and once the base
// loosens it check says weaker and names the file. A recorded waiver clears it.
// Risk: the plugin that will be released reads a shared config package
// otherwise than the one released before it.
func TestRealPluginsTscReadsABaseInAPackageBeside(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	tscBaseBesideIsRead(t, func(t *testing.T, s builtSource) {
		t.Helper()
		tscRuleBound(t, s)
		realApproved(t, s, plugins, "tsc")
	}, func(t *testing.T, dir string, env map[string]string) {
		t.Helper()
		ends(t, "waive", run(t, dir, env, "waive", "base.errors.1", "--path", ".", "--reason", "the base is moving",
			"--waiver-owner", "team-a", "--expiry", "2099-12-31", "--apply"), 0, "done")
		// the placed files are out of date against the waiver until they are built again
		ends(t, "preset with the waiver", run(t, dir, env, "preset", "--apply"), 0, "done")
		commitAll(t, dir, env)
		ends(t, "check with the waiver", run(t, dir, env, "check"), 0, "done")
	})
}
