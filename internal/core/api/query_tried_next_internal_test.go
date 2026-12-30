package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheNextCommandOfATriedQueryIsHiddenByItsFolder: the command repeats the
// folder, so one whose path holds a listed name or a login is given in words.
// Risk: a listed name printed in the next command, which the first line masks.
func TestTheNextCommandOfATriedQueryIsHiddenByItsFolder(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		folder string
		want   bool
	}{
		"no folder tried": {}, "a plain folder": {folder: "book"},
		"a listed name in its path": {"../zorbquux/book", true}, "a login in it": {"https://someone:pw@host.example/book", true},
	} {
		cut := model.QueryCut{}
		if holdNext(names, model.QueryAsk{SQL: "SELECT 1"}, &cut, c.folder); cut.NextHidden != c.want {
			t.Errorf("%s: the next command is hidden = %v, want %v", name, cut.NextHidden, c.want)
		}
	}
}
