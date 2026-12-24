package coreapi

import (
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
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
		Version: "1.0.0", ContentHash: "h", KeyFingerprint: "k",
		Publishers: []string{"birch"},
		Places:     map[string]any{"places": map[string]any{}},
	}
	for i := range reflect.TypeOf(was).NumField() {
		if reflect.ValueOf(was).Field(i).IsZero() {
			t.Fatalf("the pin of this row leaves %s unset", reflect.TypeOf(was).Field(i).Name)
		}
	}
	want := was
	want.Tags = []string{"part:base", "kind:cli"}
	yes := codeYes{answer: project.CodeAnswer{Publishers: []string{"birch"}}}
	got := ProjectInit{Parts: []string{"base"}, moved: &was, code: yes}.pin()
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
