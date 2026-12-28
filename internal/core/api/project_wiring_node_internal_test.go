package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheCINodeStepIsSaidForAToolThatRunsAsNode. Risk: a hosted run of a
// project with a node tool starts no node, and nothing told how.
func TestTheCINodeStepIsSaidForAToolThatRunsAsNode(t *testing.T) {
	t.Parallel()
	ask := ProjectWiringAsk{Line: plainWords, Tools: []string{"eslint", "golangci-lint"}, Released: map[string]modelplugin.Tool{
		"eslint":        {Programs: []modelplugin.Program{{Script: &modelplugin.ProgramScript{Interpreter: "node"}}}},
		"golangci-lint": {Programs: []modelplugin.Program{{Found: &modelplugin.ProgramFound{}}}},
	}}
	var got []string
	step, _ := nodeLines(ask, holding())
	for _, l := range step {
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
	ciLines := func(files wired) (texts, where []string) {
		lines, err := ownLines(ask, files, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lines {
			if l.Kind == model.WiringCI {
				texts, where = append(texts, l.Text), append(where, l.Where)
			}
		}
		return texts, where
	}
	workflow := holding(".github/workflows/ci.yml")
	if texts, _ := ciLines(workflow); !slices.Equal(texts, append(slices.Clone(want), "gragas check --ci")) {
		t.Errorf("init's CI lines are %q, want the step straight before check", texts)
	}
	if _, where := ciLines(workflow); !strings.Contains(where[len(where)-1], "GRAGAS_BASE_REF: origin/") {
		t.Errorf("check's CI line is placed with %q, want the base to compare with", where)
	}
	texts, where := ciLines(holding(".gitlab-ci.yml"))
	if !slices.Equal(texts, []string{"gragas check --ci"}) || !strings.Contains(where[0], nodeReason) {
		t.Errorf("another CI gets %q, %q, want check's line alone with the reason", texts, where)
	}
	if said := strings.Join(append(texts, where...), " "); !strings.Contains(said, "GRAGAS_BASE_REF") || !strings.Contains(said, "origin/main") || strings.Contains(said, "${{") {
		t.Errorf("GitLab CI is told %q, want its own words for the base", said)
	}
	// check asks ownLines for its lines, and names no tool: no line of the step
	asked, err := ownLines(ProjectWiringAsk{Line: plainWords}, holding(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range asked {
		if slices.Contains(want, l.Text) {
			t.Errorf("check asks for %q", l.Text)
		}
	}
	ask.Tools = []string{"golangci-lint"}
	if none, said := nodeLines(ask, holding()); len(none) != 0 || said != "" {
		t.Errorf("a project with no node tool gets %+v", none)
	}
}
