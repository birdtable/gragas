package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCallLimitOfReadsTheStampAndRefusesOneNoOneMeant: an empty stamp, which
// every release build and the Taskfile's leave, is zero, the product's
// TimeLimit; a stamped duration is that duration; and a stamp that is not a
// duration past zero refuses to run. Risk: a binary built with a mistyped
// stamp runs with no limit, or one no one chose. Planted red: the rows of
// zero, a negative and a word, each of which must panic.
func TestCallLimitOfReadsTheStampAndRefusesOneNoOneMeant(t *testing.T) {
	t.Parallel()
	if got := callLimitOf(""); got != 0 {
		t.Errorf("callLimitOf(\"\") = %s; want 0, the product's", got)
	}
	if got := callLimitOf("2m0s"); got != 2*time.Minute {
		t.Errorf("callLimitOf(\"2m0s\") = %s; want 2m0s", got)
	}
	for _, stamp := range []string{"0s", "-1s", "five seconds"} {
		t.Run(stamp, func(t *testing.T) {
			t.Parallel()
			defer func() {
				if recover() == nil {
					t.Errorf("callLimitOf(%q) ran; want it refused", stamp)
				}
			}()
			_ = callLimitOf(stamp)
		})
	}
	if callLimit != "" || callReport != "" {
		t.Errorf("this test binary was stamped with a call limit of %q and a call report of %q; want neither, so world's host is the product's", callLimit, callReport)
	}
}

// hostStamps are main's stamps that change the plugin host: the call limit
// and the call report.
func hostStamps() []string { return []string{"main.callLimit", "main.callReport"} }

// stampsACallLimit is the first of main's host stamps that text names to the
// linker, or "" for none.
func stampsACallLimit(text string) string {
	for _, s := range hostStamps() {
		if strings.Contains(text, s) {
			return s
		}
	}
	return ""
}

// TestNoReleaseBuildStampsACallLimit: no file that builds gragas for a person,
// the release config, the Taskfile or a workflow, stamps main's callLimit or
// callReport, so every binary but the ones gragas-dev builds for a test or a
// CI landing holds a call to the product's TimeLimit and times no call. Risk:
// a release built with a test's longer limit, so a plugin that never ends
// holds a person's run for it; or one that writes each run's slowest call to
// a file. The in-test controls are planted ldflags lines, one per stamp,
// which the same check must see.
func TestNoReleaseBuildStampsACallLimit(t *testing.T) {
	t.Parallel()
	for _, s := range hostStamps() {
		if got := stampsACallLimit(`-ldflags="-X main.version=v1.0.0 -X ` + s + `=1h"`); got != s {
			t.Fatalf("the planted ldflags line that stamps %s was seen as %q; the check is blind", s, got)
		}
	}
	files := []string{"../../.goreleaser.yaml", "../../Taskfile.yml"}
	flows, err := filepath.Glob("../../.github/workflows/*.yml")
	if err != nil || len(flows) == 0 {
		t.Fatalf("the workflows = %v, %v; want at least one", flows, err)
	}
	for _, f := range append(files, flows...) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if s := stampsACallLimit(string(b)); s != "" {
			t.Errorf("%s stamps %s; only gragas-dev may, for a test or a CI landing", f, s)
		}
	}
}
