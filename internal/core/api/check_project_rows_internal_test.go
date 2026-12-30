package coreapi

import (
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestARowOfOneFolderLeavesTheCIStepAsked: only a row of the whole project
// clears a rule a tool holds, and the rule it clears is taken down.
//
// Risk: check is green where no CI step runs the tool outside one folder.
func TestARowOfOneFolderLeavesTheCIStepAsked(t *testing.T) {
	t.Parallel()
	const flow, today = ".github/workflows/ci.yml", "2026-12-24"
	line := "lint run"
	for name, h := range map[string]struct {
		row     string
		cleared bool
	}{
		"a row of a folder":   {row: `{"rule":"a.b.1","path":"tools","expires":"2099-01-01"}`},
		"a row with a list":   {row: `{"rule":"a.b.1","path":["tools"],"expires":"2099-01-01"}`},
		"a row with no path":  {row: `{"rule":"a.b.1","expires":"2099-01-01"}`, cleared: true},
		"a row of everything": {row: `{"rule":"a.b.1","path":".","expires":"2099-01-01"}`, cleared: true},
	} {
		repo := fstest.MapFS{
			flow:                   {Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo\n")},
			project.ExemptionsFile: {Data: []byte(`{"exemptions":[` + h.row + `]}`)},
		}
		stood := map[model.RuleID]string{}
		c := ciTools{
			book:      model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
			inPlay:    []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
			manifests: map[string]plugin.Tool{"lint": {Wiring: &plugin.Wiring{RunLine: &line}}},
			stood:     stood,
			waived:    rowOf(wholeClears(repo, today)),
			today:     today,
		}
		in := wiredProject{repo: repo, ask: ProjectAsk{
			Readers: Readers{Words: ShippedWords()},
			Tiers:   TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow}}}},
		}}
		got := c.gatheredCheck(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{})
		_, taken := stood["a.b.1"]
		if taken != h.cleared || (len(got.Findings) == 0) != h.cleared {
			t.Errorf("%s: taken %v, findings %+v", name, taken, got.Findings)
		}
	}
}

// TestARowWhosePathIsNoTextClearsNothing: no lookup of the rows takes it.
func TestARowWhosePathIsNoTextClearsNothing(t *testing.T) {
	t.Parallel()
	for name, path := range map[string]string{"a list": `["tools"]`, "a number": "1", "a null": "null"} {
		repo := fstest.MapFS{project.ExemptionsFile: {Data: []byte(`{"exemptions":[{"rule":"a.b.1","path":` + path + `,"expires":"2099-01-01"}]}`)}}
		if _, ok := liveRowsAt(repo, "2026-12-24")("a.b.1", "tools"); ok {
			t.Errorf("%s: the row clears", name)
		}
	}
}
