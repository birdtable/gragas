package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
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

// A row of the tsc journey that is not reported as passed is named: a journey
// that was left out passes and reports none. Risk: a step that ends green with
// nothing judged.
func TestUnjudgedNamesEveryRowTheTscJourneyDidNotPass(t *testing.T) {
	t.Parallel()
	held, weaker := tscTest+"/held", tscTest+"/weaker"
	for name, c := range map[string]struct {
		said string
		want []string
	}{
		"left out":    {"--- PASS: " + tscTest + " (0.00s)\n", []string{held, weaker}},
		"one skipped": {"    --- PASS: " + held + " (1.0s)\n    --- SKIP: " + weaker + " (0.0s)\n", []string{weaker}},
		"both passed": {"    --- PASS: " + held + " (1.0s)\n    --- PASS: " + weaker + " (1.0s)\n", nil},
	} {
		if got := unjudged(c.said); !slices.Equal(got, c.want) {
			t.Errorf("%s: unjudged = %q; want %q", name, got, c.want)
		}
	}
}

// The variable the journeys keep from their run is the one plugin-limits sets.
// Risk: a step that names the bundle it fetched, and a journey that never sees
// it and is left out.
func TestTheJourneysKeepTheJourneyPluginVar(t *testing.T) {
	t.Parallel()
	if configtest.JourneyPluginVar != journeyPluginVar {
		t.Errorf("the journeys keep %q, and plugin-limits sets %q", configtest.JourneyPluginVar, journeyPluginVar)
	}
}

// A bundle with no recorded case says so, with no error that was never there.
// Risk: a reason that reads "<nil>".
func TestRecordedSaysABundleHoldsNoCase(t *testing.T) {
	t.Parallel()
	err := recorded(testenv.TempDir(t), "a/1.0.0", testenv.TempDir(t))
	if want := "a/1.0.0: no recorded case"; err == nil || err.Error() != want {
		t.Errorf("recorded = %v; want %q", err, want)
	}
}
