package internal

import (
	"slices"
	"strings"
	"testing"
)

// mergedChecks is each extra check of the caller that runs more than one short check, and the checks it runs.
func mergedChecks() map[string][]string {
	return map[string][]string{
		"ci-lists":              {"os-code", "gate-lists"},
		"ci-generated":          {"generated-files", "gate-registry", "wide-packages"},
		"ci-secrets-self-check": {"secrets", "self-check"},
	}
}

// mergedCheckProblems is what is wrong with the merged tasks of a Taskfile and test.yml: a task that no longer runs one
// of its checks as a dep (where a red one does not stop the others), or that the caller does not call.
func mergedCheckProblems(section func(string) string, caller string) []string {
	var out []string
	for name, checks := range mergedChecks() {
		_, deps, ok := strings.Cut(section(name), "\n    deps:\n")
		lines := strings.Split(deps, "\n")
		for _, c := range checks {
			if !ok || !slices.Contains(lines, "      - task: "+c) {
				out = append(out, name+" does not run "+c+" as a dep")
			}
		}
		if !strings.Contains(caller, `"task": "`+name+`"`) {
			out = append(out, "test.yml does not call "+name)
		}
	}
	slices.Sort(out)
	return out
}

// TestEveryShortCheckRunsInOneOfTheMergedTasks: the short checks share three jobs of the caller, and none is dropped.
// Risk: a check that runs nowhere while the pull request's verdict stays green. Plants: a dep taken out, a call taken out.
func TestEveryShortCheckRunsInOneOfTheMergedTasks(t *testing.T) {
	t.Parallel()
	section := func(name string) string { return taskSection(t, name) }
	caller := read(t, ".github/workflows/test.yml")
	for _, p := range mergedCheckProblems(section, caller) {
		t.Error(p)
	}
	for name, checks := range mergedChecks() {
		for _, c := range checks {
			planted := func(n string) string { return strings.Replace(section(n), "      - task: "+c+"\n", "", 1) }
			if len(mergedCheckProblems(planted, caller)) == 0 {
				t.Errorf("with %s taken out of %s, nothing is red", c, name)
			}
		}
		if len(mergedCheckProblems(section, strings.Replace(caller, `"task": "`+name+`"`, "", 1))) == 0 {
			t.Errorf("with the call of %s taken out, nothing is red", name)
		}
	}
}
