package plugins_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// A step that places a file where a fixture stands, above it or below it, would
// be answered with the pair's own file, a tool's config among them.
func TestAProofReadRefusesAStepThatPlacesAFixturesPath(t *testing.T) {
	t.Parallel()
	for _, p := range []struct {
		place string
		over  bool
	}{
		{"a.src", true}, {"A.SRC", true}, {"a.src/x", true}, {"b.src", false},
	} {
		h := open(t, &porttest.StandinPlugin{
			OnPlan: func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
				return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Run: &plugin.Run{Program: "tool-0-0", Argv: []string{}, Place: []plugin.File{{Path: p.place}}}}}}, nil
			},
			OnFindings: func(plugin.FindingsRequest) (plugin.FindingsResponse, error) {
				return plugin.FindingsResponse{Ran: true}, nil
			},
		})
		tr := &trace{}
		_, _, err := plugins.FindingsRun(t.Context(), h, &runner{tr: tr, script: []answer{{bad: -1}}}, seed())
		if _, refused := errors.AsType[*plugin.PlacedFixtureError](err); refused != p.over {
			t.Errorf("%s: %v, want refused %t", p.place, err, p.over)
		}
		if p.over && slices.Contains(tr.events, "run 0.0") {
			t.Errorf("%s: the step ran", p.place)
		}
	}
}
