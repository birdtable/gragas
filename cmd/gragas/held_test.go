package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestTheProbeAnswersItsNonceAndNothingElse: the start check's program
// prints its one argument when it is a nonce of 32 lower-case hex digits,
// and is usage, printing nothing on stdout, for any other argv. Risk: a
// start check that passes on words the parent never sent.
func TestTheProbeAnswersItsNonceAndNothingElse(t *testing.T) {
	t.Parallel()
	const n = "0123456789abcdef0123456789abcdef"
	var out, errb bytes.Buffer
	if code := probe([]string{n}, &out, &errb); code != exit.Done || out.String() != n+"\n" {
		t.Errorf("probe(%q) = %d, %q; want done and the nonce", n, code, out.String())
	}
	for _, args := range [][]string{
		nil,
		{n, n},
		{strings.ToUpper(n)},
		{n[:31]},
		{n + "0"},
		{"0123456789abcdef0123456789abcdeg"},
		{"--help"},
	} {
		out.Reset()
		if code := probe(args, &out, &errb); code != exit.Usage || out.Len() != 0 {
			t.Errorf("probe(%q) = %d, stdout %q; want usage and nothing", args, code, out.String())
		}
	}
}

// TestTheHeldWordsAreDispatchedAndNoOtherStart: blockedChild takes the held
// child's and the probe's words alone, so every other start reaches the
// command tree, and a held argv of another shape is usage before anything
// is set. Risk: a command of gragas's own read as the held child, or a held
// child started by hand that runs a tool.
func TestTheHeldWordsAreDispatchedAndNoOtherStart(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{nil, {}, {"check"}, {"held"}, {"--json", exit.HeldWord}} {
		if code, ok := blockedChild(args, &bytes.Buffer{}, &bytes.Buffer{}); ok {
			t.Errorf("blockedChild(%q) = %d, true; want it not dispatched", args, code)
		}
	}
	var errb bytes.Buffer
	if code, ok := blockedChild([]string{exit.HeldWord, "--", "/bin/true"}, &bytes.Buffer{}, &errb); !ok || code != exit.Usage || !strings.Contains(errb.String(), "usage") {
		t.Errorf("a held argv of another shape: %d, %v, %q; want usage", code, ok, errb.String())
	}
	if code, ok := blockedChild([]string{exit.ProbeWord}, &bytes.Buffer{}, &bytes.Buffer{}); !ok || code != exit.Usage {
		t.Errorf("a probe with no nonce: %d, %v; want usage", code, ok)
	}
}
