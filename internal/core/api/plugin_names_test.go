package coreapi

import (
	"context"
	"slices"
	"strconv"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

type quietRunner struct{ port.StepRunner }

func (quietRunner) Run(context.Context, int, int, plugin.Step) (plugin.Result, error) {
	return plugin.Result{Files: []plugin.File{{Path: "not.ts"}}}, nil
}

// namesRead is a read of names alone over a project with those files, the
// config's folder being pkg, and the scratch folder's tree afterwards.
func namesRead(t *testing.T, files map[string]string, tracked []string, seeded map[string]string) (plugin.Result, port.Tree) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", files)
	index := map[string]string{}
	for _, f := range tracked {
		index[f] = files[f]
	}
	w.Track(root, tracked...)
	w.SeedRepo(root, porttest.Repo{Index: index})
	w.Seed("/scratch", seeded)
	ports := w.Ports()
	c := closing{StepRunner: quietRunner{}, tree: ports.Tree, writer: ports.Writer, root: root, dir: "pkg", scratch: "/scratch",
		history: func() (port.History, error) { return ports.History, nil }}
	res, err := c.Run(t.Context(), 1, 1, plugin.Step{Read: &plugin.Read{Glob: "**/*.ts", Names: new(true)}})
	if err != nil {
		t.Fatal(err)
	}
	return res, ports.Tree
}

// TestAReadOfNamesPlacesEmptyFilesAndCopiesNoContent: each tracked file of
// the config's folder that the glob matches is an empty file at its path. An
// untracked one and one outside the folder have no file, a file the scratch
// folder holds stays as it is, and no content is in the result.
// Planted: the mirror run for a read of names (the content line red).
func TestAReadOfNamesPlacesEmptyFilesAndCopiesNoContent(t *testing.T) {
	t.Parallel()
	res, tree := namesRead(t, map[string]string{
		"pkg/b.ts": "secret b", "pkg/a/a.ts": "secret a", "pkg/kept.ts": "from the project",
		"pkg/untracked.ts": "x", "outside.ts": "x", "pkg/c.js": "x",
	}, []string{"pkg/b.ts", "pkg/a/a.ts", "pkg/kept.ts", "outside.ts", "pkg/c.js"}, map[string]string{"kept.ts": "a config"})
	if want := []string{"a/a.ts", "b.ts", "kept.ts"}; !slices.Equal(res.Paths, want) || len(res.Files) != 0 || res.LeftOut != nil {
		t.Errorf("result = paths %q, %d files, left out %v, want %q and nothing else", res.Paths, len(res.Files), res.LeftOut, want)
	}
	for name, want := range map[string]string{"a/a.ts": "", "b.ts": "", "kept.ts": "a config"} {
		if got, err := tree.Read(model.Root("/scratch"), name); err != nil || string(got) != want {
			t.Errorf("%s in scratch = %q, %v, want %q", name, got, err, want)
		}
	}
	for _, name := range []string{"untracked.ts", "c.js", "outside.ts"} {
		if _, err := tree.Read(model.Root("/scratch"), name); err == nil {
			t.Errorf("%s is in the scratch folder", name)
		}
	}
}

// TestAReadOfNamesSaysWhatItLeftOut: past the cap, the result says how many
// paths are not in it and in how many folders they lie.
func TestAReadOfNamesSaysWhatItLeftOut(t *testing.T) {
	t.Parallel()
	files := map[string]string{"pkg/y/1.ts": "", "pkg/z/1.ts": "", "pkg/z/2.ts": ""}
	for i := range plugin.MaxNames {
		files["pkg/a/"+strconv.Itoa(i)+".ts"] = ""
	}
	var tracked []string
	for f := range files {
		tracked = append(tracked, f)
	}
	res, _ := namesRead(t, files, tracked, nil)
	if len(res.Paths) != plugin.MaxNames || res.LeftOut == nil || *res.LeftOut != (plugin.LeftOut{Paths: 3, Folders: 2}) {
		t.Errorf("%d paths, left out %v, want %d and 3 paths in 2 folders", len(res.Paths), res.LeftOut, plugin.MaxNames)
	}
}
