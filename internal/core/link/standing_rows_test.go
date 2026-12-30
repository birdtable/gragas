package link_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestAnAnswerThatIsNotOneRowARuleIsAnError: a rule with no row, a rule with
// two and a mark that is no bool are each an error, never a shorter or a
// quieter answer. The control is one whole row for each rule.
func TestAnAnswerThatIsNotOneRowARuleIsAnError(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "a.b.1", Status: model.Active, Strength: model.Must},
		{ID: "a.b.2", Status: model.Active, Strength: model.Must},
	}
	row := func(at string, mark any) []any { return []any{at, "planned", false, mark, false, false} }
	got, err := link.HeldRows(rules, model.StoreRows{Rows: [][]any{row("1", false), row("0", false)}})
	if err != nil || len(got) != 2 {
		t.Fatalf("control: %v, %v", got, err)
	}
	for _, c := range []struct {
		rows [][]any
		say  string
	}{
		{[][]any{row("0", false)}, "no row of rule a.b.2"},
		{[][]any{row("0", false), row("1", false), row("1", false)}, "two rows of rule a.b.2"},
		{[][]any{row("0", false), row("1", nil)}, "is no bool"},
		{[][]any{row("0", "true"), row("1", false)}, "is no bool"},
	} {
		got, err := link.HeldRows(rules, model.StoreRows{Rows: c.rows})
		if err == nil || !strings.Contains(err.Error(), c.say) || got != nil {
			t.Errorf("rows %v: %v, %v; want an error saying %q", c.rows, got, err, c.say)
		}
	}
}
