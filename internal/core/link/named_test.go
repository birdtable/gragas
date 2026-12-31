package link_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestNamedHoldsThePinToTheReleasesPlaces: each shape is read in its own
// form, an unnamed place is there too, and a wrong id, form, group, word or
// path is refused without the value. Risk: a value reaches a linter's pattern
// or points outside the project.
func TestNamedHoldsThePinToTheReleasesPlaces(t *testing.T) {
	t.Parallel()
	declared := []model.Place{
		{ID: "views", Shape: "paths", Exempts: true},
		{ID: "bus", Shape: "words", One: true},
		{ID: "layers", Shape: "sets"},
	}
	groups := map[string][]string{"layers": {"core", "port"}}
	got, err := link.Named(map[string]any{"bus": "@a/b-c.d:e", "layers": map[string]any{"core": []any{"src/**"}}}, declared, groups)
	want := map[string]link.Place{
		"views":  {Exempts: true},
		"bus":    {Values: []string{"@a/b-c.d:e"}, One: true},
		"layers": {Groups: map[string][]string{"core": {"src/**"}}, Sets: true, Known: []string{"core", "port"}},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("named %+v, %v", got, err)
	}
	for why, values := range map[string]map[string]any{
		"does not know":   {"zorb": []any{"a"}},
		"bare text":       {"bus": []any{"zorb"}},
		"list of texts":   {"views": "zorb"},
		"by each group's": {"layers": []any{"zorb"}},
		"no group":        {"layers": map[string]any{"zorb": []any{"a"}}},
		"words of":        {"bus": "zorb)|("},
		"inside":          {"views": []any{"../zorb"}},
		"exclamation":     {"views": []any{"!zorb"}},
	} {
		_, err := link.Named(values, declared, groups)
		if err == nil || !strings.Contains(err.Error(), why) || why != "does not know" && strings.Contains(err.Error(), "zorb") {
			t.Errorf("%v: %v, want a refusal with %q and no value", values, err, why)
		}
	}
}
