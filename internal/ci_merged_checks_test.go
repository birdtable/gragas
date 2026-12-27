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
// of its checks as a dep (where a red one does not stop the others), a dep that does not run its check or say its name
// when red, or a task that the caller does not call.
func mergedCheckProblems(section func(string) string, caller string) []string {
	var out []string
	for name, checks := range mergedChecks() {
		_, deps, ok := strings.Cut(section(name), "\n    deps:\n")
		lines := strings.Split(deps, "\n")
		for _, c := range checks {
			if !ok || !slices.Contains(lines, "      - task: named-"+c) {
				out = append(out, name+" does not run "+c+" as a dep")
				continue
			}
			wrapper := section("named-" + c)
			if !strings.Contains(wrapper, "      - task: "+c+"\n") {
				out = append(out, "named-"+c+" does not run "+c)
			}
			if !strings.Contains(wrapper, `- defer: '{{if .EXIT_CODE}}echo "`+c+` is red" >&2{{end}}'`) {
				out = append(out, "named-"+c+" does not say "+c+" is red")
			}
		}
		if !strings.Contains(caller, `"task": "`+name+`"`) {
			out = append(out, "test.yml does not call "+name)
		}
	}
	const forward = `CALL_LIMIT: "{{.CALL_LIMIT}}"`
	if !strings.Contains(section("named-generated-files"), forward) {
		out = append(out, "named-generated-files does not pass CALL_LIMIT on to generated-files")
	}
	slices.Sort(out)
	return out
}

// TestEveryShortCheckRunsInOneOfTheMergedTasks: the short checks share three jobs of the caller, and none is dropped.
// Risk: a check that runs nowhere while the pull request's verdict stays green. Plants: a dep taken out, a name line taken
// out, a call taken out.
func TestEveryShortCheckRunsInOneOfTheMergedTasks(t *testing.T) {
	t.Parallel()
	section := func(name string) string { return taskSection(t, name) }
	caller := read(t, ".github/workflows/test.yml")
	for _, p := range mergedCheckProblems(section, caller) {
		t.Error(p)
	}
	for name, checks := range mergedChecks() {
		for _, c := range checks {
			for what, line := range map[string]string{
				"the dep":       "      - task: named-" + c + "\n",
				"the check":     "      - task: " + c + "\n",
				"the name line": "echo \"" + c + " is red\"",
			} {
				planted := func(n string) string { return strings.Replace(section(n), line, "", 1) }
				if len(mergedCheckProblems(planted, caller)) == 0 {
					t.Errorf("with %s of %s taken out of %s, nothing is red", what, c, name)
				}
			}
		}
		unforwarded := func(n string) string { return strings.Replace(section(n), `CALL_LIMIT: "{{.CALL_LIMIT}}"`, "", 1) }
		if len(mergedCheckProblems(unforwarded, caller)) == 0 {
			t.Error("with the call limit no longer passed on, nothing is red")
		}
		if len(mergedCheckProblems(section, strings.Replace(caller, `"task": "`+name+`"`, "", 1))) == 0 {
			t.Errorf("with the call of %s taken out, nothing is red", name)
		}
	}
}
