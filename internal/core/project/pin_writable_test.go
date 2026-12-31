package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func TestNoWriterLaysOutAPinOverOneThatDoesNotRead(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ was, says string }{
		"a comma at the end": {"{\"format\":1,\n\"skip\":[],\n}\n", "pin.json:3: is not one JSON object"},
		"skip twice":         {"{\"skip\":[],\n\"skip\":[]}\n", "pin.json:2: names a member twice"},
		"a list":             {"[]\n", "pin.json:1: is not a JSON object"},
	} {
		got, err := project.RewritePin([]byte(c.was), model.Pin{})
		if err == nil || got != nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: RewritePin = %q, %v, want a refusal saying %q", name, got, err, c.says)
		}
	}
	for _, was := range []string{"", " \n"} {
		if err := project.PinWritable("pin.json", []byte(was)); err != nil {
			t.Errorf("an empty pin %q is refused: %v", was, err)
		}
	}
}

func TestASkipNamesFoldersAndNoPatternsAndAnOddOneItsOwnLine(t *testing.T) {
	t.Parallel()
	names := porttest.NewWorld(t).Ports().FileNames
	pin := func(skip string) []byte {
		return []byte("{\"format\":1,\"rulebooks\":[{\"name\":\"book\",\"source\":\"rules\"}],\"tags\":[\"part:go\"],\n\"skip\":[\n" + skip + "\n]}\n")
	}
	for _, in := range []string{`gen/**`, `*.go`, `a?`, `a\\b`, ` gen`, `gen `} {
		_, err := project.ParsePin(names, "pin.json", pin(`{"rule":"go.a.1","in":["`+in+`"],"reason":"r"}`))
		if err == nil || !strings.Contains(err.Error(), "no patterns") {
			t.Errorf("in %q: %v, want a refusal saying no patterns", in, err)
		}
	}
	if _, err := project.ParsePin(names, "pin.json", pin(`{"rule":"go.a.1","in":["app/[id]","{x}"],"reason":"r"}`)); err != nil {
		t.Errorf("a folder with brackets is refused: %v", err)
	}
	_, err := project.ParsePin(names, "pin.json", pin("{\"rule\":\"go.a.1\",\"reason\":\"r\"},\n\n\"go.a.2\""))
	if err == nil || !strings.Contains(err.Error(), "pin.json:5: skip 2 must be an object") {
		t.Errorf("an odd skip: %v, want line 5", err)
	}
}
