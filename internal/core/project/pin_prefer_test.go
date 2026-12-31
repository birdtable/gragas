package project_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// preferringPin is a pin of the rulebooks a and b with the members more.
func preferringPin(more string) []byte {
	return []byte(`{"format":1,"rulebooks":[{"name":"a","source":"https://example.com/a.git","version":"1.0.0"},{"name":"b","source":"https://example.com/b.git","version":"1.0.0"}],"tags":["part:go"],` + more + `}`)
}

// TestThePinSaysWhichRulebookGoesFirst reads prefer and a line's over, writes
// them and reads them back, and refuses each form that names no conflict.
// Planted failures: a write of the pin drops the answer, so the project is
// asked again; a name no rulebook has is taken and never applies.
func TestThePinSaysWhichRulebookGoesFirst(t *testing.T) {
	t.Parallel()
	line := func(more string) string {
		return `"change":[{"rule":"go.size.1","value":1,"reason":"r"` + more + `}]`
	}
	p, err := project.ParsePin(pinNames(t), "pin.json", preferringPin(`"prefer":["b","a"],`+line(`,"over":[{"book":"a","value":1},{"book":"b","value":[2]}]`)))
	if err != nil {
		t.Fatal(err)
	}
	want := []model.PinOver{{Book: "a", Value: int64(1)}, {Book: "b", Value: []any{int64(2)}}}
	data, err := project.RenderPin(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := project.ParsePin(pinNames(t), "pin.json", data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again.Prefer, []string{"b", "a"}) || !reflect.DeepEqual(again.Changes[0].Over, want) {
		t.Errorf("read back prefer %v and over %+v", again.Prefer, again.Changes[0].Over)
	}
	for name, c := range map[string]struct{ more, says string }{
		"prefer is empty":          {`"prefer":[]`, "at least one name"},
		"prefer names another":     {`"prefer":["c"]`, "a rulebook the pin lists"},
		"prefer names one twice":   {`"prefer":["a","a"]`, "twice"},
		"over has one":             {line(`,"over":[{"book":"a","value":1}]`), "at least two"},
		"over names one twice":     {line(`,"over":[{"book":"a","value":1},{"book":"a","value":2}]`), "at least two"},
		"over names another":       {line(`,"over":[{"book":"a","value":1},{"book":"c","value":2}]`), "at least two"},
		"over lacks a value":       {line(`,"over":[{"book":"a","value":1},{"book":"b","x":2}]`), "at least two"},
		"over with folders is one": {line(`,"in":["cmd"],"over":[{"book":"a","value":1},{"book":"b","value":2}]`), "has no in"},
	} {
		_, err := project.ParsePin(pinNames(t), "pin.json", preferringPin(c.more))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal saying %q, got %v", name, c.says, err)
		}
	}
}
