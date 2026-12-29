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
