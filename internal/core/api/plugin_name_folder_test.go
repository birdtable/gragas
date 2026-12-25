package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAShippedPluginOfAnotherNameThanItsFolderIsRefused: a release whose plugin
// gives another name than the folder it lies in, a tool's or a harness's, or a
// harness's of another version, is refused, and nothing is written.
//
// Risk: a lock names one plugin and a project opens another. Planted: a tool's
// plugin held by its tool alone, and a harness's not held at all.
func TestAShippedPluginOfAnotherNameThanItsFolderIsRefused(t *testing.T) {
	t.Parallel()
	harness := func(name, version string) func(*testing.T, map[string]string) {
		return func(_ *testing.T, tree map[string]string) {
			tree["plugins/helper/1.0.0/plugin.json"] = string(harnessManifest(name, version))
			tree["plugins/helper/1.0.0/plugin.wasm"] = string(listWasm())
		}
	}
	for name, c := range map[string]struct {
		ship func(*testing.T, map[string]string)
		says string
	}{
		"a tool's plugin of another name": {func(t *testing.T, tree map[string]string) {
			t.Helper()
			shipsPlugin(t, tree, "standin", places, `"name": "standin"`, `"name": "stand"`)
		}, "its manifest gives the plugin the name"},
		"a harness's of another name":    {harness("other", "1.0.0"), "its manifest is of the harness plugin"},
		"a harness's of another version": {harness("helper", "1.0.1"), "its manifest is of the harness plugin"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree := placingRelease(t)
			c.ship(t, tree)
			w, root, f := projectInitWorldOf(t, tree, "")
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), c.says) {
				t.Fatalf("outcome = %+v, want it refused, saying %q", out, c.says)
			}
			if want := "ask the maintainer of fixture-parent to mend release 0.9.0, or name another one with --version"; out.Refusal.Hint() != want {
				t.Errorf("next = %q, want %q", out.Refusal.Hint(), want)
			}
			if got := filesOf(t, w, root); len(got) != 0 {
				t.Errorf("a refused release left %v", got)
			}
		})
	}
}

// TestAReleaseIsNotMadeOfAPluginOfAnotherNameThanItsTool: a release folder
// holds a plugin in the folder of its tool, so one that has another name is
// refused while the author can still mend it, both names said.
//
// Risk: a release is made that no project can take. Planted: the folder named
// by the tool, and the plugin's own name not looked at.
func TestAReleaseIsNotMadeOfAPluginOfAnotherNameThanItsTool(t *testing.T) {
	t.Parallel()
	w, root, _ := judgedWorldOf(t, "standin", judgedRules(judgedBound("go.errors.1", "active", "", judgedKey("config", "error", ""))), nil, plugin.TargetConfig)
	ref := model.PluginRef{Name: "standin", Version: "1.0.0"}
	w.SeedAssets(map[string]string{"release/actions.json": actionsTable(t)})
	w.SeedBundles(string(root), map[model.PluginRef]model.PluginBundle{ref: {Locked: proveBundle, Read: proveBundle}})
	applyPresets(t, w, root)
	b, err := coreapi.AssembleBundle(t.Context(), w.Ports(), coreapi.BundleAsk{
		Root: root, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-06"}, Released: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	files, err := coreapi.PresetFolderOf(t.Context(), w.Ports(), root, b)
	refused, ok := errors.AsType[*release.Refusal](err)
	if !ok || !refused.Advice || len(files) != 0 {
		t.Fatalf("PresetFolderOf = %d files, %v; want a refusal with advice", len(files), err)
	}
	for _, want := range []string{"lint-a", "standin"} {
		if !strings.Contains(refused.Msg, want) {
			t.Errorf("the refusal %q does not name %s", refused.Msg, want)
		}
	}
}
