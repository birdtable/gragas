package coreapi

import (
	"slices"
	"testing"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheCINodeStepIsSaidForAToolThatRunsAsNode. Risk: a hosted run of a
// project with a node tool starts no node, and nothing told how.
func TestTheCINodeStepIsSaidForAToolThatRunsAsNode(t *testing.T) {
	t.Parallel()
	ask := ProjectWiringAsk{Tools: []string{"eslint", "golangci-lint"}, Released: map[string]modelplugin.Tool{
		"eslint":        {Programs: []modelplugin.Program{{Script: &modelplugin.ProgramScript{Interpreter: "node"}}}},
		"golangci-lint": {Programs: []modelplugin.Program{{Found: &modelplugin.ProgramFound{}}}},
	}}
	var got []string
	for _, l := range nodeLines(ask, holding()) {
		got = append(got, l.Text)
	}
	want := []string{
		`install -d -m 755 "$RUNNER_TEMP/gragas-bin"`,
		`install -m 755 "$(command -v node)" "$RUNNER_TEMP/gragas-bin/node"`,
		`echo "$RUNNER_TEMP/gragas-bin" >> "$GITHUB_PATH"`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("the step is %q, want %q", got, want)
	}
	if other := nodeLines(ask, holding(".gitlab-ci.yml")); len(other) != 1 || slices.Contains(want, other[0].Text) {
		t.Errorf("another CI gets %+v, want the reason alone", other)
	}
	ask.Tools = []string{"golangci-lint"}
	if none := nodeLines(ask, holding()); len(none) != 0 {
		t.Errorf("a project with no node tool gets %+v", none)
	}
}
