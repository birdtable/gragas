package wire

import (
	"os"
	"testing"
)

// TestDecodePlanIndependent reads the mark of a round whose steps don't depend
// on each other. The second fixture places one path twice, which running the
// round refuses; the answer itself reads.
func TestDecodePlanIndependent(t *testing.T) {
	t.Parallel()
	for _, f := range []string{"independent", "independent-one-path-twice"} {
		data, err := os.ReadFile("testdata/plan/" + f + ".json")
		if err != nil {
			t.Fatal(err)
		}
		got, err := codec(t).DecodePlan(data, 0, grantsOf())
		if err != nil || got.Independent == nil || !*got.Independent || len(got.Steps) != 2 {
			t.Errorf("%s: %+v, %v", f, got, err)
		}
	}
}
