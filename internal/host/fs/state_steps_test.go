package fs_test

import (
	"slices"
	"strings"
	"testing"

	hostfs "github.com/birdtable/gragas/internal/host/fs"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
)

// TestAStateFoldersFixOfTwoStepsIsCarriedNotWorded: the refusal of the state
// folder says a fix of one step as it did, and carries one of two for the
// ending. Risk: two commands on one line, or a fix lost on the way. Planted: the
// steps joined into the words.
func TestAStateFoldersFixOfTwoStepsIsCarriedNotWorded(t *testing.T) {
	t.Parallel()
	const why = "the state folder /s is not trusted, so nothing is made or taken in it: /s can be written by others"
	one := hostfs.StateRefusal("/s", &hosttrust.Unsafe{Observed: "/s can be written by others", Fix: []string{"chmod o-w /s"}})
	if one.Error() != why+": chmod o-w /s" || model.StepsOf(one) != nil {
		t.Errorf("one step: %q, steps %q", one, model.StepsOf(one))
	}
	steps := []string{"chmod o-w /s", "chmod o-w /"}
	two := hostfs.StateRefusal("/s", &hosttrust.Unsafe{Observed: "/s can be written by others", Fix: steps})
	if two.Error() != why || !slices.Equal(model.StepsOf(two), steps) || strings.Contains(two.Error(), "chmod") {
		t.Errorf("two steps: %q, steps %q", two, model.StepsOf(two))
	}
}
