package coreapi_test

import (
	"maps"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestARulebooksPresetsAreBuiltWithWhereItsCheckerStands: preset and a
// release's bundle and folder tell the plugin what prove tells it.
func TestARulebooksPresetsAreBuiltWithWhereItsCheckerStands(t *testing.T) {
	t.Parallel()
	want := plugin.BuildChecker{Package: testedIdentity("0.1.0").Name, Folder: "checkers/wrap-plugin"}
	for name, run := range map[string]func(*testing.T, proveWorld) error{
		"preset": func(t *testing.T, pw proveWorld) error {
			t.Helper()
			_, _, err := coreapi.Preset(t.Context(), pw.ports, changeAsk(pw.root, "gragas preset"))
			return err
		},
		"the release's bundle": func(t *testing.T, pw proveWorld) error {
			t.Helper()
			_, err := coreapi.AssembleBundle(t.Context(), pw.ports, coreapi.BundleAsk{Root: pw.root})
			return err
		},
		"the release's folder": func(t *testing.T, pw proveWorld) error {
			t.Helper()
			rep, err := coreapi.LoadBook(t.Context(), pw.ports, pw.root)
			if err != nil {
				return err
			}
			_, err = coreapi.PresetFolderOf(t.Context(), pw.ports, pw.root, model.Bundle{Book: rep.Book})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw, told := checkerProveWorld(t, "..", nil)
			err := run(t, pw)
			if len(*told) == 0 {
				t.Fatalf("no build was told of the checker; the run ended with %v", err)
			}
			for _, got := range *told {
				if got != want {
					t.Errorf("a build was told %+v, want %+v", got, want)
				}
			}
		})
	}
}

// TestCheckBuildsARulebooksPresetsWithWhereItsCheckerStands: check compares
// the presets only of a book with no finding, over a history.
func TestCheckBuildsARulebooksPresetsWithWhereItsCheckerStands(t *testing.T) {
	t.Parallel()
	rules := presetRulesActive()
	for i := range rules {
		for k := range rules[i].Bindings {
			rules[i].Bindings[k].Checker = "wrap-plugin"
		}
	}
	listed := map[string]string{"book/checkers.jsonl": declared(`{"name":"wrap-plugin","publisher":"team-a","tests":"testdata","tool":"lint-a"}`)}
	w, root := presetBook(t, rules, listed)
	files := presetBookFiles(rules)
	maps.Copy(files, listed)
	w.SeedRepo(root, checkRepo(files, nil))
	told := []plugin.BuildChecker{}
	pl := porttest.NewStandinPlugin()
	pl.Facts.Tool, pl.Facts.Needs = "lint-a", []string{plugin.FeatureEntryChecker}
	pl.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
	pl.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		for _, e := range entriesOf(in) {
			if e.Checker != nil {
				told = append(told, *e.Checker)
			}
		}
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Text: "x\n", Role: plugin.RoleBuilt}}}, nil
	}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, pl)
	out, ref := check(t, w, root, "origin/main")
	if len(told) == 0 {
		t.Fatalf("no build was told of the checker: %+v, refused %v", out.Validation.Findings, ref)
	}
	for _, got := range told {
		if want := (plugin.BuildChecker{Package: testedIdentity("0.1.0").Name, Folder: "checkers/wrap-plugin"}); got != want {
			t.Errorf("a build was told %+v, want %+v", got, want)
		}
	}
}
