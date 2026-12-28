package coreapi_test

import (
	"strings"
	"testing"
)

// TestAPluginToolWithNoConfigIsOneFinding: a tool read through its plugin that
// has no config gives one finding, which names the rules, the names looked for
// and the folder. Risk: a new project gets a row a rule for one missing file.
// Planted: the fold left out of the plugin path.
func TestAPluginToolWithNoConfigIsOneFinding(t *testing.T) {
	t.Parallel()
	exec := strings.NewReplacer("go.errors.1", "go.errors.2", "no-eval", "no-exec", "eval(", "exec(").Replace(evalRule)
	got := astGrepCheckOf(t, goRules(evalRule, exec), map[string]string{"rules/a.yml": asSet})
	findings, _ := astGrepSays(got)
	want := "sgconfig.yml: go.errors.1 (ast-grep): there is no sgconfig.yml: check looks for sgconfig.yml or sgconfig.yaml" +
		" at the root of the repository, so 2 rules are not held: go.errors.1 (no-eval), go.errors.2 (no-exec)"
	if len(findings) != 1 || findings[0] != want {
		t.Errorf("findings = %q", findings)
	}
}
