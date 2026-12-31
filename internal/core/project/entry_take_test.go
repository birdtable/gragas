package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestATakeCoversItsOwnRulebook: an entry's take names its own rules bare, one
// without takes all of its own, and a rule two share is taken where either
// takes it. Risk: a later rulebook's take is not read, or one rulebook's take
// leaves out another's rules.
func TestATakeCoversItsOwnRulebook(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "a.x.1", Books: []string{"first"}},
		{ID: "a.x.2", Books: []string{"first", "second"}},
		{ID: "second:a.x.1", Books: []string{"second"}},
		{ID: "second:a.x.3", Books: []string{"second"}},
	}
	line := func(id string) []model.Take { return []model.Take{{Rule: id}} }
	for name, c := range map[string]struct {
		first, second []model.Take
		want          []string
	}{
		"neither":                  {nil, nil, nil},
		"the first takes":          {line("a.x.1"), nil, []string{"a.x.1", "a.x.2", "second:a.x.1", "second:a.x.3"}},
		"the second takes":         {nil, line("a.x.1"), []string{"a.x.1", "a.x.2", "second:a.x.1"}},
		"only the second the both": {line("a.x.1"), line("a.x.2"), []string{"a.x.1", "a.x.2"}},
		"a line of no rule":        {line("a.x.9"), line("a.x.9"), []string{"first:a.x.9", "second:a.x.9"}},
	} {
		pin := model.Pin{Rulebook: "first", Take: c.first, More: []model.PinEntry{{Rulebook: "second", Take: c.second}}}
		var got []string
		for _, k := range project.TakeOf(pin, rules) {
			got = append(got, k.Rule)
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
