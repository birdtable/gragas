package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// answered is a stand-in whose build answers one of each thing an answer holds.
type answered struct{ port.Plugin }

func (answered) Manifest() plugin.Tool {
	return plugin.Tool{Tool: "standin", ToolVersions: ">=1.0.0", Provides: []plugin.Op{plugin.OpBuild},
		Build: &plugin.ManifestBuild{Names: []string{"*.json"}, Requires: []plugin.RequiredPackage{{Name: "needed"}}}}
}

func (answered) Build(context.Context, plugin.BuildRequest) (plugin.BuildResponse, error) {
	return plugin.BuildResponse{
		Files: []plugin.BuiltFile{{Path: "built.json", Text: "{}\n", Role: plugin.RoleBuilt},
			{Path: "shown.json", Text: "{}\n", Role: plugin.RoleShown}},
		Requires: []plugin.Requirement{{Name: "needed", Rules: []string{"go.a.1"}}},
		Lines:    []plugin.AddLine{{File: "tool.yml", At: "extends", Target: "./.gragas/presets/standin/built.json"}},
		NotDone:  []plugin.NotDone{{Rule: "go.b.1", What: "the value"}},
	}, nil
}

// TestNothingOfABuildsAnswerIsDroppedInSilence. Risk: a plugin asks for a
// package or a line, the plan says nothing of it, and the rule never runs.
func TestNothingOfABuildsAnswerIsDroppedInSilence(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
	var to toPlace
	if err := o.buildTool(t.Context(), answered{}, projectBooked{book: model.Book{}}, &to); err != nil {
		t.Fatal(err)
	}
	if len(to.files) != 1 || to.files[0].Name != "built.json" {
		t.Errorf("the plan places %+v, want the built file alone", to.files)
	}
	if len(to.shown) != 1 || to.shown[0].Name != "shown.json" {
		t.Errorf("the plan places beside %+v, want the second file", to.shown)
	}
	for _, want := range []string{"needed", "tool.yml", "go.b.1"} {
		if !slices.ContainsFunc(to.notes, func(n string) bool { return strings.Contains(n, want) }) {
			t.Errorf("no note names %s: %q", want, to.notes)
		}
	}
}

// changes is a tree whose file at at holds other bytes from its second read on.
type changes struct {
	port.Tree
	at    string
	reads *int
}

func (c changes) Read(root model.Root, p string) ([]byte, error) {
	return c.then(p)(c.Tree.Read(root, p))
}

func (c changes) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	return c.then(p)(c.Tree.ReadWithin(root, p, limit, names))
}

func (c changes) then(p string) func([]byte, error) ([]byte, error) {
	return func(data []byte, err error) ([]byte, error) {
		if p != c.at || err != nil {
			return data, err
		}
		if *c.reads++; *c.reads > 1 {
			data = append(data, "changed\n"...)
		}
		return data, nil
	}
}

// handed is a stand-in that keeps the inputs its build was given.
type handed struct {
	answered
	got *[]plugin.File
}

func (h handed) Manifest() plugin.Tool {
	m := h.answered.Manifest()
	m.Build.Inputs = []string{"in.json"}
	return m
}

func (h handed) Build(ctx context.Context, req plugin.BuildRequest) (plugin.BuildResponse, error) {
	*h.got = req.Inputs
	return h.answered.Build(ctx, req)
}

// TestABuildIsHandedTheBytesThatWereChecked. Risk: a release file changes after
// it was held to the release's list, and the plugin is given what no list holds.
func TestABuildIsHandedTheBytesThatWereChecked(t *testing.T) {
	t.Parallel()
	const at, listed = presetsDir + "/standin/in.json", "{}\n"
	w := porttest.NewWorld(t)
	held := release.Fetched{Root: w.Seed("/release", map[string]string{at: listed}),
		List: release.List{Files: []release.Entry{{Path: at, Digest: digest.Hex([]byte(listed))}}}}
	o := ownSettings{tree: changes{w.Ports().Tree, at, new(int)}, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
	var got []plugin.File
	var to toPlace
	if err := o.buildTool(t.Context(), handed{got: &got}, projectBooked{release: held}, &to); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Data.Text == nil || *got[0].Data.Text != listed {
		t.Errorf("the plugin was given %+v, want the listed bytes alone", got)
	}
}

// TestABuildThatLeavesOutAPlacedFileIsRefused. Risk: an answer lacks a placed
// file, and the plan takes it away.
func TestABuildThatLeavesOutAPlacedFileIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		placed  []string
		notDone []plugin.NotDone
		refused bool
	}{
		{"only a shown file answers it", []string{"shown.json"}, nil, true},
		{"one of two placed files", []string{"built.json", "other.json"}, nil, true},
		{"one of two, with a not_done entry", []string{"built.json", "other.json"}, []plugin.NotDone{{Rule: "go.b.1", What: "the value"}}, true},
		{"every placed file", []string{"built.json"}, nil, false},
	} {
		w := porttest.NewWorld(t)
		o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
		var to toPlace
		for _, name := range c.placed {
			to.files = append(to.files, project.PlaceFile{Tool: answered{}.Manifest().Tool, Name: name})
		}
		err := o.buildTool(t.Context(), leaving{notDone: c.notDone}, projectBooked{book: model.Book{}}, &to)
		var refused *plugin.AnswerError
		if got := errors.As(err, &refused) && refused.Path == "/files"; got != c.refused || !c.refused && err != nil {
			t.Errorf("%s: %v, want refused %v", c.name, err, c.refused)
		}
	}
}

// leaving is answered with the given words on what it does not do.
type leaving struct {
	answered
	notDone []plugin.NotDone
}

func (l leaving) Build(ctx context.Context, req plugin.BuildRequest) (plugin.BuildResponse, error) {
	got, err := l.answered.Build(ctx, req)
	got.NotDone = l.notDone
	return got, err
}

// TestCheckIsNotGreenWhereTheBuildLeavesOutAChangedPlacedFile. Risk: someone
// edits a placed file the plugin no longer writes, and check says nothing.
func TestCheckIsNotGreenWhereTheBuildLeavesOutAChangedPlacedFile(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/proj", map[string]string{presetsDir + "/standin/other.json": "edited\n"})
	c := placedCheck{tree: w.Ports().Tree, l: project.Loaded{Root: root},
		from: toPlace{files: []project.PlaceFile{{Tool: "standin", Name: "other.json"}}}}
	c.rulesOf = func(string) (int, []model.RuleID) { return 0, nil }
	c.ask.Plugins.Plugins, c.ask.Plugins.Root = installed{pl: openedBuild{}}, root
	if _, err := c.tool(t.Context(), "standin"); err != nil {
		t.Fatal(err)
	}
	if said := fmt.Sprint(c.out.NotChecked); !strings.Contains(said, "other.json") {
		t.Errorf("check says %s, want the tool named as not checked", said)
	}
	// No rule of the tool applies here, so the row ends no run by itself; the
	// changed file's finding, from its digest in the lock, is what ends this one.
	row := model.ProjectCheck{NotChecked: c.out.NotChecked, Findings: c.out.Findings}
	at := presetsDir + "/standin/other.json"
	held := row
	held.Findings = append(held.Findings, heldInstalled(c.tree, root, "", []model.LockFile{{Path: at, Digest: "sha256:0"}}, theLock)...)
	if row.Word() != model.Done || held.Word() != model.Findings {
		t.Errorf("the run ends %q with the row and %q with the lock's digests, want %q and %q", row.Word(), held.Word(), model.Done, model.Findings)
	}
}

// installed is a Plugins with pl installed.
type installed struct {
	port.Plugins
	pl port.Plugin
}

func (installed) List(context.Context, string) ([]model.PluginRef, error) {
	return []model.PluginRef{{Name: "standin", Version: "1.0.0"}}, nil
}

func (i installed) Open(context.Context, string, model.PluginRef) (port.Plugin, error) {
	return i.pl, nil
}

// openedBuild is answered that can be closed, as an opened plugin is.
type openedBuild struct{ answered }

func (openedBuild) Close() error { return nil }

// asked is a stand-in of source alone that keeps the packages its build was
// given.
type asked struct {
	answered
	got *[]plugin.BuildPackage
}

func (a asked) Manifest() plugin.Tool {
	m := a.answered.Manifest()
	m.Targets = []plugin.Target{plugin.TargetSource}
	return m
}

func (a asked) Build(ctx context.Context, req plugin.BuildRequest) (plugin.BuildResponse, error) {
	*a.got = req.Packages
	return a.answered.Build(ctx, req)
}

// TestAProjectsBuildIsGivenNoEntryAtATargetThePluginDoesNotServe. Risk: the
// plugin refuses an entry the release itself left out, and init stops at it; or
// an entry that fills no place names no rule, and the file is built without it.
func TestAProjectsBuildIsGivenNoEntryAtATargetThePluginDoesNotServe(t *testing.T) {
	t.Parallel()
	binding := func(target model.TargetType, key string) model.Binding {
		return model.Binding{Tool: "standin", Target: target, Key: key, Severity: model.SeverityError}
	}
	book := model.Book{Rules: []model.Rule{{ID: "go.a.1", Status: model.Active, Bindings: []model.Binding{
		binding(model.TargetType(plugin.TargetSource), "served"), binding(model.TargetType(plugin.TargetContainer), "unserved")}}}}
	w := porttest.NewWorld(t)
	o := ownSettings{tree: w.Ports().Tree, root: w.Seed("/proj", nil), plugins: noPlugins{}, say: asIs}
	var got []plugin.BuildPackage
	var to toPlace
	if err := o.buildTool(t.Context(), asked{got: &got}, projectBooked{book: book, units: []unit{{dir: ".", scope: project.Scope{Parts: []string{"go"}}}}}, &to); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, p := range got {
		for _, e := range p.Entries {
			keys = append(keys, e.Key+" "+strings.Join(e.Rules, ","))
		}
	}
	if !slices.Equal(keys, []string{"served go.a.1"}) {
		t.Errorf("the plugin was given the entries %q, want the one at source with its rule", keys)
	}
	if len(to.files) != 1 {
		t.Errorf("the plan places %+v, want the built file", to.files)
	}
}
