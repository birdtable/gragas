package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// TestPluginLimitsOpensNothingOffGitHubAndNamesTheUnopened: off GitHub Actions the step is left
// out and says so, on another CI it is red, and a module both tests do not
// report as passed is named.
func TestPluginLimitsOpensNothingOffGitHubAndNamesTheUnopened(t *testing.T) {
	for _, c := range []struct {
		environ []string
		want    int
		said    string
	}{
		{nil, exitDone, "since it loads released plugins and runs on GitHub Actions alone"},
		{[]string{"CI=true"}, exitFailed, "nothing held the limits to the released plugins"},
	} {
		var out, talk bytes.Buffer
		if got := runPluginLimits(t.Context(), c.environ, nil, &out, &talk); got != c.want || out.Len() != 0 || !strings.Contains(talk.String(), c.said) {
			t.Errorf("%q: exit %d, said %q and %q; want exit %d, the reason said and no module opened", c.environ, got, out.String(), talk.String(), c.want)
		}
	}
	said := "    --- PASS: " + shippedTest + "/released/a/1.0.0/plugin.wasm (0.1s)\n    --- SKIP: " + shippedTest + "/released/b/1.0.0/plugin.wasm (0.0s)\n"
	said += "    --- PASS: " + shippedTest + "/released/c/1.0.0/plugin.wasm (0.1s)\n" +
		"    --- PASS: " + alikeTest + "/a/1.0.0/plugin.wasm (0.1s)\n"
	got := unopened(said, []string{"a/1.0.0/plugin.wasm", "b/1.0.0/plugin.wasm", "c/1.0.0/plugin.wasm"})
	if want := []string{"b/1.0.0/plugin.wasm", "c/1.0.0/plugin.wasm"}; !slices.Equal(got, want) {
		t.Errorf("unopened = %q; want %q", got, want)
	}
}

// A bundle with no recorded case says so, with no error that was never there.
// Risk: a reason that reads "<nil>".
func TestRecordedSaysABundleHoldsNoCase(t *testing.T) {
	t.Parallel()
	err := recorded(t.TempDir(), "a/1.0.0", t.TempDir())
	if want := "a/1.0.0: no recorded case"; err == nil || err.Error() != want {
		t.Errorf("recorded = %v; want %q", err, want)
	}
}
