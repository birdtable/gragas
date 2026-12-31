package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleTwoLaterBooksShareKeepsTheFirstOfThoseNames: what a later entry
// holds of a rule it shares with an earlier later one, its proof cells and
// trial releases, stands at the rule the join wrote, never at the first book's
// rule of the same id. Risk: one rule's proof is counted for another.
func TestARuleTwoLaterBooksShareKeepsTheFirstOfThoseNames(t *testing.T) {
	t.Parallel()
	own := model.Rule{ID: "go.a.1", Statement: "the first's"}
	shared := model.Rule{ID: "go.a.1", Statement: "the others'"}
	names := []string{"a", "b", "c"}
	books := []link.NamedBook{{Name: "a", Book: model.Book{Rules: []model.Rule{own}}},
		{Name: "b", Book: model.Book{Rules: []model.Rule{shared}}},
		{Name: "c", Book: model.Book{Rules: []model.Rule{shared}}}}
	_, ids, err := link.JoinNamed(books)
	if err != nil {
		t.Fatal(err)
	}
	got := pinnedRelease{ids: ids}
	for _, n := range names {
		got.entries = append(got.entries, pinnedRelease{pin: pinned{rulebook: n}})
	}
	id := joinedIDs(got)
	for i, want := range []model.RuleID{"go.a.1", "b:go.a.1", "b:go.a.1"} {
		if at := id(i, "go.a.1"); at != want {
			t.Errorf("entry %d writes go.a.1 as %s, want %s", i, at, want)
		}
	}
}

// TestOneCheckOfTwoPublishersRefusesTheJoin: two rulebooks of a pin that list
// one check under two publishers are refused, both and both publishers named.
// Risk: the second's publisher is dropped, and its check runs as the first's.
func TestOneCheckOfTwoPublishersRefusesTheJoin(t *testing.T) {
	t.Parallel()
	entry := func(publisher string) pinnedRelease {
		return pinnedRelease{code: []model.ListedChecker{{Name: "chk", Publisher: publisher}}}
	}
	if _, err := joinedRelease(nil, []string{"a", "b"}, []pinnedRelease{entry("team-a"), entry("team-a")}); err != nil {
		t.Fatalf("one publisher: %v", err)
	}
	_, err := joinedRelease(nil, []string{"a", "b"}, []pinnedRelease{entry("team-a"), entry("team-b")})
	const want = `the rulebooks a and b list the check chk under the publishers "team-a" and "team-b"`
	if _, clash := errors.AsType[*release.Clash](err); !clash || !errors.Is(err, ErrNotReady) || !strings.Contains(err.Error(), want) {
		t.Errorf("two publishers: %v, want a clash saying %s", err, want)
	}
}
