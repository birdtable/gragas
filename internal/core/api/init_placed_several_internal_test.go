package coreapi

import (
	"context"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestInitBuildsEachCheckerFromItsOwnRulebook: over two rulebooks, the files
// init places name a check of the second by the second. Risk: its code is
// looked for under the first rulebook's name, and held to the first entry's
// publishers.
func TestInitBuildsEachCheckerFromItsOwnRulebook(t *testing.T) {
	t.Parallel()
	entry := func(check, publisher string) pinnedRelease {
		return pinnedRelease{code: []model.ListedChecker{{Name: check, Publisher: publisher}}}
	}
	got := entry("no-loops", "@oak")
	got.code = append(got.code, model.ListedChecker{Name: "no-dots", Publisher: "birch"})
	got.entries = []pinnedRelease{entry("no-loops", "@oak"), entry("no-dots", "birch")}
	f := ProjectInit{Rulebook: "first", Version: "1.0.0", Publishers: []string{"@oak", "birch"},
		More: []FurtherRulebook{{Rulebook: "second", Version: "2.0.0"}}}
	in, _, _, err := ownSettings{join: func(_ context.Context, _ model.Pin, b model.Book) (model.Book, error) { return b, nil }}.initBooked(t.Context(), f, got, model.Book{}, model.LockRecord{},
		func(model.Pin) ([]unit, project.Nested, error) { return nil, project.Nested{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	for check, rulebook := range map[string]string{"no-loops": "first", "no-dots": "second"} {
		if at := in.checkers.of(check).rulebook; at != rulebook {
			t.Errorf("%s is taken from %q, want %q", check, at, rulebook)
		}
	}
}

// TestCIApprovesThePluginsOfEveryRulebook: the rows CI approves are those of
// each release the lock holds, one that two of them ship once.
//
// Risk: the line a plan gives for CI is over the first rulebook's plugins alone.
func TestCIApprovesThePluginsOfEveryRulebook(t *testing.T) {
	t.Parallel()
	row := func(name string) model.LockPlugin {
		return model.LockPlugin{Name: name, Version: "1.0.0", Digest: "sha256:" + name}
	}
	lock := model.LockRecord{Rulebooks: []model.LockRulebook{
		{Release: "first", Plugins: []model.LockPlugin{row("shared"), row("a")}},
		{Release: "second", Plugins: []model.LockPlugin{row("b"), row("shared")}},
	}}
	want := []model.LockPlugin{row("shared"), row("a"), row("b")}
	if got := rowsOnCI(&lock, heldList{}); !slices.Equal(got, want) {
		t.Errorf("CI approves %v; want %v", got, want)
	}
}
