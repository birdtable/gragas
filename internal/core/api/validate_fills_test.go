package coreapi_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestValidateRefusesAFillTheLinkRefuses: a binding the link cannot fill is a
// finding of validate in the link's words, not only of a release. Planted
// failure: a validate that fills no binding, which finds nothing.
func TestValidateRefusesAFillTheLinkRefuses(t *testing.T) {
	t.Parallel()
	files := handBookWith(func(b *model.Book) {
		entry := &b.Rules[4].Bindings[0]
		entry.Options, entry.Fills = map[string]any{"deny": []any{nil}}, map[string]any{"/deny/0": "nowhere"}
	}, "lint-a", "lint-h")
	w, root := listWorld(t, files)
	want := "go.errors.5 entry: fills /deny/0 names the place nowhere, which the rulebook has not"
	if got := validated(t, w, root); !slices.Equal(got, []string{want}) {
		t.Errorf("findings %q; want %q", got, want)
	}
}
