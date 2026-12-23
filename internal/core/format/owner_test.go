package format

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

func TestABindingsOwnerIsReadFromTheRuleAndFromItsRow(t *testing.T) {
	t.Parallel()
	want := &model.BindingOwner{What: "the module that signs", Place: "folder"}
	owner := ordered.NewMap(0)
	owner.Set("what", "the module that signs", 0)
	owner.Set("place", "folder", 0)
	doc := ordered.NewMap(0)
	doc.Set("owner", owner, 0)
	if got := bindingOf(doc).Owner; !reflect.DeepEqual(got, want) {
		t.Errorf("from the rule: %+v", got)
	}
	row := make([]string, len(bindingColumns()))
	for i, name := range bindingColumns() {
		switch name {
		case "rung":
			row[i] = "1"
		case "owner":
			row[i] = "json"
		}
	}
	got, err := bindingRow(row, func(string) (any, error) {
		return map[string]any{"what": "the module that signs", "place": "folder"}, nil
	})
	if err != nil || !reflect.DeepEqual(got.Owner, want) {
		t.Errorf("from the row: %v %+v", err, got.Owner)
	}
	if got := bindingOf(ordered.NewMap(0)).Owner; got != nil {
		t.Errorf("a binding with none: %+v", got)
	}
}

func TestAnOwnerPerProgramIsRefusedByName(t *testing.T) {
	t.Parallel()
	binding := "    bindings:\n      - tool: lint-a\n        target: source\n        key: no-shadow\n        rung: 1\n        run_point: commit\n        owner:\n          what: w\n          per: program\n"
	got := loadWith(t, rule("go.errors.1", binding), rule("go.layout.1", ""))
	if len(got.Findings) != 1 || !strings.Contains(got.Findings[0].String(), "program") {
		t.Errorf("findings = %v, want one naming program", got.Findings)
	}
}
