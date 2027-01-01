package coreapi_test

import (
	"fmt"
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

// TestInitInAFolderLetsTheProjectsOwnFolderGo: a project in svc/ whose pin
// names a place, and a rule that excludes it by its folder. Risk: init writes
// the repository's folder of that name as let go, and the project's is red.
func TestInitInAFolderLetsTheProjectsOwnFolderGo(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	w, _, f := projectInitWorldOf(t, tree, "")
	w.SeedAnnotatedRelease(bookFrom, "v0.8.0", "fixture-parent", sourceTree())
	w.Seed("/repo", map[string]string{".git": "gitdir: elsewhere\n"})
	root := w.Seed("/repo/svc", map[string]string{ownAt: ownThree, ".gragas/pin.json": handPinNaming()})
	p := comparingBound(w, root)
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Exempts: true, Line: "where the views lie", Example: `["a/**"]`}}
		book.Rules = append(book.Rules, model.Rule{ID: "base.errors.9", Status: model.Active, Strength: model.Must,
			Bindings: []model.Binding{{Tool: "standin", Target: "source", Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: map[string]any{},
				Options: map[string]any{"files": []any{nil}}, Fills: map[string]any{"/files/0": "!views|base-path"}}}})
		return book, ok
	})
	var built string
	build := p.OnBuild
	p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		for _, pkg := range in.Packages {
			for _, e := range pkg.Entries {
				if o := fmt.Sprint(e.Options); strings.Contains(o, "base-path") || strings.Contains(o, "files") {
					built = o
				}
			}
		}
		return build(in)
	}
	servedBy(w, root, "other", "1.0.0", "other")
	approvesShipped(w, tree)
	ch := newProjectInit(t, w, root, f, true)
	asksAfterThePlan(t, ch)
	out := ch.Apply(t.Context(), "")
	if want := "!${base-path}/svc/a/**"; !strings.Contains(built, want) {
		t.Errorf("%s %+v: built %q, want %q", out.Word, out.Refusal, built, want)
	}
}

// TestInitThatCannotTellItsFolderLetsNoFolderGo: the repository around the
// folder cannot be looked for, and a rule lets a place go from its root. Risk:
// init writes the folder as if the project lay at the root.
func TestInitThatCannotTellItsFolderLetsNoFolderGo(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	shipsPlugin(t, tree, "standin", places, mergesOwn()...)
	w, _, f := projectInitWorldOf(t, tree, "")
	w.SeedAnnotatedRelease(bookFrom, "v0.8.0", "fixture-parent", sourceTree())
	root := w.Seed("/repo/svc", map[string]string{ownAt: ownThree, ".gragas/pin.json": handPinNaming()})
	comparingBound(w, root)
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Exempts: true, Line: "where the views lie", Example: `["a/**"]`}}
		book.Rules = append(book.Rules, model.Rule{ID: "base.errors.9", Status: model.Active, Strength: model.Must,
			Bindings: []model.Binding{{Tool: "standin", Target: "source", Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: map[string]any{},
				Options: map[string]any{"files": []any{nil}}, Fills: map[string]any{"/files/0": "!views|base-path"}}}})
		return book, ok
	})
	servedBy(w, root, "other", "1.0.0", "other")
	approvesShipped(w, tree)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	p := w.Ports()
	p.Tree = blind{p.Tree}
	ch, err := coreapi.InitProject(p, root, f, coreapi.Lines{Command: "c", Applies: "c --apply", Who: "w"}, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	shown, _ := ch.Preview(t.Context())
	out := ch.Apply(t.Context(), "")
	t.Logf("preview %+v; apply %s %+v", shown.Plan, out.Word, out.Refusal)
	if out.Word != model.NotReady || out.Refusal == nil || !strings.Contains(fmt.Sprint(*out.Refusal), "where the project lies in its repository cannot be told") {
		t.Errorf("%s %+v, want not ready for the folder that cannot be told", out.Word, out.Refusal)
	}
	for _, file := range []string{weakerFile, ".gragas/lock.json", ".gragas/state.json"} {
		if have, there := w.File(root, file); there {
			t.Errorf("init wrote %s: %q", file, have)
		}
	}
}
