package coreapi

import (
	"context"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func TestALinkedFolderIsNamedAsNotChecked(t *testing.T) {
	t.Parallel()
	const inner = "links: inner is a link to a folder, so nothing is checked by a path through it"
	const out = "links: out is a link that leads out of the project, so nothing behind it is checked"
	const untracked = "links: untracked is a link to a folder, so nothing is checked by a path through it"
	for name, c := range map[string]struct {
		git  bool
		want []string
	}{
		"git":    {true, []string{inner, out}},
		"no git": {false, []string{inner, out, untracked, walkedLinksRow}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			files := map[string]string{"src/a.go": "package src\n"}
			root := w.Seed("proj", files)
			tracked := map[string]string{"inner": "src", "out": "../elsewhere", "one": "src/a.go", "gone": "nothing"}
			w.SeedRepo(root, porttest.Repo{Index: files, IndexLinks: tracked})
			// the fake's view of the files lists no link, so the listing is given apart
			listing := fstest.MapFS{"src/a.go": {}}
			for p, target := range map[string]string{"inner": "src", "out": "../elsewhere", "one": "src/a.go", "gone": "nothing", "untracked": "src", "node_modules/dep": "../src", ".git/dep": "../src"} {
				w.Link(root, p, target)
				listing[p] = &fstest.MapFile{Mode: fs.ModeSymlink}
			}
			var open func() (port.History, error)
			if c.git {
				open = func() (port.History, error) { return w.Ports().History, nil }
			}
			var rows []string
			for _, n := range linkedFolderRows(context.Background(), w.Ports().Tree, listing, project.Loaded{Root: root}, open) {
				rows = append(rows, n.Msg)
			}
			if !slices.Equal(rows, c.want) {
				t.Errorf("rows = %q; want %q", rows, c.want)
			}
		})
	}
}
