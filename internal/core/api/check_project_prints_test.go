package coreapi_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCompareIsHandedWhatTheToolPrints: a plugin that needs built-results is
// handed what its plan printed of the project's own files and of the built
// ones; one that does not need it is handed neither.
func TestCompareIsHandedWhatTheToolPrints(t *testing.T) {
	t.Parallel()
	for name, needs := range map[string]bool{"needs built-results": true, "needs nothing (a control)": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var asked []plugin.CompareRequest
			with := readsProjectFile("*.cfg", "never written", map[string]string{"a.cfg": "x"})
			_, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := with(w, root)
				if needs {
					p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureBuiltResults)
				}
				p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
					asked = append(asked, in)
					return plugin.CompareResponse{}, nil
				}
				return p
			}}.check(t)
			if err != nil || len(asked) != 1 {
				t.Fatalf("compare was asked %d times, the check ends %v; want once", len(asked), err)
			}
			got := asked[0]
			if (len(got.Results) > 0) != needs || (len(got.BuiltResults) > 0) != needs || !needs && got.BuiltResults != nil {
				t.Errorf("compare was handed %d results and %d built results", len(got.Results), len(got.BuiltResults))
			}
		})
	}
}
