package journeys

import "testing"

// TestRealPluginsTscReadsABaseInAPackageBeside: the journey of
// TestCheckReadsATscBaseInAPackageBeside with the real tsc plugin of
// gragas-plugins: a rule set in the base beside is held, and once the base
// loosens it check says weaker and names the file.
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
	})
}
