package internal

import (
	"path"
	"slices"
	"testing"
)

// presetsIndexes are the paths of files that list presets by hand: an
// index.json in a folder named presets, at any depth. The presets are what
// the book generates, regenerated and compared by check; a list kept beside
// them by hand is a second copy that drifts (supply.provenance.4, M3-17).
func presetsIndexes(tracked []string) []string {
	var out []string
	for _, rel := range tracked {
		if path.Base(rel) == "index.json" && path.Base(path.Dir(rel)) == "presets" {
			out = append(out, rel)
		}
	}
	return out
}

// TestNoPresetsIndexIsKeptByHand: no tracked file of the tree is a
// presets/index.json, at the top or below. Risk: a hand-kept list of the
// presets that the gate's regenerate-and-diff never reads.
func TestNoPresetsIndexIsKeptByHand(t *testing.T) {
	t.Parallel()
	if got := presetsIndexes(trackedIn(t, root)); len(got) != 0 {
		t.Errorf("%v list presets by hand; the presets are generated, remove the list", got)
	}
}

// TestPresetsIndexesFindsAPlantAtAnyDepth (gates.plants.1): the plants are
// found, at the top and deep; the clean controls, an index.json elsewhere
// and a presets file of another name, are not.
func TestPresetsIndexesFindsAPlantAtAnyDepth(t *testing.T) {
	t.Parallel()
	plants := []string{"presets/index.json", "book/presets/index.json", "a/b/presets/index.json"}
	controls := []string{"index.json", "docs/index.json", "presets/lint-a/index.json", "presets/index.yaml", "mypresets/index.json"}
	if got := presetsIndexes(append(slices.Clone(plants), controls...)); !slices.Equal(got, plants) {
		t.Errorf("presetsIndexes = %v, want %v", got, plants)
	}
}
