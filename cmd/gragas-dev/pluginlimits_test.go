package main

import (
	"bytes"
	"slices"
	"testing"
)

// TestPluginLimitsOpensNothingOffGitHubAndNamesTheUnopened: off GitHub Actions the step is left
// out and says so, on another CI it is red, and a module the test does not
// report as passed is named.
func TestPluginLimitsOpensNothingOffGitHubAndNamesTheUnopened(t *testing.T) {
	for _, c := range []struct {
		environ []string
		want    int
	}{{nil, exitDone}, {[]string{"CI=true"}, exitFailed}} {
		var out, talk bytes.Buffer
		if got := runPluginLimits(t.Context(), c.environ, nil, &out, &talk); got != c.want || out.Len() != 0 || talk.Len() == 0 {
			t.Errorf("%q: exit %d, said %q and %q; want exit %d, the reason said and no module opened", c.environ, got, out.String(), talk.String(), c.want)
		}
	}
	said := "    --- PASS: " + shippedTest + "/released/a/1.0.0/plugin.wasm (0.1s)\n    --- SKIP: " + shippedTest + "/released/b/1.0.0/plugin.wasm (0.0s)\n"
	got := unopened(said, []string{"a/1.0.0/plugin.wasm", "b/1.0.0/plugin.wasm"})
	if want := []string{"b/1.0.0/plugin.wasm"}; !slices.Equal(got, want) {
		t.Errorf("unopened = %q; want %q", got, want)
	}
}
