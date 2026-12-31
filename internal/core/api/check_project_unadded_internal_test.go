package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARowOfAnUnaddedPlacedFileNamesTheFolderToAdd: a tool's row that was not
// judged, while a placed file of that tool stands untracked, names the folder
// of the placed files, from the folder the run was started in. A tracked
// file, a file that is gone, a row that ends nothing, a row of another cause
// than the tool's or the placed file's and a row about another untracked file
// are left as they were.
// Risk: a first check that ends not ready and says no way out.
func TestARowOfAnUnaddedPlacedFileNamesTheFolderToAdd(t *testing.T) {
	t.Parallel()
	const lint, fmtr, gone = ".gragas/presets/lint/a.conf", ".gragas/presets/fmt/b.conf", ".gragas/presets/gone/c.conf"
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", map[string]string{"sub/" + lint: "a\n", "sub/" + fmtr: "b\n"})
	var l project.Loaded
	l.Root, l.Folder = root, "sub"
	l.Records.Lock = &model.LockRecord{}
	l.Records.Lock.Head().Version = "1.0.0"
	l.Records.Lock.Tools = []model.LockFile{{Path: lint}, {Path: fmtr}, {Path: gone}}
	rows := []model.NotChecked{
		{Tool: "lint", Bindings: 2, Msg: "lint: no reader"},
		{Tool: "lint", Msg: "lint: no rule"},
		{Tool: "lint", Bindings: 1, Msg: "lint: it is not tracked", Untracked: "sub/" + lint, Cause: model.CausePlaced},
		{Tool: "lint", Bindings: 1, Msg: "lint: install it", Cause: model.CauseBuild},
		{Tool: "lint", Bindings: 1, Msg: "lint: its config is not tracked", Untracked: "lint.json"},
		{Tool: "fmt", Bindings: 1, Msg: "fmt: no reader"},
		{Tool: "gone", Bindings: 1, Msg: "gone: no reader"},
		{Tool: "lint", Bindings: 1, Msg: "lint: named in no file; not judged: a.b.1", Cause: model.CausePlaced},
	}
	run := func(tracked audit.TrackedFiles) []model.NotChecked {
		got := slices.Clone(rows)
		sayUnadded(w.Ports().Tree, l, string(root)+"/sub/deeper", tracked, nil, got)
		return got
	}
	want := slices.Clone(rows)
	want[0].Untracked, want[0].Msg = "../.gragas/presets", "lint: no reader; "+unaddedWhy
	want[2].Untracked = "../.gragas/presets"
	want[7].Untracked, want[7].Msg = "../.gragas/presets", "lint: named in no file; "+unaddedWhy+"; not judged: a.b.1"
	if got := run(audit.TrackedFiles{Known: true, Paths: []string{"sub/" + fmtr}}); !slices.Equal(got, want) {
		t.Errorf("the rows are %+v, want %+v", got, want)
	}
	if got := run(audit.TrackedFiles{}); !slices.Equal(got, rows) {
		t.Errorf("with no history read the rows are %+v, want them as they were", got)
	}
}
