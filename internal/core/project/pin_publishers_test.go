package project_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// manyPublishers is n publishers' names in byte order.
func manyPublishers(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("oak-%02d", i)
	}
	return out
}

// TestPinReadsThePublishersItNames: a pin of a release reads each publisher it
// names, up to 64, and what is written of it reads back the same; an empty list is
// written as none.
// Risk: a yes to a publisher is lost, or a pin gragas writes is refused.
func TestPinReadsThePublishersItNames(t *testing.T) {
	t.Parallel()
	for _, names := range [][]string{{"@oak"}, {"@oak", "_ash", "birch.2"}, manyPublishers(64)} {
		doc := line(t, release3Base(), "publishers", names)
		pin, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
		if err != nil || !slices.Equal(pin.Publishers, names) {
			t.Fatalf("ParsePin of %q = %q, %v; want the publishers %q", doc, pin.Publishers, err, names)
		}
		got := rendered(t, pin)
		if again, err := project.ParsePin(pinNames(t), pinFile, []byte(got)); err != nil || !reflect.DeepEqual(again, pin) {
			t.Errorf("RenderPin of the pin read from\n%q =\n%q, which reads as %+v, %v", doc, got, again, err)
		}
	}
	none := rendered(t, model.Pin{Rulebook: "r", Source: ".", Tags: []string{"part:base"}, Publishers: []string{}})
	if strings.Contains(none, "publishers") {
		t.Errorf("RenderPin of a pin with an empty list = %q, want no publishers member", none)
	}
}

// TestPinRefusesPublishers: a list of another form is refused at its line, and
// a word that is no publisher's name isn't shown.
// Risk: a pin names a publisher in two spellings, or shows what was typed.
func TestPinRefusesPublishers(t *testing.T) {
	t.Parallel()
	const badName = " is not a publisher's name: small letters, digits, dots, underscores and hyphens, after one @ or none, at most 64 characters"
	for name, c := range map[string]struct {
		value any
		want  string
	}{
		"a string":      {"@oak", "publishers must be a list of publishers' names, and it is a string"},
		"null":          {nil, "publishers must be a list of publishers' names, and it is null"},
		"an empty list": {[]string{}, "publishers is empty: take it out, as a pin with none names no publisher"},
		"65 names":      {manyPublishers(65), "publishers names 65, and a pin names at most 64"},
		"a number":      {[]any{"@oak", 3}, "publisher 2" + badName},
		"a login":       {[]string{"quuxsam:zq12pw@host.example"}, "publisher 1" + badName},
		"capitals":      {[]string{"Oak"}, "publisher 1" + badName},
		"65 characters": {[]string{strings.Repeat("a", 65)}, "publisher 1" + badName},
		"one twice":     {[]string{"@oak", "@oak"}, "publishers names @oak after @oak: write each once, in byte order"},
		"out of order":  {[]string{"birch", "@oak"}, "publishers names @oak after birch: write each once, in byte order"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			refused(t, line(t, release3Base(), "publishers", c.value), pinFile+":1: "+c.want)
		})
	}
	refused(t, with(t, "publishers", []string{"@oak"}),
		pinFile+":1: has publishers and no version: they are the publishers of a release's checks, and a folder of the repository has no release; write the version, or take publishers out")
}
