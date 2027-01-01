package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// trialStandinRule is oneStandinRule with the rule on trial.
func trialStandinRule(t *testing.T) func(string) string {
	t.Helper()
	one := oneStandinRule(t)
	return func(book string) string {
		before, after, found := strings.Cut(one(book), `"id": "go.errors.1"`)
		if !found || !strings.Contains(after, `"status": "active"`) {
			t.Fatal("the stand-in bundle holds no active go.errors.1")
		}
		return before + `"id": "go.errors.1"` + strings.Replace(after, `"status": "active"`, `"status": "trial"`, 1)
	}
}

// TestATrialRuleNamedAtErrorReachesTheBuildAndCompare: the entries a build and
// compare are handed lose the trial mark for a line that names the rule, and
// keep it under a line for all.
// Risk: the severity is raised and the mark left, so the file still warns.
func TestATrialRuleNamedAtErrorReachesTheBuildAndCompare(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		line  string
		trial bool
	}{
		"the rule": {`{"for":"rule:go.errors.1","is":"error"}`, false},
		"all":      {`{"for":"all","is":"error"}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var handed [][]plugin.BuildPackage
			p := placedProject{
				own: "d on\n", have: "d on\n", levels: c.line, tags: `,"kind:cli","kind:service"`, bundle: trialStandinRule(t),
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := reads(w, root)
					p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
						return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
					}
					p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
						handed = append(handed, in.Packages)
						return builtConf("d on\n"), nil
					}
					p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
						handed = append(handed, in.Packages)
						return plugin.CompareResponse{}, nil
					}
					return p
				},
				wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) { a.Today = func() string { return "2027-01-01" } },
			}
			got, _, err := p.check(t)
			if err != nil {
				t.Fatal(err)
			}
			named := 0
			for _, packages := range handed {
				for _, pkg := range packages {
					for _, e := range pkg.Entries {
						if len(e.Rules) == 0 {
							continue
						}
						named++
						if e.Trial != c.trial || e.Severity == nil || *e.Severity != plugin.SeverityError {
							t.Errorf("handed %+v, want an error, on trial: %v", e, c.trial)
						}
					}
				}
			}
			if named < 2 {
				t.Errorf("%d entries of the rule handed to build and compare: %+v", named, got.NotChecked)
			}
		})
	}
}
