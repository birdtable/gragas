package coreapi

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAProofPresetFillsAPlaceWithItsExample: a proof runs a rule that has a
// place as a project that named the example would, and the book it came from is
// left as it was. Risk: the preset leaves the rule out, its pair is flagged by
// nothing and the rule is never proved.
func TestAProofPresetFillsAPlaceWithItsExample(t *testing.T) {
	t.Parallel()
	bd := model.Binding{Tool: "standin", Key: "k", Options: map[string]any{"files": nil}, Fills: map[string]any{"/files": "views"}}
	book := model.Book{Rules: []model.Rule{{ID: "ts.a.1", Status: model.Active, Bindings: []model.Binding{bd}}}}
	book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Example: `["src/views/**"]`}}
	got, err := exampled(book)
	if err != nil {
		t.Fatal(err)
	}
	filled := got.Rules[0].Bindings[0]
	if want := map[string]any{"files": []any{"src/views/**"}}; filled.Fills != nil || !reflect.DeepEqual(filled.Options, want) {
		t.Errorf("the binding is %+v, want the options %v and no place", filled, want)
	}
	if was := book.Rules[0].Bindings[0]; was.Fills == nil || was.Options["files"] != nil {
		t.Errorf("the book's own binding was changed: %+v", was)
	}
}
