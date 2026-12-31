package coreapi

import (
	"maps"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: a join with a private rulebook takes the public one's files
// away too, or lets out a file the private one alone ships.
func TestAJoinKeepsBackOnlyThePrivateRulebooksOwnFiles(t *testing.T) {
	t.Parallel()
	entry := func(private, marked bool, paths ...string) pinnedRelease {
		out := pinnedRelease{whole: model.Whole(model.Book{Identity: model.RulebookIdentity{Private: private}}), pin: pinned{marked: marked}}
		for _, p := range paths {
			out.held.List.Files = append(out.held.List.Files, release.Entry{Path: p})
		}
		return out
	}
	open := entry(false, false, "presets/a/both", "presets/a/public")
	for marked, want := range map[bool][]string{false: {"presets/a/private"}, true: nil} {
		closed := entry(true, marked, "presets/a/both", "presets/a/private")
		for _, join := range [][]pinnedRelease{{closed, open}, {open, closed}} {
			if got := slices.Sorted(maps.Keys(filesKept(pinnedRelease{entries: join}))); !slices.Equal(got, want) {
				t.Errorf("marked %v: kept back %v, want %v", marked, got, want)
			}
		}
	}
}
