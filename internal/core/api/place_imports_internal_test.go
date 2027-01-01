package coreapi

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFoldersImportIsReadFromTheNearestModule: a folder's import path is the
// module of the go.mod at or above it, the repository's root the highest, and
// the folder's way below it. A folder with no module, or with one of its own
// below it, is refused by name.
//
// Risk: a rule about imports names a path no package has, and holds nothing.
func TestAFoldersImportIsReadFromTheNearestModule(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", map[string]string{
		"svc/go.mod": "", "svc/api/x.go": "", "svc/own/go.mod": "", "svc/own/sub/x.go": "", "loose/x.go": "", "over/in/go.mod": "",
	})
	w.SeedModule(root, "svc/go.mod", "example.com/svc")
	w.SeedModule(root, "svc/own/go.mod", "example.com/own")
	for name, c := range map[string]struct{ project, folder, want, refused string }{
		"above":            {"svc", "api", "example.com/svc/api", ""},
		"at":               {"", "svc/own", "example.com/own", ""},
		"nearest":          {"svc", "own/sub", "example.com/own/sub", ""},
		"a module below":   {"", "svc", "", "svc/own is a module of its own below svc"},
		"one further down": {"", "over", "", "over/in is a module of its own below over"},
		"no module":        {"", "loose", "", "no go.mod at or above loose names its module"},
	} {
		got, err := standingAt(w.Ports().Dependencies, w.Ports().Tree, root, c.project).imports(c.folder)
		if got != c.want || (c.refused == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.refused) {
			t.Errorf("%s: %q, %v; want %q, refused %q", name, got, err, c.want, c.refused)
		}
	}
	w.Seed("/proj", map[string]string{"go.mod": "", "loose/x.go": ""})
	w.SeedModule(root, "go.mod", "example.com/top")
	if got, err := standingAt(w.Ports().Dependencies, w.Ports().Tree, root, "").imports("loose"); got != "example.com/top/loose" || err != nil {
		t.Errorf("below the root's module: %q, %v", got, err)
	}
	if standingAt(nil, w.Ports().Tree, root, "svc").imports != nil {
		t.Error("an import is read where nothing reads a manifest")
	}
}

// importingBook is a rulebook with one entry that fills a place as imports.
func importingBook() model.Book {
	return model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{{ID: "views", Shape: "paths", Example: `["a/**"]`}}},
		Rules: []model.Rule{{ID: "go.a.1", Status: model.Active, Bindings: []model.Binding{{
			Tool: "golangci-lint", Target: model.TargetType(plugin.TargetSource), Key: "depguard", Severity: model.SeverityError,
			Options: map[string]any{"deny": []any{nil}}, Fills: map[string]any{"/deny/0": "views|imports"},
		}}}},
	}
}

// TestAReleaseIsProvedWithAStandInModule: with no project there is no module,
// and the examples are filled all the same.
func TestAReleaseIsProvedWithAStandInModule(t *testing.T) {
	t.Parallel()
	if err := checkFills(importingBook()); err != nil {
		t.Fatal(err)
	}
	got, err := exampled(importingBook())
	if err != nil {
		t.Fatal(err)
	}
	if said := fmt.Sprint(got.Rules[0].Bindings[0].Options); !strings.Contains(said, exampleModule+"/a$ "+exampleModule+"/a/") {
		t.Errorf("filled %s", said)
	}
}

// TestABuildAndItsComparisonReadTheProjectsModule: the entries a build is
// given, and those check compares a project's own file with, name the
// project's module, and never the stand-in.
func TestABuildAndItsComparisonReadTheProjectsModule(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", nil)
	modules := placedIn{imports: func(folder string) (string, error) { return "example.com/mine/" + folder, nil }}
	pinned := map[string]any{"views": []any{"ui/**"}}
	const want = "example.com/mine/ui$ example.com/mine/ui/"
	m := plugin.Tool{Tool: "golangci-lint", Targets: []plugin.Target{plugin.TargetSource}}

	built, _, err := completedWith(context.Background(), noPlugins{}, root, projectBooked{book: importingBook(), pinned: pinned, modules: modules}, m)
	if err != nil || len(built) != 1 || !strings.Contains(fmt.Sprint(built[0].Binding.Options), want) {
		t.Errorf("the build is given %v, %v", built, err)
	}
	c := placedCheck{read: &pinnedRelease{whole: model.Whole(importingBook())}, modules: modules, from: toPlace{targets: map[string][]plugin.Target{m.Tool: m.Targets}},
		units: []unit{{dir: ".", scope: project.Scope{Parts: []string{"go"}}}}}
	c.l.Pin.Places = pinned
	c.ask.Plugins.Plugins, c.ask.Plugins.Root = noPlugins{}, root
	req, _, err := c.compareRequest(t.Context(), m.Tool, nil, nil)
	if err != nil || !strings.Contains(fmt.Sprint(req.Packages), "example.com/mine/ui") {
		t.Errorf("compare is handed %+v, %v", req.Packages, err)
	}
	by := pluginTools{book: importingBook(), pinned: pinned, modules: modules}
	fill, _ := by.placeFillOf(context.Background(), AuditPlugins{}, &pinnedRelease{})
	if got, err := fill.places["views"].Import("ui"); got != "example.com/mine/ui" || err != nil {
		t.Errorf("the release's side reads %q, %v", got, err)
	}
}

// TestAnExcludedFolderIsSaidBelowTheProjectsOwn: what is built and what check
// compares name the folder from the repository's root, below the project's. A
// proof's example has no project, and its copy is read from the run's own
// folder.
func TestAnExcludedFolderIsSaidBelowTheProjectsOwn(t *testing.T) {
	t.Parallel()
	book := importingBook()
	book.Vocabulary.Places[0].Exempts = true
	book.Rules[0].Bindings[0].Options = map[string]any{"files": []any{"$all", nil}}
	book.Rules[0].Bindings[0].Fills = map[string]any{"/files/1": "!views|base-path"}
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", nil)
	in := placedIn{folder: "svc"}
	pinned := map[string]any{"views": []any{"ui/**"}}
	const want = "$all !${base-path}/svc/ui/**"
	m := plugin.Tool{Tool: "golangci-lint", Targets: []plugin.Target{plugin.TargetSource}}

	built, _, err := completedWith(context.Background(), noPlugins{}, root, projectBooked{book: book, pinned: pinned, modules: in}, m)
	if err != nil || len(built) != 1 || !strings.Contains(fmt.Sprint(built[0].Binding.Options), want) {
		t.Errorf("the build is given %v, %v", built, err)
	}
	c := placedCheck{read: &pinnedRelease{whole: model.Whole(book)}, modules: in, from: toPlace{targets: map[string][]plugin.Target{m.Tool: m.Targets}},
		units: []unit{{dir: ".", scope: project.Scope{Parts: []string{"go"}}}}}
	c.l.Pin.Places = pinned
	c.ask.Plugins.Plugins, c.ask.Plugins.Root = noPlugins{}, root
	req, _, err := c.compareRequest(t.Context(), m.Tool, nil, nil)
	if err != nil || !strings.Contains(fmt.Sprint(req.Packages), want) {
		t.Errorf("compare is handed %+v, %v", req.Packages, err)
	}
	got, err := exampled(book)
	if err != nil {
		t.Fatal(err)
	}
	if said := fmt.Sprint(got.Rules[0].Bindings[0].Options); !strings.Contains(said, "$all !${base-path}/a/**") {
		t.Errorf("the example is filled %s", said)
	}
}

// TestAnExcludedPlaceIsExplainedByItsName: the places a rule takes are named
// without the marks of its line.
func TestAnExcludedPlaceIsExplainedByItsName(t *testing.T) {
	t.Parallel()
	got := addPlacesOf(nil, model.Binding{Fills: map[string]any{"/a": "!views|base-path", "/b": "views|files"}})
	if !slices.Equal(got, []string{"views"}) {
		t.Errorf("takes %v", got)
	}
}
