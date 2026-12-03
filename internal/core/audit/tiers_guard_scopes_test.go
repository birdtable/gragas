package audit

import (
	"testing"
	"testing/fstest"
)

// TestTheGuardVarIsHeldAgainstAnIncludesTopVarsAndALoopsName: a declared skip
// holds only while nothing that go-task ranks above the root's vars: can make the guard variable 1. An included
// file's top-level vars: do, and so does a for: whose as: names the variable (the forward {{.NAME}} is then the
// loop's value, not the file's). Each plant is red, with a control that names another variable and is counted.
// Risk: a member skipped at the push or the commit with no finding.
func TestTheGuardVarIsHeldAgainstAnIncludesTopVarsAndALoopsName(t *testing.T) {
	t.Parallel()
	const head = "version: '3'\nincludes:\n  inc: {taskfile: inc.yml}\nvars:\n  QUICK: \"0\"\n  ONES: [\"1\"]\ntasks:\n  lint:\n    status:\n      - '" +
		`[ "{{.CLI_FORCE}}" != true ] && [ "{{.QUICK}}" = 1 ]` + "'\n    cmds: [go vet ./...]\n"
	forLint := func(loop string) string {
		return "  pre-push:\n    cmds:\n      - for: " + loop + "\n        task: lint\n        vars: {QUICK: \"{{.QUICK}}\"}\n"
	}
	for name, c := range map[string]struct {
		tasks, inc string
		counted    bool
	}{
		"control: a plain call":                                {"  pre-push:\n    cmds: [task: lint]\n", "tasks: {}\n", true},
		"control: the include declares another name":           {"  pre-push:\n    cmds: [task: lint]\n", "vars: {OTHER: \"1\"}\ntasks: {}\n", true},
		"the include declares the guard at its top":            {"  pre-push:\n    cmds: [task: lint]\n", "vars: {QUICK: \"1\"}\ntasks: {}\n", false},
		"control: a loop named another variable":               {forLint("{var: ONES, as: OTHER}"), "tasks: {}\n", true},
		"a loop whose as: is the guard, forwarded":             {forLint("{var: ONES, as: QUICK}"), "tasks: {}\n", false},
		"a loop with a matrix axis named like the guard":       {forLint("{matrix: {QUICK: [\"1\"]}}"), "tasks: {}\n", false},
		"a loop under deps: whose as: is the guard, forwarded": {"  pre-push:\n    deps:\n      - for: {var: ONES, as: QUICK}\n        task: lint\n        vars: {QUICK: \"{{.QUICK}}\"}\n", "tasks: {}\n", false},
	} {
		repo := fstest.MapFS{"Taskfile.yml": {Data: []byte(head + c.tasks)}, "inc.yml": {Data: []byte("version: '3'\n" + c.inc)}}
		if found, skips := tierFinds(t, repo, Tier{Name: "pre-push"}); found != c.counted {
			t.Errorf("%s: member counted = %v (skips %v), want %v", name, found, skips, c.counted)
		}
	}
}

// TestTheGuardVarIsHeldAgainstALoopsItemAndKey: go-task sets ITEM, and KEY for a
// map, for every call a for: makes, whatever the call's vars: say, so a guard that reads either is the loop's
// value, which may be 1. Planted failure: ITEM or KEY out of loopNames; the control, the same guard under a call
// with no loop, is counted.
func TestTheGuardVarIsHeldAgainstALoopsItemAndKey(t *testing.T) {
	t.Parallel()
	for _, guard := range []string{"ITEM", "KEY"} {
		head := "version: '3'\nvars:\n  " + guard + ": \"0\"\n  ONES: [\"1\"]\ntasks:\n  lint:\n    status:\n      - '" +
			`[ "{{.CLI_FORCE}}" != true ] && [ "{{.` + guard + `}}" = 1 ]` + "'\n    cmds: [go vet ./...]\n"
		for name, c := range map[string]struct {
			call    string
			counted bool
		}{
			"control: a plain call":   {"      - task: lint\n", true},
			"a loop over a list":      {"      - for: {var: ONES}\n        task: lint\n", false},
			"a loop over a bare list": {"      - for: [\"1\"]\n        task: lint\n", false},
			"a loop with a matrix":    {"      - for: {matrix: {OTHER: [\"1\"]}}\n        task: lint\n", false},
		} {
			repo := fstest.MapFS{"Taskfile.yml": {Data: []byte(head + "  pre-push:\n    cmds:\n" + c.call)}}
			if found, skips := tierFinds(t, repo, Tier{Name: "pre-push"}); found != c.counted {
				t.Errorf("%s, guard %s: member counted = %v (skips %v), want %v", name, guard, found, skips, c.counted)
			}
		}
	}
}
