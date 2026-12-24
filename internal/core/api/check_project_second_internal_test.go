package coreapi

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestAConfigIsLookedForByEachFoldersListing: a name below the project's folder
// is found folder by folder, and a link at it or on the way to it counts,
// unfollowed. Risk: a config behind a link passes, or a look leaves the
// project.
func TestAConfigIsLookedForByEachFoldersListing(t *testing.T) {
	t.Parallel()
	repo := fstest.MapFS{
		"p/a.yml":      {},
		"p/d/b.yml":    {},
		"p/dir/x":      {},
		"p/way":        {Mode: fs.ModeSymlink, Data: []byte("../../elsewhere")},
		"p/dangling":   {Mode: fs.ModeSymlink, Data: []byte("gone")},
		"p/file/under": {},
	}
	for name, want := range map[string]string{
		"a.yml": "a.yml", "d/b.yml": "d/b.yml", "dangling": "dangling", "way/c.yml": "way behind",
		"dir": "", "d/none": "", "none/b.yml": "", "a.yml/b": "",
	} {
		c := &placedCheck{l: project.Loaded{Folder: "p"}}
		got, onWay := c.stands(repo, "standin", name)
		if onWay {
			got += " behind"
		}
		if got != want {
			t.Errorf("%s stops at %q, want %q", name, got, want)
		}
	}
}
