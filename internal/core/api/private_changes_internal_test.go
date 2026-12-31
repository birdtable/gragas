package coreapi

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: the plan of an upgrade prints what a changelog of a private
// rulebook names beside a rule's id: a review question, which may be one word,
// or an entity of another shape, which is free text.
func TestAPrivateChangelogsEntityNamesNoMoreThanARuleAndItsTool(t *testing.T) {
	t.Parallel()
	entry := func(entity string) model.ChangelogEntry {
		return model.ChangelogEntry{Release: "1.2.0", Entity: entity, Change: model.ChangeChanged}
	}
	log := &model.Changelog{Releases: []model.ChangelogRelease{{Version: "1.2.0"}}}
	for _, entity := range []string{
		"std.errors.1", "house:std.errors.2",
		"std.errors.1: lint source no-console", "std.errors.1: review source Idempotent?", "std.errors.1: review source Is it so?",
		"std.errors.1:  source Idempotent?",
		"std.errors.1: Read it? file k", "preset: lint source no-console", "Idempotent", "Secret words:std.errors.3",
	} {
		log.Releases[0].Entries = append(log.Releases[0].Entries, entry(entity))
	}
	log.Releases[0].Entries[0].Sentence, log.Releases[0].Entries[0].ConsumerAction = "s", "c"
	holdChangeWords(log)
	want := []model.ChangelogEntry{
		entry("std.errors.1"), entry("house:std.errors.2"),
		entry("std.errors.1: lint source"), entry("std.errors.1: review source"), entry("std.errors.1:  source"),
		entry(model.HeldText),
	}
	if got := log.Releases[0].Entries; !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}
