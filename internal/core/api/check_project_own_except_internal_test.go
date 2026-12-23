package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestEntriesThatDifferOnlyInTheirExceptionsAreNotOne: the project's entry
// with a path turned off is not the release's entry without it. Risk: an
// override the project added to a file of its own is listed nowhere.
func TestEntriesThatDifferOnlyInTheirExceptionsAreNotOne(t *testing.T) {
	t.Parallel()
	off := false
	plain := plugin.Entry{Key: "k", On: true}
	excepted := plugin.Entry{Key: "k", On: true, Except: []plugin.Except{{Files: []string{"**"}, On: &off}}}
	none := plugin.Entry{Key: "k", On: true, Except: []plugin.Except{}}
	if sameEntry(plain, excepted) || !sameEntry(plain, none) || !sameEntry(excepted, excepted) {
		t.Error("an entry is told from another by its exceptions, and none is as an empty list")
	}
}
