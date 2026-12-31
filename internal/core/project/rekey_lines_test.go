package project

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestEveryLineThatNamesARuleByAnOldIDIsWrittenUnderItsID: take, change, level
// and a package's lines are re-keyed, a comment is named, and the skips of the
// project's own pin are SkipMoves'. Planted failure: one list left out, whose
// line then rests on an old id.
func TestEveryLineThatNamesARuleByAnOldIDIsWrittenUnderItsID(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.errors.2", Aliases: []model.RuleID{"go.errors.1"}}, {ID: "go.errors.3"}}
	pin := model.Pin{
		Skips:   []model.Skip{{Rule: "go.errors.1"}},
		Take:    []model.Take{{Rule: "go.errors.3"}, {Rule: "go.errors.1", Line: 4}},
		Changes: []model.PinChange{{Rule: "go.errors.1"}},
		Levels:  []model.PinLevel{{For: "rule:go.errors.1"}},
	}
	got := LineMoves(rules, "own", []PackagePin{{Path: "own", Pin: pin}, {Path: "lib", Pin: pin}})
	var named []string
	for _, m := range got {
		named = append(named, m.File+" "+m.What)
	}
	if want := []string{"own take", "own change", "own level", "lib skip", "lib take", "lib change", "lib level"}; !reflect.DeepEqual(named, want) {
		t.Fatalf("lines %v, want %v", named, want)
	}
	was := `{"format":1,"rulebooks":[{"name":"x","source":"r"}],"tags":["part:go"],"skip":[{"rule":"go.errors.1","reason":"r"}],` +
		`"take":[{"rule":"go.errors.3"},{"rule":"go.errors.1"}],"change":[{"rule":"go.errors.1","value":1,"reason":"r"}],"level":[{"for":"rule:go.errors.1","is":"report"}]}` + "\n"
	now, err := RekeyLines("own", []byte(was), got)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer(`{"rule":"go.errors.1"}`, `{"rule":"go.errors.2"}`, `{"rule":"go.errors.1","value"`, `{"rule":"go.errors.2","value"`, `rule:go.errors.1`, `rule:go.errors.2`).Replace(was)
	if string(now) != want {
		t.Errorf("the pin is\n%s\nwant\n%s", now, want)
	}
	seen := CommentMoves(rules, "a.go", 7, "//nolint:errcheck // go.errors.1.")
	if len(seen) != 1 || seen[0].To != "go.errors.2" || seen[0].Line != 7 {
		t.Errorf("comments %+v, want the old id named once", seen)
	}
}

// TestASkipUnderAnOldIDIsReKeyedWhereTheIDStays: both releases hold the rule
// under its new id, and the skip still names the old one. Planted failure: the
// line kept, resting on an old id another rule may later claim.
func TestASkipUnderAnOldIDIsReKeyedWhereTheIDStays(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.errors.2", Aliases: []model.RuleID{"go.errors.1"}}}
	got := SkipMoves(UpgradeInput{Old: rules, New: rules, To: "1.2.0", Skips: []model.Skip{{Rule: "go.errors.1"}, {Rule: "go.errors.2"}}})
	if len(got) != 1 || got[0].At != 0 || got[0].To != "go.errors.2" {
		t.Errorf("moves %+v, want the first re-keyed to go.errors.2", got)
	}
}

// TestATakeIsReKeyedInTheEntryOfItsRulebook: a project's take stands in the
// entry of its rulebook, and is re-keyed there, a later rulebook's under the id
// that rulebook writes. Planted failure: it is looked for beside the pin's
// other lists, and the move is refused.
func TestATakeIsReKeyedInTheEntryOfItsRulebook(t *testing.T) {
	t.Parallel()
	take := []model.Take{{Rule: "go.errors.1", Line: 1}}
	const x = `{"name":"x","source":"r","take":[{"rule":"go.errors.1"}]}`
	for name, c := range map[string]struct {
		rules []model.Rule
		pin   model.Pin
		was   string
		want  string
	}{
		"one rulebook": {
			rules: []model.Rule{{ID: "go.errors.2", Aliases: []model.RuleID{"go.errors.1"}}},
			pin:   model.Pin{Rulebook: "x", Take: take},
			was:   x,
			want:  strings.Replace(x, "errors.1", "errors.2", 1),
		},
		"the second of two": {
			rules: []model.Rule{{ID: "go.errors.1", Books: []string{"x"}}, {ID: "y:go.errors.2", Aliases: []model.RuleID{"y:go.errors.1"}, Books: []string{"y"}}},
			pin:   model.Pin{Rulebook: "x", Take: take, More: []model.PinEntry{{Rulebook: "y", Take: take}}},
			was:   x + `,{"name":"y","source":"s","take":[{"rule":"go.errors.1"}]}`,
			want:  x + `,{"name":"y","source":"s","take":[{"rule":"go.errors.2"}]}`,
		},
	} {
		of := func(entries string) string {
			return `{"format":1,"rulebooks":[` + entries + `],"tags":["part:go"]}` + "\n"
		}
		moves := LineMoves(c.rules, "", []PackagePin{{Path: "own", Pin: c.pin}})
		if got, err := RekeyLines("own", []byte(of(c.was)), moves); err != nil || string(got) != of(c.want) {
			t.Errorf("%s: %s, %v; want %s", name, got, err, of(c.want))
		}
	}
}
