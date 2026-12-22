package root

import (
	"github.com/birdtable/gragas/internal/model"
	"slices"
	"strings"
	"testing"
)

// TestThePickerSaysOnAndOffInWordsAndNumbersDownTheLayers: every part has its
// number, counted from 1 across the layers, its mark and the word for it, and
// the base part says it is always on, so the picker reads the same without
// colour (cli.environment.7).
// Planted failure: a line with a mark and no word, or numbers that restart in
// a layer.
func TestThePickerSaysOnAndOffInWordsAndNumbersDownTheLayers(t *testing.T) {
	t.Parallel()
	got := pickerLines([]model.LayerChoice{
		{Slug: "base", Name: "Base", Parts: []model.PartChoice{{Slug: "std", Name: "Standard", On: true, Always: true}}},
		{Slug: "stack", Parts: []model.PartChoice{{Slug: "go", On: true}, {Slug: "web"}}},
	})
	want := []string{
		"Layer Base",
		"  1. [x] std: on, always (Standard)",
		"Layer stack",
		"  2. [x] go: on",
		"  3. [ ] web: off",
	}
	if !slices.Equal(got, want) {
		t.Errorf("picker =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestAnAnswerOfNumbersIsReadAndAWordThatIsNoneIsNamed: numbers split by
// commas or spaces are read, and the first word that is not one is named.
// Planted failure: a word read as zero.
func TestAnAnswerOfNumbersIsReadAndAWordThatIsNoneIsNamed(t *testing.T) {
	t.Parallel()
	if got, bad := numbersOf("2, 3 5"); bad != "" || !slices.Equal(got, []int{2, 3, 5}) {
		t.Errorf("numbers = %v, bad %q", got, bad)
	}
	if _, bad := numbersOf("https://someone:made,up@host.example"); bad != "(not shown)" {
		t.Errorf("an answer cut in a login is repeated as %q", bad)
	}
	if _, bad := numbersOf("2, go"); bad != "go" {
		t.Errorf("bad = %q, want go", bad)
	}
}
