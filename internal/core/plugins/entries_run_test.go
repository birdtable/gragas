package plugins_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// A compare hands the plugin what its own plan gave for a config, so the read
// answers every step's result in order, a run that failed too.
func TestAReadOfEntriesAnswersEveryStepItRanInOrder(t *testing.T) {
	t.Parallel()
	h := open(t, &porttest.StandinPlugin{
		OnPlan: func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
			step := plugin.Step{Run: &plugin.Run{Program: "tool-0-0", Argv: []string{}}}
			return plugin.PlanResponse{Final: in.Round == 1, Steps: []plugin.Step{step, step}}, nil
		},
		OnEntries: func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			return plugin.EntriesResponse{}, nil
		},
	})
	r := &runner{tr: &trace{}, script: []answer{{bad: -1}, {bad: -1}}}
	_, ran, err := plugins.EntriesRun(t.Context(), h, r, seed())
	if err != nil {
		t.Fatal(err)
	}
	var got [][3]any
	for _, x := range ran {
		got = append(got, [3]any{x.Round, x.Step, x.Kind})
	}
	want := [][3]any{{0, 0, plugin.KindRun}, {0, 1, plugin.KindRun}, {1, 0, plugin.KindRun}, {1, 1, plugin.KindRun}}
	if !slices.Equal(got, want) {
		t.Errorf("ran %v, want %v", got, want)
	}
}
