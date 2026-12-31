package coreapi_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAProjectsLevelsReachItsBuild: check builds with the pin's lines of level
// as levels, compares the entries as they decide them, lists the line, and
// lists a rule the plugin can't put at report.
// Planted failure: the build is handed no levels, compare the entry as the
// release has it, or check says nothing of the line or the rule.
func TestAProjectsLevelsReachItsBuild(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		line  string
		rows  []plugin.RuleLevel
		named int             // the entries compare is handed
		at    plugin.Severity // of each of them
	}{
		"report": {`{"for":"rule:go.errors.1","is":"report"}`,
			[]plugin.RuleLevel{{Rule: "go.errors.1", Level: plugin.LevelWordReport, Folders: []string{}}}, 0, ""},
		"warn": {`{"for":"rule:go.errors.1","is":"warn"}`,
			[]plugin.RuleLevel{{Rule: "go.errors.1", Level: plugin.LevelWordWarn, Folders: []string{}}}, 1, plugin.SeverityWarning},
		"past its day": {`{"for":"all","is":"report","until":"2026-01-01"}`, []plugin.RuleLevel{}, 1, plugin.SeverityError},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var built []plugin.BuildRequest
			var compared []plugin.CompareRequest
			p := placedProject{
				own: "d on\n", have: "d on\n", levels: c.line, tags: `,"kind:cli","kind:service"`, bundle: oneStandinRule(t),
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := reads(w, root)
					p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
						return plugin.EntriesResponse{Entries: entriesIn(presetKeys)}, nil
					}
					p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
						built = append(built, in)
						out := builtConf("d on\n")
						if len(in.Level) > 0 && in.Level[0].Level == plugin.LevelWordReport {
							out.NotDone = []plugin.NotDone{{Rule: "go.errors.1", What: "level-report", Folders: []string{""}, Why: "it turns nothing off"}}
						}
						return out, nil
					}
					p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
						compared = append(compared, in)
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
			if len(built) == 0 || len(compared) == 0 {
				t.Fatalf("built %d times and compared %d times: %q %+v", len(built), len(compared), placedSaid(got), got.NotChecked)
			}
			if !slices.ContainsFunc(got.Exempt, func(s string) bool { return strings.HasPrefix(s, "level of ") }) {
				t.Errorf("check does not list the line: %q", got.Exempt)
			}
			unreported := slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
				return strings.HasPrefix(n.Msg, "go.errors.1 is not checked at report")
			})
			if unreported != (name == "report") {
				t.Errorf("not checked at report: %t: %+v", unreported, got.NotChecked)
			}
			for _, in := range built {
				if !reflect.DeepEqual(in.Level, c.rows) {
					t.Errorf("the build is handed levels %+v, want %+v", in.Level, c.rows)
				}
			}
			for _, in := range compared {
				named := 0
				for _, pkg := range in.Packages {
					for _, e := range pkg.Entries {
						if len(e.Rules) == 0 {
							continue
						}
						named++
						if e.Severity == nil || *e.Severity != c.at {
							t.Errorf("compare is handed %+v, want the severity %q", e, c.at)
						}
					}
				}
				if named != c.named {
					t.Errorf("compare is handed %d entries of the rule, want %d: %+v", named, c.named, in.Packages)
				}
			}
		})
	}
}
