package project_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func TestARenderedPinIsReadAsTheSamePin(t *testing.T) {
	t.Parallel()
	hash := "t2:" + "ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12"
	for name, pin := range map[string]model.Pin{
		"a folder of the repository": {Rulebook: "base", Source: "rulebook", Parts: []string{"go"}, Format: 1},
		"a release":                  {Rulebook: "base", Source: "/books/base", Parts: []string{"go", "web"}, Format: 2, Version: "1.3.0", ContentHash: hash},
		"a release with kinds":       {Rulebook: "base", Source: "https://example.org/base.git", Parts: []string{"go"}, Format: 3, Version: "1.3.0", ContentHash: hash, Kinds: []string{"cli", "web-app"}},
	} {
		got, err := project.ParsePin(pinNames(t), pinFile, project.RenderPin(pin))
		if err != nil || !reflect.DeepEqual(got, pin) {
			t.Errorf("%s: ParsePin(RenderPin(%+v)) = %+v, %v; want the same pin", name, pin, got, err)
		}
	}
}

func TestAPinWithNoFormatIsWrittenInTheLowestFormatThatHoldsItsKeys(t *testing.T) {
	t.Parallel()
	hash := "t2:" + "ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12cd34ef56ab12"
	for want, pin := range map[int]model.Pin{
		1: {Rulebook: "base", Source: "rulebook", Parts: []string{"go"}},
		2: {Rulebook: "base", Source: "/books/base", Parts: []string{"go"}, Version: "1.3.0", ContentHash: hash},
		3: {Rulebook: "base", Source: "/books/base", Parts: []string{"go"}, Version: "1.3.0", ContentHash: hash, Kinds: []string{"cli"}},
	} {
		got, err := project.ParsePin(pinNames(t), pinFile, project.RenderPin(pin))
		if err != nil || got.Format != want {
			t.Errorf("a pin of format %d was written as %+v, %v", want, got, err)
		}
	}
}
