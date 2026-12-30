package coreapi_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// emptyList is a list with no name in it.
type emptyList struct{ quietList }

func (emptyList) Len() int { return 0 }

// denied is a work tree in which one file is there and cannot be read.
type denied struct {
	in   fs.ReadFileFS
	path string
}

func (d denied) Open(name string) (fs.File, error) {
	if name == d.path {
		return nil, fs.ErrPermission
	}
	return d.in.Open(name)
}

func (d denied) ReadFile(name string) ([]byte, error) {
	if name == d.path {
		return nil, fs.ErrPermission
	}
	return d.in.ReadFile(name)
}

// TestAFileNotReadEndsNotReadyOnlyWhereTheNamesCheckCouldHaveJudgedIt: under a
// must rule on names, a file past the cap or one that cannot be read leaves the
// run not ready where there is a list to hold it to. With no list, or an empty
// one, the check is not made at all, and a file deleted and not staged holds no
// name. Risk: a run that ends not ready with no step that would change it.
func TestAFileNotReadEndsNotReadyOnlyWhereTheNamesCheckCouldHaveJudgedIt(t *testing.T) {
	t.Parallel()
	big := map[string]string{"big.txt": strings.Repeat("a", coreapi.MaxRead+1)}
	small := map[string]string{"a.txt": "a"}
	for _, c := range []struct {
		name  string
		files map[string]string
		list  coreapi.NameList
		work  func(coreapi.RepoAudit) fs.ReadFileFS
		want  bool
	}{
		{"past the cap, no list", big, nil, nil, false},
		{"past the cap, an empty list", big, emptyList{}, nil, false},
		{"past the cap, a list", big, quietList{}, nil, true},
		{"deleted and not staged", small, quietList{}, func(coreapi.RepoAudit) fs.ReadFileFS { return fstest.MapFS{} }, false},
		{"there and not readable", small, quietList{}, func(a coreapi.RepoAudit) fs.ReadFileFS { return denied{a.Src, "a.txt"} }, true},
	} {
		a := trackedAudit(t, c.files, nil)
		a.Names, a.Rules, a.Must = c.list, map[string]string{audit.KeyNames: "t.names"}, []string{audit.KeyNames}
		if c.work != nil {
			a.Src = c.work(a)
		}
		p := repoCheck(coreapi.CheckRepo(context.Background(), a))
		if got := p.Word() == model.NotReady; got != c.want {
			t.Errorf("%s: ends %q with %+v", c.name, p.Word(), p.NotChecked)
		}
	}
}

// TestAScriptCheckNobodyCanEndIsCounted: a script check left open for a reason
// nobody in the project can end leaves the ending as it is and counts the rule
// as not judged. Risk: a project that ends not ready for good.
func TestAScriptCheckNobodyCanEndIsCounted(t *testing.T) {
	t.Parallel()
	a := scriptAsk(t)
	a.Must, a.TaskFiles = []string{audit.KeyScripts}, nil
	p := repoCheck(coreapi.CheckRepo(context.Background(), a))
	if p.Word() == model.NotReady || p.NotJudged() != 1 {
		t.Errorf("ends %q, %d not judged: %+v", p.Word(), p.NotJudged(), p.NotChecked)
	}
}

// TestARowThatHasACauseKeepsIt: the Next line is read from the cause, so the
// repository checks give one only to a row that has none.
func TestARowThatHasACauseKeepsIt(t *testing.T) {
	t.Parallel()
	got := coreapi.RepoFindings{}.AddTo(model.ProjectCheck{NotChecked: []model.NotChecked{
		{Tool: "a", Cause: model.CauseBuild}, {Tool: "b", Cause: model.CausePlaced}, {Tool: "c"},
	}})
	for i, want := range []model.GateCause{model.CauseBuild, model.CausePlaced, model.CauseTool} {
		if got.NotChecked[i].Cause != want {
			t.Errorf("row %d has cause %q, want %q", i, got.NotChecked[i].Cause, want)
		}
	}
}
