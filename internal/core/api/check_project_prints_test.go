package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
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

// TestAComparePrintsNoMoreThanItsCap: compare is handed 48 prints of a side,
// and one more fails the tool's comparison. One read prints 48 at most, so the
// project's own side is the configs of two packages, a read each.
//
// boundary: maxPrints
func TestAComparePrintsNoMoreThanItsCap(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ second, asked int }{"at the cap": {24, 1}, "one over": {25, 0}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var asked []plugin.CompareRequest
			manifest := jsonLine("format: 1\nparts: [go]\n")
			files := map[string]string{
				"a.cfg":                     "x",
				"lib/.gragas/manifest.json": manifest, "lib/standin.yml": "d on\n",
				"sub/.gragas/manifest.json": manifest, "sub/standin.yml": "e on\n",
			}
			with := readsProjectFile("*.cfg", "never written", files)
			// a plugin that merges nothing takes the packages' configs as the
			// project's own lines
			built := append(ownConfig(), `, "own": "project.json"`, "", `"provides": ["entries", "build"]`, `"provides": ["entries", "build", "compare"]`)
			got, _, err := placedProject{manifest: built, files: files,
				wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) { a.Files.Manifest = ".gragas/manifest.json" },
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					p := with(w, root)
					p.Facts.Build.Own = nil
					p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureBuiltResults)
					plan := p.OnPlan
					p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
						out, err := plan(plugin.PlanRequest{}) // one read of the glob
						prints := 24
						if len(in.Config) > 0 && *in.Config[0].Data.Text == "e on\n" {
							prints = c.second
						}
						left := prints - len(in.Have)
						// a round takes 16 steps at most
						return plugin.PlanResponse{Steps: slices.Repeat(out.Steps, min(left, 16)), Final: left <= 16}, err
					}
					p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
						asked = append(asked, in)
						return plugin.CompareResponse{}, nil
					}
					return p
				}}.check(t)
			if err != nil || len(asked) != c.asked {
				t.Fatalf("compare was asked %d times, want %d; the check ends %v: %v", len(asked), c.asked, err, got.NotChecked)
			}
			if c.asked == 1 && len(asked[0].Results) != 48 {
				t.Errorf("compare was handed %d prints of the own files", len(asked[0].Results))
			}
			if said := fmt.Sprint(got.NotChecked); strings.Contains(said, "printed more than 48 results") != (c.asked == 0) {
				t.Errorf("the check says %s", said)
			}
		})
	}
}
