package lifecycle_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

// TestABindingsValueMayNestListsAndMappings: a value of mappings, lists of
// mappings and lists of lists is planned as one record line with its keys in
// byte order; one nested past the bound, or holding an empty list or mapping,
// is refused with a hint. Risk: an ast-grep rule the record cannot carry, or
// noKey is a mapping key that is empty.
const noKey = ""

// a value written in an order the loaded book does not match.
func TestABindingsValueMayNestListsAndMappings(t *testing.T) {
	t.Parallel()
	b := lintBinding(model.SeverityError)
	b.Value = map[string]any{"rule": map[string]any{"any": []any{map[string]any{"pattern": "a"}, map[string]any{"kind": "b"}}}, "groups": []any{[]any{"x"}}}
	p, err := lifecycle.PlanBind(ready(model.Must, model.Proposed), model.BindRule{ID: "go.errors.9", Binding: b, Files: files()}, moment())
	if err != nil || len(p.Delta.Changes) != 1 {
		t.Fatalf("plan = %+v, err = %v", p.Delta, err)
	}
	if want := "value: {groups: [[x]], rule: {any: [{pattern: a}, {kind: b}]}}\n"; !strings.Contains(p.Delta.Changes[0].After, want) {
		t.Errorf("record =\n%s\nwant a line %q", p.Delta.Changes[0].After, want)
	}
	deep := any("leaf")
	for range 17 {
		deep = map[string]any{"k": deep}
	}
	for name, v := range map[string]any{
		"too deep":    deep,
		"empty list":  map[string]any{"rule": []any{}},
		"empty map":   []any{map[string]any{}},
		"no key":      map[string]any{noKey: "a"},
		"other value": map[string]any{"a": struct{}{}},
	} {
		bad := lintBinding(model.SeverityError)
		bad.Value = v
		_, err := lifecycle.PlanBind(ready(model.Must, model.Proposed), model.BindRule{ID: "go.errors.9", Binding: bad, Files: files()}, moment())
		if r := refusalOf(t, err); r.Hint == "" {
			t.Errorf("%s: refusal %+v has no hint", name, r)
		}
	}
}

// TestAnInPlaceRebindCannotChangeAStructuredValue: a binding with options
// written by hand is changed key by key, and a value that is a mapping is
// not one key's line, so changing it is refused at the plan. Risk: an apply
// that writes the new mapping on one line and leaves the old one's lines.
func TestAnInPlaceRebindCannotChangeAStructuredValue(t *testing.T) {
	t.Parallel()
	held := lintBinding(model.SeverityWarning)
	held.Options = map[string]any{"ignore": map[string]any{"tests": []any{"a"}}}
	held.Value = map[string]any{"rule": map[string]any{"pattern": "a"}}
	book := ready(model.Must, model.Proposed, func(r *model.Rule) { r.Bindings = []model.Binding{held} })
	v := any(map[string]any{"rule": map[string]any{"pattern": "b"}})
	req := model.RebindRule{ID: "go.errors.9", Tool: "lint-a", Target: "config", Key: "wrap-errors", Value: &v, Files: files()}
	if _, err := lifecycle.PlanRebind(book, req, moment()); !strings.Contains(refusalOf(t, err).Msg, "list or a mapping") {
		t.Error("a mapping changed in place is not refused naming it")
	}
}
