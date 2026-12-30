package format

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

func TestABindingsOwnerIsReadFromItsRow(t *testing.T) {
	t.Parallel()
	want := &model.BindingOwner{What: "the module that signs", Place: "folder"}
	row := func(owner string) []string {
		out := make([]string, len(bindingColumns()))
		for i, name := range bindingColumns() {
			switch name {
			case "rung":
				out[i] = "1"
			case "owner":
				out[i] = owner
			}
		}
		return out
	}
	value := func(string) (any, error) {
		return map[string]any{"what": "the module that signs", "place": "folder"}, nil
	}
	got, err := bindingRow(row("json"), value)
	if err != nil || !reflect.DeepEqual(got.Owner, want) {
		t.Errorf("from the row: %v %+v", err, got.Owner)
	}
	if got, err = bindingRow(row(""), value); err != nil || got.Owner != nil {
		t.Errorf("a binding with none: %v %+v", err, got.Owner)
	}
}

// TestABindingsMarksAreReadFromItsRow: shown_by is a list of path or dependency
// marks. Risk: a mark written wrong is read as no mark, and the rule then waits
// in silence.
func TestABindingsMarksAreReadFromItsRow(t *testing.T) {
	t.Parallel()
	row := func(marks string) []string {
		out := make([]string, len(bindingColumns()))
		for i, name := range bindingColumns() {
			switch name {
			case "rung":
				out[i] = "1"
			case "shown_by":
				out[i] = marks
			}
		}
		return out
	}
	for name, c := range map[string]struct {
		cell    any
		want    []model.ShownMark
		refused bool
	}{
		"a path and a dependency": {cell: []any{map[string]any{"path": "**/*.tsx"}, map[string]any{"dependency": "swr"}},
			want: []model.ShownMark{{Path: "**/*.tsx"}, {Dependency: "swr"}}},
		"no list":         {cell: "swr", refused: true},
		"an empty list":   {cell: []any{}, refused: true},
		"both in one":     {cell: []any{map[string]any{"path": "a", "dependency": "b"}}, refused: true},
		"another key":     {cell: []any{map[string]any{"glob": "a"}}, refused: true},
		"an empty string": {cell: []any{map[string]any{"path": ""}}, refused: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := bindingRow(row("json"), func(string) (any, error) { return c.cell, nil })
			if c.refused != (err != nil) || !c.refused && !reflect.DeepEqual(got.ShownBy, c.want) {
				t.Errorf("got %+v %v; want %+v, refused %v", got.ShownBy, err, c.want, c.refused)
			}
		})
	}
	got, err := bindingRow(row(""), nil)
	if err != nil || got.ShownBy != nil {
		t.Errorf("a binding with none: %v %+v", err, got.ShownBy)
	}
}
