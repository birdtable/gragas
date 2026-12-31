package coreapi_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestInitInAFolderComparesWithTheGlobsItBuilds: a project in svc/ and a rule
// whose glob is src/**, for a tool that counts from the repository. Risk: init
// lists and records the weaker lines of other files than its built file names.
func TestInitInAFolderComparesWithTheGlobsItBuilds(t *testing.T) {
	t.Parallel()
	shipped, err := os.ReadFile("../../host/assets/audit/readers.json")
	if err != nil {
		t.Fatal(err)
	}
	const at = `"folders": {`
	if !strings.Contains(string(shipped), at) {
		t.Fatal("the plant is not in the readers file")
	}
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	w, _, f := projectInitWorldOf(t, tree, "")
	assets := realContractSchemas(t)
	assets[coreapi.ReadersFile] = strings.Replace(string(shipped), at, at+`"standin": "repository",`, 1)
	w.SeedAssets(assets)
	w.Seed("/repo", map[string]string{".git": "gitdir: elsewhere\n"})
	root := w.Seed("/repo/svc", map[string]string{ownAt: ownThree})
	p := comparingBound(w, root)
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Rules = append(book.Rules, model.Rule{ID: "base.errors.9", Status: model.Active, Strength: model.Must, Scope: &model.RuleScope{Paths: []string{"src/**"}},
			Bindings: []model.Binding{{Tool: "standin", Target: "source", Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: map[string]any{}, Options: map[string]any{}}}})
		return book, ok
	})
	var built, compared []string
	globs := func(packages []plugin.BuildPackage) (out []string) {
		for _, pkg := range packages {
			for _, e := range pkg.Entries {
				out = append(out, e.Files...)
			}
		}
		return out
	}
	build, compare := p.OnBuild, p.OnCompare
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		built = globs(in.Packages)
		return build(in)
	}
	p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
		compared = globs(in.Packages)
		return compare(in)
	}
	servedBy(w, root, "other", "1.0.0", "other")
	approvesShipped(w, tree)
	ch := newProjectInit(t, w, root, f, true)
	asksAfterThePlan(t, ch)
	out := ch.Apply(t.Context(), "")
	want := []string{"svc/src/**"}
	if !slices.Equal(built, want) || !slices.Equal(compared, want) {
		t.Errorf("%s %+v: built %q, compared %q, want %q", out.Word, out.Refusal, built, compared, want)
	}
	if record, _ := w.File(root, weakerFile); !strings.Contains(record, "base.errors.9") {
		t.Errorf("the record holds %q", record)
	}
}
