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
	if callLimit != "" {
		t.Errorf("this test binary was stamped with a call limit of %q; want none, so world's host is the product's", callLimit)
	}
}

// stampsACallLimit is whether text names main's callLimit to the linker.
func stampsACallLimit(text string) bool { return strings.Contains(text, "main.callLimit") }

// TestNoReleaseBuildStampsACallLimit: no file that builds gragas for a person,
// the release config, the Taskfile or a workflow, stamps main's callLimit,
// so every binary but the one gragas-dev preset-plugins builds for a test
// holds a call to the product's TimeLimit. Risk: a release built with a test's
// longer limit, so a plugin that never ends holds a person's run for it. The
// in-test control is a planted ldflags line, which the same check must see.
func TestNoReleaseBuildStampsACallLimit(t *testing.T) {
	t.Parallel()
	if !stampsACallLimit(`-ldflags="-X main.version=v1.0.0 -X main.callLimit=1h"`) {
		t.Fatal("the planted ldflags line that stamps a call limit was not seen; the check is blind")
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
		if stampsACallLimit(string(b)) {
			t.Errorf("%s stamps main.callLimit; only gragas-dev preset-plugins may, for a test", f)
		}
	}
}
