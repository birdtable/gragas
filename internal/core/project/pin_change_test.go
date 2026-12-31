package project_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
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

// TestThePinGivesARuleOtherWords reads the words of a line of change, alone
// and beside a value, and writes them back. Planted failures: a line of words
// alone is refused, or a member is lost in writing.
func TestThePinGivesARuleOtherWords(t *testing.T) {
	t.Parallel()
	p, err := project.ParsePin(pinNames(t), "pin.json", changingPin(`[
{"rule":"go.size.1","sentence":"Keep a file short.","reason_text":"Read whole.","examples":{"good":"docs/good.go","bad":"docs/bad.go"},"reason":"Why."},
{"rule":"go.size.2","value":400,"sentence":"Stop at 400 lines.","was_words":{"sentence":"Stop at 300 lines.","examples":"sha256:ab"},"reason":"r"}]`))
	if err != nil {
		t.Fatal(err)
	}
	want := model.PinChange{Rule: "go.size.1", Sentence: "Keep a file short.", ReasonText: "Read whole.", Examples: &model.PinExamples{Good: "docs/good.go", Bad: "docs/bad.go"}, Reason: "Why.", Line: 2}
	if len(p.Changes) != 2 || !reflect.DeepEqual(p.Changes[0], want) || p.Changes[1].WasWords == nil || p.Changes[1].WasWords.Examples != "sha256:ab" {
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

// TestThePinRefusesWordsOfAChange holds the form of each word of a line.
// Planted failures: a path that leaves the project, words for one folder, or a
// member of a value with no value is read.
func TestThePinRefusesWordsOfAChange(t *testing.T) {
	t.Parallel()
	line := func(more string) string { return `[{"rule":"go.size.1","reason":"r",` + more + `}]` }
	examples := func(good, bad string) string { return line(`"examples":{"good":"` + good + `","bad":"` + bad + `"}`) }
	for name, c := range map[string]struct{ change, says string }{
		"an empty sentence":          {line(`"sentence":" "`), "sentence is empty"},
		"a sentence of two lines":    {line(`"sentence":"Keep\nit."`), "is one line"},
		"words with in":              {line(`"sentence":"Keep it.","in":["cmd"]`), "one wording in the whole project"},
		"a tool with no value":       {line(`"sentence":"Keep it.","tool":"t","key":"k"`), "belong to a value"},
		"a was with no value":        {line(`"sentence":"Keep it.","was":1`), "belong to a value"},
		"one example":                {line(`"examples":{"good":"a.go"}`), "hold good and bad"},
		"an example above the root":  {examples("../a.go", "b.go"), "good example is not a path"},
		"an absolute example":        {examples("a.go", "/b.go"), "bad example is not a path"},
		"a control character":        {examples("a.go", "\\u0007b.go"), "bad example is not a path"},
		"two languages":              {examples("a.go", "b.ts"), "of one language"},
		"was_words of another field": {line(`"sentence":"Keep it.","was_words":{"value":"1"}`), "was_words holds what gragas writes"},
		"nothing changed":            {`[{"rule":"go.size.1","reason":"r"}]`, "at least one of"},
	} {
		if _, err := project.ParsePin(pinNames(t), "pin.json", changingPin(c.change)); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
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
		"a line needs a value":                {`[{"rule":"go.size.1","reason":"r"}]`, "at least one of value, sentence"},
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
