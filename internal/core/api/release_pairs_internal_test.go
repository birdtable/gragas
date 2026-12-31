package coreapi

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestThePairsOfAJoinAreReadFromTheirRulebooksRelease: the review file of a
// harness written over several rulebooks holds each rule's pair, read from the
// release of the rulebook the rule is of.
//
// Risk: a join holds no pair, so a move writes the review file with none, or
// with the pair of another rulebook's rule of the same id.
func TestThePairsOfAJoinAreReadFromTheirRulebooksRelease(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	entry := func(rulebook string) pinnedRelease {
		files := map[string]string{"pairs/go.a.1/1/good.go": rulebook + " good\n", "pairs/go.a.1/1/bad.go": rulebook + " bad\n"}
		var out pinnedRelease
		out.pin.rulebook, out.held.Root = rulebook, w.Seed(rulebook, files)
		for p, text := range files {
			out.held.List.Files = append(out.held.List.Files, release.Entry{Path: p, Digest: digest.Hex([]byte(text))})
		}
		return out
	}
	pairs := releasePairs(w.Ports(), pinnedRelease{entries: []pinnedRelease{entry("first"), entry("second")}})
	for id, of := range map[model.RuleID]string{"go.a.1": "first", "second:go.a.1": "second"} {
		got, err := pairs(id, 1)
		if err != nil || got == nil {
			t.Errorf("%s has the pair %v, %v", id, got, err)
			continue
		}
		if said := fmt.Sprintf("%+v", *got); !strings.Contains(said, of+" good") || !strings.Contains(said, of+" bad") {
			t.Errorf("%s reads %s", id, said)
		}
	}
}
