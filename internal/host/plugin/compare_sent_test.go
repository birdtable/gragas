package plugin

import (
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAComparesPrintsReachAPluginThatNeedsThemAlone: a plugin opened by the
// host is sent the prints of a compare request where its manifest needs
// built-results, and neither otherwise. Planted: Compare sending what it was
// handed.
func TestAComparesPrintsReachAPluginThatNeedsThemAlone(t *testing.T) {
	t.Parallel()
	printed := []plugin.Result{{Kind: plugin.KindRun}}
	for name, needs := range map[string]string{"needs built-results": `["built-results"]`, "needs nothing": `[]`} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			manifest := manifestOf(t, echo().bytes(), `"needs": []`, `"needs": `+needs, `["plan", "entries"]`, `["plan", "entries", "compare"]`)
			r := newRigOf(t, manifest, echo().bytes(), []string{plugin.FeatureBuiltResults})
			p, err := r.open(t)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := p.Compare(t.Context(), plugin.CompareRequest{Results: printed, BuiltResults: printed}); err != nil {
				t.Fatal(err)
			}
			body, ok := r.codec.bodies[len(r.codec.bodies)-1].(canon.Object)
			if !ok {
				t.Fatal("the request has no body")
			}
			results, _ := body["results"].(canon.Array)
			_, built := body["built_results"]
			if want := needs != `[]`; built != want || (len(results) == 1) != want {
				t.Errorf("sent %d results, built_results %v; want them sent: %v", len(results), built, want)
			}
		})
	}
}
