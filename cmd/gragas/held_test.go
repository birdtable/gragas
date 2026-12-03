package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestTheHeldWordsAreDispatchedAndNoOtherStart: the dispatch takes the held
// child's and the probe's words alone, so every other start reaches the
// command tree, and a held argv of another shape is usage before anything
// is set. Risk: a command of gragas's own read as the held child, or a held
// child started by hand that runs a tool.
func TestTheHeldWordsAreDispatchedAndNoOtherStart(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {}, {"check"}, {"held"}, {"--json", exit.HeldWord}} {
		if code, ok := dispatched(args, &bytes.Buffer{}, &bytes.Buffer{}); ok {
			t.Errorf("dispatched(%q) = %d, true; want it not dispatched", args, code)
		}
	}
	var errb bytes.Buffer
	if code, ok := dispatched([]string{exit.HeldWord, "--", "/bin/true"}, &bytes.Buffer{}, &errb); !ok || code != exit.Usage || !strings.Contains(errb.String(), "usage") {
		t.Errorf("a held argv of another shape: %d, %v, %q; want usage", code, ok, errb.String())
	}
	if code, ok := dispatched([]string{exit.ProbeWord}, &bytes.Buffer{}, &bytes.Buffer{}); !ok || code != exit.Usage {
		t.Errorf("a probe with no argv: %d, %v; want usage", code, ok)
	}
}
