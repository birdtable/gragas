package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARuleAtReportIsNoFindingOfTheProjectsConfig: a config that does not hold
// a rule the project has at report is no finding. A rule at warn, a line past
// its day, a report in another folder and a folder below that is at error fail
// as before.
// Risk: a project with everything at report that check still ends 1 on, or a
// level that makes check quieter than the pin says.
func TestARuleAtReportIsNoFindingOfTheProjectsConfig(t *testing.T) {
	t.Parallel()
	loosens := true
	line := plugin.CompareLine{Verdict: plugin.VerdictWeaker, Looser: &loosens, File: ownAt, Line: 1, EndLine: 1,
		Rule: "go.errors.9", Folders: []string{}}
	for name, c := range map[string]struct {
		levels string
		kept   bool
	}{
		"no line":             {kept: true},
		"report":              {levels: `{"for":"all","is":"report"}`},
		"report for the rule": {levels: `{"for":"rule:go.errors.9","is":"report"}`},
		"warn":                {levels: `{"for":"all","is":"warn"}`, kept: true},
		"past its day":        {levels: `{"for":"all","is":"report","until":"2026-01-01"}`, kept: true},
		"in another folder":   {levels: `{"for":"all","is":"report","in":["elsewhere"]}`, kept: true},
		"error in a folder below": {levels: `{"for":"all","is":"report"},{"for":"rule:go.errors.9","is":"error","in":["sub"]}`,
			kept: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{own: "b on {\"max\":2}\n", levels: c.levels, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := readsPlaced(w, root)
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: []plugin.CompareLine{line}}, nil
				}
				w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
				return p
			}, manifest: ownConfig(), wrap: func(p *port.Ports, a *coreapi.ProjectAsk) {
				readsScratch(p, a)
				a.Today = func() string { return "2027-01-01" }
			}, bundle: func(book string) string {
				return strings.Replace(boundStandin(t)(book), `"key": "a"`, `"key": "b"`, 1)
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			differs := func(f model.GateFinding) bool { return strings.Contains(f.Msg, "differs from the rulebook's rule") }
			if slices.ContainsFunc(got.Findings, differs) != c.kept {
				t.Errorf("want the finding kept: %v; check says %+v rows %+v", c.kept, got.Findings, got.NotChecked)
			}
		})
	}
}
