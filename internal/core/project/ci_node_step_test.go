package project_test

import "testing"

// TestAWorkflowOfInitsNodeStepIsReadAsRun: the step init prints for a node
// tool, before a linter's line, leaves that line read as run.
func TestAWorkflowOfInitsNodeStepIsReadAsRun(t *testing.T) {
	t.Parallel()
	held := workflow("", "",
		`install -d -m 755 "$RUNNER_TEMP/gragas-bin"`,
		`install -m 755 "$(command -v node)" "$RUNNER_TEMP/gragas-bin/node"`,
		`echo "$RUNNER_TEMP/gragas-bin" >> "$GITHUB_PATH"`,
		"gragas check", ciTool)
	for _, line := range []string{"gragas check", ciTool} {
		if got := ciWords(t).ReadCIRun("ci.yml", held, line, "."); !got.Held {
			t.Errorf("%q after init's node step: %+v", line, got)
		}
	}
}
