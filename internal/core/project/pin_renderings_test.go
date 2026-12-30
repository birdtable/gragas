package project_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestPinReadsAndWritesNotOurRenderings: the folders are read in the pin's
// order and written back; an empty list names none.
// Risk: init or upgrade writes a pin without them, and check judges them again.
func TestPinReadsAndWritesNotOurRenderings(t *testing.T) {
	t.Parallel()
	entry := func(folder string) map[string]any { return map[string]any{"folder": folder} }
	why := map[string]any{"folder": ".seeds/export", "reason": "test data"}
	for _, c := range []struct {
		doc  string
		want []model.NotOurRendering
	}{
		{with(t), nil},
		{with(t, "not_our_renderings", []any{}), nil},
		{with(t, "not_our_renderings", []any{entry("contract/fixture"), why}), []model.NotOurRendering{{Folder: "contract/fixture"}, {Folder: ".seeds/export", Reason: "test data"}}},
	} {
		pin, err := project.ParsePin(pinNames(t), pinFile, []byte(c.doc))
		if err != nil || !slices.Equal(pin.NotOurRenderings, c.want) {
			t.Fatalf("ParsePin of %q = %v, %v; want %v", c.doc, pin.NotOurRenderings, err, c.want)
		}
		again, err := project.ParsePin(pinNames(t), pinFile, []byte(rendered(t, pin)))
		if err != nil || !slices.Equal(again.NotOurRenderings, c.want) {
			t.Errorf("ParsePin of the written pin of %q = %v, %v; want %v", c.doc, again.NotOurRenderings, err, c.want)
		}
		base, err := project.PinNotOurRenderings([]byte(c.doc))
		if err != nil || !slices.Equal(base, c.want) {
			t.Errorf("PinNotOurRenderings of %q = %v, %v; want %v", c.doc, base, err, c.want)
		}
	}
}

// TestPinRefusesWhatNamesNoFolderToLeaveOut: the project's root, a way out of
// it and a pattern are refused, as is an entry that is no folder with at most a
// reason.
// Risk: one word of the key switches the check of every export off.
func TestPinRefusesWhatNamesNoFolderToLeaveOut(t *testing.T) {
	t.Parallel()
	entries := func(all ...any) string { return with(t, "not_our_renderings", all) }
	const folderOf = pinFile + ":1: the folder of entry 1 of not_our_renderings is not a folder of the project below its root: name it whole, relative and slash-separated, with no pattern, no . or .. step, no space at either end and no control character"
	for _, folder := range []any{".", "", "/abs", "..", "../out", "a/../..", "a/", "./a", "a/*", "a?", "a" + string(rune(0x5c)) + "b", "c:a", " a", "a\n", 1, nil} {
		refused(t, entries(map[string]any{"folder": folder}), folderOf)
	}
	for _, why := range []any{"", " ", "a\nb", 1, nil} {
		refused(t, entries(map[string]any{"folder": "a", "reason": why}), pinFile+":1: the reason of entry 1 of not_our_renderings is not one line of text: write it, or take it out")
	}
	refused(t, entries("contract"), pinFile+":1: entry 1 of not_our_renderings must be an object that holds folder, and may hold reason, and it is a string")
	refused(t, entries(map[string]any{"folder": "a", "until": "2030-01-01"}), pinFile+":1: until is not a member of an entry of not_our_renderings, which holds folder, and may hold reason")
	refused(t, with(t, "not_our_renderings", "contract"), pinFile+":1: not_our_renderings must be a list of folders, and it is a string")
	refused(t, with(t, "not_our_renderings", nil), pinFile+":1: not_our_renderings must be a list of folders, and it is null")
	refused(t, entries(map[string]any{"folder": "a"}, map[string]any{"folder": "a"}), pinFile+":1: not_our_renderings names the folder of entry 2 twice")
}
