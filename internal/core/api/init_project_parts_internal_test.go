package coreapi

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// TestAMoveOfThePartsChangesThePartsOfThePinAlone: the pin a move writes is
// the pin as read but for its part tags, with the publishers its yes comes to. Every member of the pin is set first,
// so a new member turns this red till it is set here and so held too.
// Risk: a move that drops a yes or a filled place without a word.
func TestAMoveOfThePartsChangesThePartsOfThePinAlone(t *testing.T) {
	t.Parallel()
	was := model.Pin{
		Rulebook: "r", Source: "s", Tags: []string{"part:base", "part:std", "kind:cli"}, Format: 7,
		Version:          "1.0.0",
		Publishers:       []string{"birch"},
		Places:           map[string]any{"places": map[string]any{}},
		Skips:            []model.Skip{{Rule: "std.errors.2"}},
		Changes:          []model.PinChange{{Rule: "std.errors.1", Value: int64(3)}},
		Levels:           []model.PinLevel{{For: "all"}},
		Take:             []model.Take{{Subject: "errors"}},
		NotOurRenderings: []model.NotOurRendering{{Folder: "testdata"}},
		Own:              "rules",
		Name:             "us",
		Prefer:           []string{"r"},
		Require:          []string{"std.errors.1"},
		Same:             []model.PinPair{{Old: "std.errors.4", New: "std.errors.5"}},
		Private:          true,
		More:             []model.PinEntry{{Rulebook: "q", Source: "t", Version: "2.0.0", Publishers: []string{"ash"}}},
	}
	for i := range reflect.TypeOf(was).NumField() {
		if reflect.ValueOf(was).Field(i).IsZero() {
			t.Fatalf("the pin of this row leaves %s unset", reflect.TypeOf(was).Field(i).Name)
		}
	}
	want := was
	want.Tags = []string{"part:base", "kind:cli"}
	yes := codeYes{answer: project.CodeAnswer{Publishers: []string{"birch"}}}
	more := codeYes{answer: project.CodeAnswer{Publishers: []string{"ash"}}}
	got := ProjectInit{Parts: []string{"base"}, moved: &was, code: codeYeses{yes, more}}.pin()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the pin is %+v, want %+v", got, want)
	}
}

// TestAMoveToFewerPartsNamesTheToolsThatGo: of base and std moved to base, the
// tool of std's rules alone is named; a move to more parts names none.
func TestAMoveToFewerPartsNamesTheToolsThatGo(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{
		{ID: "base.a.1", Status: model.Active, Bindings: []model.Binding{{Tool: "kept"}}},
		{ID: "std.a.1", Status: model.Active, Bindings: []model.Binding{{Tool: "lost"}, {Tool: "kept"}}},
	}}
	both := model.Pin{Tags: []string{"part:base", "part:std"}}
	if got := (ProjectInit{Parts: []string{"base"}, moved: &both}).goneTools(book); !slices.Equal(got, []string{"lost"}) {
		t.Errorf("fewer parts: %q", got)
	}
	one := model.Pin{Tags: []string{"part:base"}}
	if got := (ProjectInit{Parts: []string{"base", "std"}, moved: &one}).goneTools(book); len(got) != 0 {
		t.Errorf("more parts: %q", got)
	}
}

// TestAReleaseRefusedOverItsHashHidesAListedNameInTheHint: the next step names
// the rulebook and its version as the names list lets them be said, over a hash
// a flag gave, over the lock's on a move of the parts and over a tag's.
// Risk: a listed name in the line that says what to do. Planted: the name of
// the rulebook, listed.
func TestAReleaseRefusedOverItsHashHidesAListedNameInTheHint(t *testing.T) {
	t.Parallel()
	const listed = "zorbquux"
	say := func(text string) string { return strings.ReplaceAll(text, listed, "<name>") }
	was := model.Pin{Rulebook: listed, Version: "1.0.0"}
	for name, c := range map[string]struct {
		given bool
		moved *model.Pin
		want  string
	}{
		"a hash a flag gave": {given: true, want: "--content-hash"},
		"a move's, the lock": {given: true, moved: &was, want: projectLockPath},
		"a tag's":            {want: "--version"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := ProjectInit{Rulebook: listed, Version: "1.0.0", moved: c.moved}
			refused := fmt.Errorf("%w: %w", ErrNotReady, &release.Refused{Cause: release.HashMismatch, Msg: "another tree", Given: c.given})
			end, ok := errors.AsType[*apply.RefusedError](f.refusedPlan(refused, "gragas init", say))
			if !ok {
				t.Fatal("the plan does not end refused")
			}
			if strings.Contains(end.Hint, listed) || !strings.Contains(end.Hint, "<name>") || !strings.Contains(end.Hint, c.want) {
				t.Errorf("the hint is %q; want one of %s that hides the listed name", end.Hint, c.want)
			}
		})
	}
}
