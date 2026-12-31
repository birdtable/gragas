package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestThePinSaysHowLoud reads and writes back the level member.
// Planted failures: a line that says nothing gragas knows is read, or two lines
// that tie are read and one wins unsaid.
func TestThePinSaysHowLoud(t *testing.T) {
	t.Parallel()
	pin := func(level string) string {
		return `{"format":1,"rulebooks":[{"name":"acme","source":"rulebook"}],"tags":["part:go"],"level":` + level + `}`
	}
	p, err := project.ParsePin(pinNames(t), "pin.json", []byte(pin(`[
{"for":"all","is":"report"},
{"for":"rule:go.errors.1","is":"warn","in":["cmd"],"until":"2027-01-31","reason":"Why."}]`)))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Levels) != 2 || p.Levels[0].Is != model.LoudReport || p.Levels[1].For != "rule:go.errors.1" ||
		p.Levels[1].In[0] != "cmd" || p.Levels[1].Until != "2027-01-31" || p.Levels[1].Reason != "Why." || p.Levels[1].Line != 3 {
		t.Errorf("read %+v", p.Levels)
	}
	data, err := project.RenderPin(p)
	if err != nil {
		t.Fatal(err)
	}
	again, err := project.ParsePin(pinNames(t), "pin.json", data)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Levels) != 2 || again.Levels[1].Reason != "Why." || again.Levels[1].In[0] != "cmd" {
		t.Errorf("written and read again: %+v", again.Levels)
	}
	for name, c := range map[string]struct{ level, says string }{
		"an empty level":    {`[]`, "at least one object"},
		"no object":         {`["all"]`, "must be an object"},
		"no is":             {`[{"for":"all"}]`, "no is member"},
		"an unknown member": {`[{"for":"all","is":"warn","who":"o"}]`, "who is not"},
		"a word of none":    {`[{"for":"all","is":"off"}]`, "report, warn or error"},
		"a for of none":     {`[{"for":"tag:go","is":"warn"}]`, "all, new, book:<name>, subject:<name> or rule:<id>"},
		"a for of no name":  {`[{"for":"rule:","is":"warn"}]`, "all, new, book:<name>, subject:<name> or rule:<id>"},
		"a day of none":     {`[{"for":"all","is":"warn","until":"2027-02-30"}]`, "YYYY-MM-DD"},
		"an empty reason":   {`[{"for":"all","is":"warn","reason":" "}]`, "empty"},
		"a tie":             {`[{"for":"all","is":"warn"},{"for":"all","is":"error"}]`, "which of two lines of level holds"},
		"a tie in a folder": {`[{"for":"all","is":"warn","in":["a","b"]},{"for":"all","is":"error","in":["b"]}]`, "which of two lines of level holds"},
	} {
		_, err := project.ParsePin(pinNames(t), "pin.json", []byte(pin(c.level)))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: want a refusal saying %q, got %v", name, c.says, err)
		}
	}
}
