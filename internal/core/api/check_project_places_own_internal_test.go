package coreapi

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// trackedList is a History whose tracked files are these.
type trackedList struct {
	port.History
	paths []string
}

func (h trackedList) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	out := make([]model.Entry, len(h.paths))
	for i, p := range h.paths {
		out[i] = model.Entry{Path: p}
	}
	return out, nil
}

// ownBook is a set that takes groups of the project's own, and a must rule
// that fills an option with the whole of it.
func ownBook() model.Book {
	return model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{
			{ID: "libs", Shape: "sets", OwnGroups: true, Example: `{"mail":["lib/mail/**"]}`},
		}},
		Rules: []model.Rule{{ID: "go.a.1", Status: model.Active, Files: []string{"**/*.go"}, Scope: &model.RuleScope{Paths: []string{"**/*.go"}}, Bindings: []model.Binding{
			{Options: map[string]any{"table": nil}, Fills: map[string]any{"/table": "libs"}},
		}}},
	}
}

// TestAnOwnGroupTakenOutOrNarrowedIsAFinding: a rule that fills the whole set
// is held to each group the merge base named.
//
// Risk: a project drops a library's group and check passes.
func TestAnOwnGroupTakenOutOrNarrowedIsAFinding(t *testing.T) {
	t.Parallel()
	book := ownBook()
	var l project.Loaded
	l.PinPath, l.Pin.Rulebook = ".gragas/pin.json", "r"
	l.Pin.Tags = []string{model.PartDimension + ":go"}
	ask := ProjectAsk{OpenHistory: func() (port.History, error) {
		return trackedList{paths: []string{"lib/cache/a.go", "lib/mail/a.go"}}, nil
	}}
	_, groups := examples(book.Vocabulary.Places)
	named := func(places map[string]any) map[string]link.Place {
		out, err := link.Named(places, book.Vocabulary.Places, groups)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	mail, cache := []any{"lib/mail/**"}, []any{"lib/cache/**"}
	was := named(map[string]any{"libs": map[string]any{"mail": mail, "x.io/cache": cache}})
	for name, c := range map[string]struct {
		now  map[string]any
		want string
	}{
		"the same":  {map[string]any{"mail": mail, "x.io/cache": cache}, ""},
		"taken out": {map[string]any{"mail": mail}, "libs.x.io/cache"},
		"narrowed":  {map[string]any{"mail": mail, "x.io/cache": []any{"lib/none/**"}}, "libs.x.io/cache"},
	} {
		out := comparePlaces(context.Background(), l, baseRules{book: book}, ask,
			[2]map[string]link.Place{was, named(map[string]any{"libs": c.now})}, model.ProjectCheck{})
		if (c.want == "") != (len(out.Findings) == 0) || c.want != "" && !strings.Contains(out.Findings[0].Msg, c.want) {
			t.Errorf("%s: findings %+v", name, out.Findings)
		}
	}
}

// TestAnOwnGroupsListedNameIsInNoRowOfTheListing: a group's name is the
// project's text, masked in the finding and in the line of a skip.
//
// Risk: a CI log holds a listed name.
func TestAnOwnGroupsListedNameIsInNoRowOfTheListing(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorblax\n"))
	if err != nil {
		t.Fatalf("the made-up list: %v", err)
	}
	var l project.Loaded
	l.PinPath, l.Pin.Rulebook = ".gragas/pin.json", "r"
	l.Pin.Tags = []string{model.PartDimension + ":go"}
	skip := model.Skip{Rule: "go.a.1", In: []string{l.PinPath}, Until: "2999-01-01", Reason: "r", Owner: "o"}
	rules := baseRules{book: ownBook(), list: names}
	at := weakened{id: "libs", label: "libs.zorblax", lost: "a"}
	found := placeWeaker(l, rules, at, "2026-01-01", model.ProjectCheck{})
	l.Pin.Skips = []model.Skip{skip}
	skipped := placeWeaker(l, rules, at, "2026-01-01", model.ProjectCheck{})
	if len(found.Findings) != 1 || len(skipped.Exempt) != 1 {
		t.Fatalf("findings %+v, exempt %q", found.Findings, skipped.Exempt)
	}
	for _, row := range []string{fmt.Sprintf("%+v", found.Findings[0]), skipped.Exempt[0]} {
		if strings.Contains(row, "zorblax") {
			t.Errorf("the row holds the name: %s", row)
		}
	}
}

// TestAGroupOfAWholeSetThatTakesInNoFileIsSaid: each group the project named
// for a set filled whole is looked at.
//
// Risk: a wrong pattern of one library holds it nowhere in silence.
func TestAGroupOfAWholeSetThatTakesInNoFileIsSaid(t *testing.T) {
	t.Parallel()
	pinned := map[string]any{"libs": map[string]any{"mail": []any{"lib/mial/**"}, "cache": []any{"lib/cache/**"}}}
	paths := []string{"lib/cache/a.go", "lib/mail/a.go"}
	got := emptyPlaces(ownBook(), pinned, []model.RuleID{"go.a.1"}, "", paths, waitingLook{known: true, look: func() markLook {
		return markLook{paths: paths}
	}})
	// cache takes in a file the rule is about, so only mail takes in none
	if len(got) != 1 || !strings.HasPrefix(got[0].Msg, "libs.mail takes in 0 files") {
		t.Errorf("%+v", got)
	}
}

// TestARulebookNamesAWholeSetOfSetsAlone: validate takes a set's bare id and
// refuses it for a set that exempts.
//
// Risk: a release ships a line no project could fill.
func TestARulebookNamesAWholeSetOfSetsAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		exempts bool
		fills   string
		refused string
	}{
		"a set":              {fills: "libs"},
		"a set that exempts": {exempts: true, fills: "libs", refused: "which exempts"},
		"no such place":      {fills: "gone", refused: "has not"},
	} {
		book := ownBook()
		book.Vocabulary.Places[0].OwnGroups = false
		book.Vocabulary.Places[0].Exempts = c.exempts
		book.Rules[0].Bindings[0].Fills = map[string]any{"/table": c.fills}
		err := checkFills(book)
		if c.refused == "" && err != nil || c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused)) {
			t.Errorf("%s: %v, want %q", name, err, c.refused)
		}
	}
}

// TestAGroupNobodyNamedOfAWholeSetIsNotChecked: the line is the one a group
// named by itself gets, under not checked, and names no tool, so it ends no run.
//
// Risk: a layer is unguarded and check says nothing of it.
func TestAGroupNobodyNamedOfAWholeSetIsNotChecked(t *testing.T) {
	t.Parallel()
	book := ownBook()
	book.Vocabulary.Places[0].Example = `{"mail":["lib/mail/**"],"cache":["lib/cache/**"]}`
	f, err := newPlaceFill(book, map[string]any{"libs": map[string]any{"mail": []any{"lib/mail/**"}}})
	if err != nil {
		t.Fatal(err)
	}
	f.filledFor(book.Rules[0], func(_ model.Binding, filled link.Filled, err error) {
		if err != nil {
			t.Fatal(err)
		}
		f.tell(book.Rules[0].ID, filled)
	})
	want := []model.NotChecked{{Msg: "libs.cache isn't named: go.a.1 isn't checked for it"}}
	if !reflect.DeepEqual(f.rows, want) {
		t.Errorf("rows %+v", f.rows)
	}
}

// TestTheNamingLineHoldsAWholeSetsGroups: the line init prints for a whole set
// holds the example's groups, never a mark's pattern in their stead.
//
// Risk: the line init prints is one init refuses.
func TestTheNamingLineHoldsAWholeSetsGroups(t *testing.T) {
	t.Parallel()
	got := namingLine(ownBook(), nil, []string{"libs"}, map[string]sighting{"libs": {path: "*.go", file: "a.go"}})
	if !strings.Contains(got, `{"places":{"libs":{"mail":["lib/mail/**"]}}}`) {
		t.Errorf("line %q", got)
	}
}

// TestThePlanSaysWhichGroupsAreTheProjectsOwn: a name the example has not reads
// as the project's own, so a misspelt known one is seen.
//
// Risk: a misspelt group is taken in silence.
func TestThePlanSaysWhichGroupsAreTheProjectsOwn(t *testing.T) {
	t.Parallel()
	got, err := placesSection(ownBook(), nil, map[string]any{"libs": map[string]any{"mail": []any{"a"}, "mial": []any{"b"}}}, nil,
		func(w string) string { return w })
	if err != nil || !slices.Contains(got.Lines, "libs.mail: a") || !slices.Contains(got.Lines, "libs.mial, the project's own: b") {
		t.Errorf("%q, %v", got.Lines, err)
	}
}

// TestARulebookNamesNoOwnGroupByItself: validate refuses a group the example
// has not, of a set that takes own groups too, with an example or without.
//
// Risk: a rule is written over a group no project has.
func TestARulebookNamesNoOwnGroupByItself(t *testing.T) {
	t.Parallel()
	for name, example := range map[string]string{"an example": `{"mail":["a"]}`, "none": ""} {
		for _, exempts := range []bool{false, true} {
			book := ownBook()
			book.Vocabulary.Places[0].Example = example
			book.Vocabulary.Places[0].Exempts = exempts
			book.Rules[0].Bindings[0].Fills = map[string]any{"/table": "libs.cache"}
			if exempts {
				book.Rules[0].Bindings[0].Fills = map[string]any{"/table/0": "!libs.cache"}
				book.Rules[0].Bindings[0].Options = map[string]any{"table": []any{nil}}
			}
			if err := checkFills(book); err == nil || !strings.Contains(err.Error(), "a group the place's example has not") {
				t.Errorf("%s, exempting %t: %v", name, exempts, err)
			}
		}
	}
}
