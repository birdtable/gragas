package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestConsumerActionsAreTheReleasesAfterTheLocksUpToThePins: an entry of the
// lock's release or before, or after the pin's, is not the move's; one
// without an action is not shown. Risk: an action already taken asked again,
// or one of a release not applied shown as owed.
func TestConsumerActionsAreTheReleasesAfterTheLocksUpToThePins(t *testing.T) {
	t.Parallel()
	entries := []model.ChangelogEntry{
		{Release: "1.2.0", Entity: "go.wrap.1", Change: model.ChangeChanged, ConsumerAction: "already done"},
		{Release: "1.2.1", Entity: "go.wrap.1", Change: model.ChangeChanged, ConsumerAction: "rename the waiver", Remedy: "gragas waive", Diff: "https://example.test/d"},
		{Release: "1.3.0", Entity: "go.tight.5", Change: model.ChangeTightened},
		{Release: "1.3.0", Entity: "go.old.2", Change: model.ChangeRetired, ConsumerAction: "move to go.new.8"},
		{Release: "1.4.0", Entity: "go.new.8", Change: model.ChangeChanged, ConsumerAction: "not yet"},
	}
	got := consumerActions(entries, "1.2.0", "1.3.0")
	want := []string{
		"1.2.1 go.wrap.1 changed: rename the waiver; remedy: gragas waive; diff: https://example.test/d",
		"1.3.0 go.old.2 retired: move to go.new.8",
	}
	if !slices.Equal(got, want) {
		t.Errorf("consumer actions =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
