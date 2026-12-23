package coreapi_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestTheLandTaskRunsNothingNoTierNames: a cmd or a dep of the land task that is none of the calls is a finding that
// names it, at its own line, since the land job then proves something no tier holds.
// Planted failure: a slow check added to the landing alone, which no push and no full run would show red.
func TestTheLandTaskRunsNothingNoTierNames(t *testing.T) {
	t.Parallel()
	const calls = "  landing:\n    cmds:\n      - task: pre-push\n      - task: full\n"
	head, tail, ok := strings.Cut(poolHead, calls)
	if !ok {
		t.Fatal("the pool fixture has no landing task to plant in")
	}
	const both = "    cmds:\n      - task: pre-push\n      - task: full\n"
	const put = ", which no tier names: put it in a tier"
	for name, c := range map[string]struct {
		landing string
		// want is each finding: the text of the line it is at, then what it says.
		want [][2]string
	}{
		"a script after the calls": {both + "      - ./scripts/slow-check.sh\n", [][2]string{{"slow-check", "(task land landing ./scripts/slow-check.sh): the landing runs ./scripts/slow-check.sh" + put}}},
		"a script before them":     {"    cmds:\n      - ./scripts/slow-check.sh\n      - task: pre-push\n      - task: full\n", [][2]string{{"slow-check", "the landing runs ./scripts/slow-check.sh" + put}}},
		"a dep":                    {"    deps: [extra]\n" + both, [][2]string{{"deps: [extra]", "(task land landing extra): the landing runs extra" + put}}},
		"a dep as a mapping":       {"    deps:\n      - task: extra\n        silent: true\n" + both, [][2]string{{"task: extra", "the landing runs extra" + put}}},
		"a cmd with a timeout":     {both + "      - cmd: make slow\n        timeout: 5m\n", [][2]string{{"make slow", "the landing runs make slow" + put}}},
		"a call of another task":   {both + "      - task: extra\n", [][2]string{{"task: extra", "the landing runs extra" + put}}},
		"a deferred cmd":           {both + "      - defer: make slow\n", [][2]string{{"make slow", "the landing runs make slow" + put}}},
		"a deferred call":          {both + "      - defer: {task: extra}\n", [][2]string{{"task: extra", "the landing runs extra" + put}}},
		"a call with a defer":      {both + "      - {task: full, defer: ./slow.sh}\n", [][2]string{{"task: full, defer", "the landing runs ./slow.sh" + put}}},
		"a call with a cmd":        {both + "      - {task: full, cmd: make slow}\n", [][2]string{{"task: full, cmd", "the landing runs make slow" + put}}},
		"a call that defers one":   {both + "      - {task: full, defer: {task: extra}}\n", [][2]string{{"task: full, defer", "the landing runs extra" + put}}},
		"a call by a template":     {both + "      - {for: [extra], task: '{{.ITEM}}'}\n", [][2]string{{"ITEM", "the landing runs {{.ITEM}}" + put}}},
		"a tier it does not call":  {both + "      - task: release\n", [][2]string{{"task: release", "the landing runs release, a tier the land job does not call"}}},
		"an entry of no kind":      {both + "      - silent: true\n", [][2]string{{"silent: true", "the landing runs an entry with no cmd and no task" + put}}},
		"two of them": {"    deps: [extra]\n" + both + "      - make slow\n", [][2]string{
			{"deps: [extra]", "the landing runs extra" + put}, {"make slow", "the landing runs make slow" + put},
		}},
		"the calls alone":           {both, nil},
		"a tier it calls, as a dep": {"    deps: [pre-push]\n" + both, nil},
	} {
		file := head + "  landing:\n" + c.landing + tail
		got := tiersOfFiles(t, map[string]string{"Taskfile.yml": file})
		if len(got) != len(c.want) {
			t.Errorf("%s: %d findings, want %d:\n%s", name, len(got), len(c.want), strings.Join(got, "\n"))
		}
		for _, w := range c.want {
			at := "Taskfile.yml:" + lineIn(file, w[0]) + ": gates.command.1 "
			if !slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, at) && strings.Contains(l, w[1]) }) {
				t.Errorf("%s: no finding at %q that says %q in:\n%s", name, at, w[1], strings.Join(got, "\n"))
			}
		}
	}
}

// lineIn is the number of the last line of file that holds text.
func lineIn(file, text string) string {
	return strconv.Itoa(1 + strings.Count(file[:strings.LastIndex(file, text)], "\n"))
}
