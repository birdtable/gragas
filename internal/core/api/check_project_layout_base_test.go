package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func TestAFileSetTakenOutOrLoosenedSinceTheMergeBaseIsAFinding(t *testing.T) {
	t.Parallel()
	const file = ".gragas/layout.json"
	base := `{"format":1,"sets":[{"holds":["README.md","doc"],"in":"pkg/*","only":true,"rule":"go.errors.1"}]}` + "\n"
	set := func(only bool, holds ...string) *model.ProjectLayout {
		return &model.ProjectLayout{Format: 1, Sets: []model.FolderSet{{Rule: "go.errors.1", In: "pkg/*", Holds: holds, Only: only}}}
	}
	for claim, c := range map[string]struct {
		now  *model.ProjectLayout
		want string
	}{
		"the same set is no finding":      {set(true, "README.md", "doc"), ""},
		"a name more is no finding":       {set(true, "README.md", "doc", "x"), ""},
		"the file taken out is a finding": {nil, "is gone"},
		"a name taken out is a finding":   {set(true, "README.md"), "no longer holds doc"},
		"only dropped is a finding":       {set(false, "README.md", "doc"), "no longer says only"},
	} {
		files := map[string]string{"a.go": "package p\n"}
		w, l := projectOf(t, layoutRule(`[]`), files, "go")
		l.Records.Layout = c.now
		w.SeedRepo(l.Root, porttest.Repo{Index: files,
			Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
			Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{file: base}}}})
		w.SeedOutside("/names", "zorbquux\n")
		a := asked()
		a.BaseRef, a.Files.Layout = "origin/main", file
		a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
		got, err := checkIn(t, w, l, a)
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, f := range got.Findings {
			if f.File == file {
				said = append(said, f.Msg)
			}
		}
		ok := len(said) == 0
		if c.want != "" {
			ok = len(said) == 1 && strings.HasSuffix(said[0], c.want)
		}
		if !ok || slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "loosened") }) {
			t.Errorf("%s: %q %+v", claim, said, got.NotChecked)
		}
	}
}
