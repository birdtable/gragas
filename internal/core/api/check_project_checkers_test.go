package coreapi_test

import (
	"encoding/json"
	"errors"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// checkerEntry adds a rule bound to one of the rulebook's own checkers, which waits for no place, to apartWorld's
// release, and has the plugin refuse to build such an entry where it is not told where the checker stands, as the
// plugin of ESLint does.
func checkerEntry() apartAlso {
	return apartAlso{
		preset: "wrap 1\n",
		book: func(book *model.Book) {
			r := book.Rules[0]
			r.ID = "server.c.1"
			r.Status = model.Active
			r.Bindings = []model.Binding{{Tool: "lint-a", Target: "source", Key: "wrap", Value: json.Number("1"), Checker: "wrap-plugin",
				Severity: model.SeverityError, Rung: 1, RunPoint: "commit"}}
			book.Rules = append(book.Rules, r)
		},
		plugin: func(p *porttest.StandinPlugin) {
			p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureEntryChecker)
			builds := p.OnBuild
			p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
				for _, pkg := range in.Packages {
					for _, e := range pkg.Entries {
						switch {
						case e.Key != "wrap" && e.Checker != nil:
							return plugin.BuildResponse{}, errors.New("standin: an entry with no checker is told of one")
						case e.Key == "wrap" && (e.Checker == nil || e.Checker.Folder != "checkers/wrap-plugin" || e.Checker.Package == ""):
							return plugin.BuildResponse{}, errors.New("standin: wrap names no checker")
						}
					}
				}
				return builds(in)
			}
		},
	}
}

// Risk: a project that sets its own number has no comparison of a tool whose release binds a checker of its own.
func TestAProjectsOwnValueIsComparedBesideACheckerOfTheRulebook(t *testing.T) {
	t.Parallel()
	ports, root, ask := apartWorld(t, apartProject{`"part:server"`, "max 7\nwrap 1\n", false, model.Active, false, false, false, nil, false},
		serverTo7, "", checkerEntry())
	assertCompared(t, ports, root, ask)
}

// Risk: the same where two rules state a key two ways, with no value of the project's own.
func TestASideStatedApartIsBuiltBesideACheckerOfTheRulebook(t *testing.T) {
	t.Parallel()
	// a tool that extends a preset has its sides built apart from the rest
	for _, extends := range []bool{false, true} {
		ports, root, ask := apartWorld(t, apartProject{`"part:server"`, "max 5\nwrap 1\n", extends, model.Active, false, false, false, nil, false},
			"", "", checkerEntry())
		assertCompared(t, ports, root, ask)
	}
}

func assertCompared(t *testing.T, ports port.Ports, root model.Root, ask coreapi.ProjectAsk) {
	t.Helper()
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Word() != model.Done {
		t.Errorf("the check ends %q with %+v\n%s", got.Word(), got.Findings, placeRows(got))
	}
}
