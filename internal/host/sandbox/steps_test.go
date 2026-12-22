package sandbox_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/host/sandbox"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestACacheFoldersFixOfTwoStepsIsCarriedNotWorded: the refusal of the cache
// folder says a fix of one step as it did, and carries one of two for the
// ending, all on one line, and it matches port.ErrRefused and its cause.
// Risk: two commands on one line, a fix lost on the way, or the refusal and its
// cause joined by a newline, which the output shows as a literal backslash-n.
// Planted: the steps joined into the words.
func TestACacheFoldersFixOfTwoStepsIsCarriedNotWorded(t *testing.T) {
	t.Parallel()
	const why = "refused: /cache, the cache folder scratch folders are made in, is not trusted: /cache can be written by others"
	tail := ": " + port.ErrRefused.Error() + ": /cache can be written by others"
	cause := &hosttrust.Unsafe{Observed: "/cache can be written by others", Fix: []string{"chmod o-w /cache"}}
	one := sandbox.Untrusted("/cache", cause)
	if !errors.Is(one, port.ErrRefused) || !errors.Is(one, cause) {
		t.Errorf("%q does not match port.ErrRefused and its cause", one)
	}
	if one.Error() != why+": chmod o-w /cache"+tail || model.StepsOf(one) != nil {
		t.Errorf("one step: %q, steps %q", one, model.StepsOf(one))
	}
	steps := []string{"chmod o-w /cache", "chmod o-w /"}
	two := sandbox.Untrusted("/cache", &hosttrust.Unsafe{Observed: "/cache can be written by others", Fix: steps})
	if two.Error() != why+tail || !slices.Equal(model.StepsOf(two), steps) {
		t.Errorf("two steps: %q, steps %q", two, model.StepsOf(two))
	}
}
