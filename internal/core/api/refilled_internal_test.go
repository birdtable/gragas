package coreapi

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestAHeldValueFollowsAPlaceThePinMoves: a row of a place-filled entry holds
// the options as the release writes them, and each build fills them with the
// pin's places of that day. Risk: a place renamed after an upgrade leaves the
// held rule looking where no code is.
func TestAHeldValueFollowsAPlaceThePinMoves(t *testing.T) {
	t.Parallel()
	fills := map[string]any{"/in": "src"}
	book := model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "src", Shape: "paths", Example: `["src/**"]`}}},
		Rules: []model.Rule{{ID: "go/a", Bindings: []model.Binding{{Tool: "lint", Target: "source", Key: "max", Options: map[string]any{"n": 1.0, "in": nil}, Fills: fills}}},
			{ID: "go/b", Bindings: []model.Binding{{Tool: "lint", Target: "source", Key: "max"}}}},
	}
	filled := filledOf(book, link.Entry{Binding: book.Rules[0].Bindings[0], Rules: []model.RuleID{"go/a"}})
	if len(filled) != 1 || filled[0].Fills == nil {
		t.Fatalf("the row keeps %+v", filled)
	}
	if got := filledOf(book, link.Entry{Binding: book.Rules[1].Bindings[0], Rules: []model.RuleID{"go/b"}}); got != nil {
		t.Errorf("an entry no place fills keeps %+v", got)
	}
	// the row as an upgrade wrote it, the pin's place then at src/**
	old := model.LockSetting{Severity: model.SeverityError, Options: map[string]any{"n": 1.0, "in": []any{"src/**"}}, Filled: filled}
	rows := []model.LockWait{{Rule: "go/a", Tool: "lint", Target: "source", Key: "max", Held: &old, Waiting: old}}
	got := refilled(rows, book, map[string]any{"src": []any{"lib/**"}})
	want := map[string]any{"n": 1.0, "in": []any{"lib/**"}}
	if !reflect.DeepEqual(got[0].Held.Options, want) || !reflect.DeepEqual(got[0].Waiting.Options, want) {
		t.Errorf("held %v, waiting %v, want %v", got[0].Held.Options, got[0].Waiting.Options, want)
	}
	if !reflect.DeepEqual(rows[0].Held.Options, old.Options) {
		t.Error("the lock's own row was changed")
	}
}

// TestARowFollowsItsRulesNewName: a row is looked up under the id the release
// gives its rule now. Risk: a renamed rule's row, as upgrade moved it, is
// taken for one written by hand.
func TestARowFollowsItsRulesNewName(t *testing.T) {
	t.Parallel()
	rows := []model.LockWait{{Rule: "go.a.1"}, {Rule: "go.a.2"}}
	got := renamedRows(rows, map[model.RuleID]model.RuleID{"go.a.1": "go.b.1"})
	if got[0].Rule != "go.b.1" || got[1].Rule != "go.a.2" || rows[0].Rule != "go.a.1" {
		t.Errorf("got %+v from %+v", got, rows)
	}
}
