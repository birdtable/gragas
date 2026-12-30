package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestAFirstCheckWithAMarkNothingShowsEndsOnZero: a must rule that waits for a
// place nobody named, whose release says what would show that the project has
// it, ends nothing at the first check of a project with no CI file where
// nothing shows it: with no file yet, and with a page and no such library.
//
// Risk: a project is red over a thing it does not have.
// Planted: the waiting rule said as not judged.
func TestAFirstCheckWithAMarkNothingShowsEndsOnZero(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		mark  model.ShownMark
	}{
		"nothing yet":           {mark: model.ShownMark{Path: "**/*.tsx"}},
		"a page and no library": {files: map[string]string{"src/page.tsx": "export const Page = 1\n"}, mark: model.ShownMark{Dependency: "swr"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := placedWorldOf(t, "\n", nil, c.files, func(book *model.Book) {
				at := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return r.ID == "go.errors.1" })
				rule := &book.Rules[at]
				rule.Status, rule.Strength = model.Active, model.Must
				rule.Bindings[0].ShownBy = []model.ShownMark{c.mark}
			})
			got, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(placeRows(got), "go.errors.1 waits for views") {
				t.Fatalf("the rule does not wait, so nothing is held:\n%s", placeRows(got))
			}
			if len(ofKind(got, model.GateNotJudged)) != 0 || got.NotJudged() != 0 {
				t.Errorf("%d not judged: %+v", got.NotJudged(), got.Findings)
			}
		})
	}
}
