package coreapi_test

import (
	"slices"
	"strings"
	"testing"
)

// TestValidateRefusesAFillTheLinkRefuses: a binding the link cannot fill is a
// finding of validate in the link's words, not only of a release. Planted
// failure: a validate that fills no binding, which finds nothing.
func TestValidateRefusesAFillTheLinkRefuses(t *testing.T) {
	t.Parallel()
	files := handBook("lint-a, lint-h")
	at := "language/go/rules/errors.yaml"
	files[at] = strings.Replace(files[at], "value: kept, severity: warning, rung: 1, run_point: commit}",
		"value: kept, severity: warning, rung: 1, run_point: commit, options: {deny: [null]}, fills: {/deny/0: nowhere}}", 1)
	w, root := listWorld(t, files)
	want := "go.errors.5 entry: fills /deny/0 names the place nowhere, which the rulebook has not"
	if got := validated(t, w, root); !slices.Equal(got, []string{want}) {
		t.Errorf("findings %q; want %q", got, want)
	}
}
