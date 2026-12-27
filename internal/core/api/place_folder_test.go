package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFileInAFolderOfAToolsFolderIsReadFileByFile: a placed file may lie below
// its tool's folder, beside one of the project's. Risk: the folder of gragas's
// own file is said to be unread, and the project's file in it is never named.
func TestAFileInAFolderOfAToolsFolderIsReadFileByFile(t *testing.T) {
	t.Parallel()
	const built, mine = ".gragas/presets/standin/sub/built.conf", ".gragas/presets/standin/sub/mine.conf"
	w := porttest.NewWorld(t)
	root := w.Seed("/project", map[string]string{built: "a\n", mine: "b\n"})
	files := []project.PlaceFile{{Tool: "standin", Name: "sub/built.conf"}}

	o := ownSettings{tree: w.Ports().Tree, root: root, say: asIs}
	to := toPlace{files: files}
	if err := o.noteUnread("standin", nil, nil, &to); err != nil {
		t.Fatal(err)
	}
	if want := mine + " is not read: the plugin of standin " + readsNoOwn; !slices.Equal(to.notes, []string{want}) {
		t.Errorf("init says %q, want %q", to.notes, want)
	}

	repo, err := o.tree.FS(o.root)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := keptBelow(repo, "")
	if err != nil || !slices.Equal(kept, []string{built, mine}) {
		t.Errorf("kept %q, %v; want the two files", kept, err)
	}
	c := placedCheck{from: toPlace{files: files}, l: project.Loaded{Records: project.Records{Lock: &model.LockRecord{}}}}
	if got := c.beside(built); got != "" {
		t.Errorf("check says of the placed file %q", got)
	}
	if got := c.beside(mine); got == "" {
		t.Errorf("check says nothing of %s", mine)
	}
}
