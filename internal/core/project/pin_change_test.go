package project_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// changingPin is a pin whose change member is change.
func changingPin(change string) []byte {
	return []byte(`{"format":1,"rulebooks":[{"name":"acme","source":"rulebook"}],"tags":["part:go"],"change":` + change + `}`)
}

// TestThePinGivesARuleAnotherValue reads the change member and writes it back.
// Planted failures: a member of a line is lost, or written in a form that reads
// as another value.
func TestThePinGivesARuleAnotherValue(t *testing.T) {
	t.Parallel()
	p, err := project.ParsePin(pinNames(t), "pin.json", changingPin(`[
{"rule":"go.size.1","value":400,"was":300,"reason":"Why."},
{"rule":"go.size.2","tool":"lint","key":"max-lines","value":{"max":900719925474099,"skip":["a",true,1.5]},"in":["cmd"],"reason":"r","owner":"o","approved_by":"a","review_by":"2027-01-31"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Changes) != 2 || p.Changes[0].Value != int64(400) || p.Changes[0].Line != 2 || p.Changes[1].Line != 3 || !reflect.DeepEqual(p.Changes[1].In, []string{"cmd"}) {
		t.Fatalf("read %+v", p.Changes)
	}
	data, err := project.RenderPin(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := project.ParsePin(pinNames(t), "pin.json", data)
	if err != nil {
		t.Fatal(err)
	}
	for i := range again.Changes {
		again.Changes[i].Line = p.Changes[i].Line
	}
	if !reflect.DeepEqual(again.Changes, p.Changes) {
		t.Errorf("written and read again: %+v, was %+v", again.Changes, p.Changes)
	}
}

// TestThePinRefusesALineOfChange holds each member as a line of skip holds it.
func TestThePinRefusesALineOfChange(t *testing.T) {
	t.Parallel()
	line := func(more string) string { return `[{"rule":"go.size.1","value":1,"reason":"r"` + more + `}]` }
	for name, c := range map[string]struct{ change, says string }{
		"an empty list is refused":            {`[]`, "at least one object"},
		"a line that is no object is refused": {`["go.size.1"]`, "must be an object"},
		"a line needs a rule":                 {`[{"value":1,"reason":"r"}]`, "no rule member"},
		"a line needs a value":                {`[{"rule":"go.size.1","reason":"r"}]`, "no value member"},
		"a line needs a reason":               {`[{"rule":"go.size.1","value":1}]`, "no reason member"},
		"until is refused and names skip":     {line(`,"until":"2027-01-01"`), "is a line of skip"},
		"an unknown member is refused":        {line(`,"level":"warn"`), "level"},
		"null is no value":                    {`[{"rule":"go.size.1","value":null,"reason":"r"}]`, "which is no value"},
		"null is no was":                      {line(`,"was":null`), "was is null"},
		"a tool wants a key":                  {line(`,"tool":"t"`), "both or neither"},
		"a key wants a tool":                  {line(`,"key":"k"`), "both or neither"},
		"review_by is a day":                  {line(`,"review_by":"soon"`), "YYYY-MM-DD"},
		"an owner is not empty":               {line(`,"owner":" "`), "empty"},
		"approved_by is a string":             {line(`,"approved_by":1`), "must be a string"},
		"in names folders":                    {line(`,"in":["../x"]`), "is not a folder"},
	} {
		_, err := project.ParsePin(pinNames(t), "pin.json", changingPin(c.change))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal saying %q, got %v", name, c.says, err)
		}
	}
}
