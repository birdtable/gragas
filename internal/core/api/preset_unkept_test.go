package coreapi_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// noPresetsIdentity is bookIdentity of a rulebook that keeps no generated preset.
const noPresetsIdentity = bookIdentity + "presets_in_tree: false\n"

// unkeptWorld is markedWorld in a rulebook that keeps no generated preset.
// extends is the plugin's own fact: without it its preset is copied once.
func unkeptWorld(t *testing.T, have string, extends bool) (*porttest.World, model.Root) {
	t.Helper()
	more := map[string]string{"book/rulebook.yaml": noPresetsIdentity}
	if have != "" {
		more[pluginPresetFile] = have
	}
	w, root := presetBook(t, presetRulesActive(), more)
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = "lint-a"
	p.Facts.Extends = extends
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: "1.0.0"}, p)
	return w, root
}

// TestARulebookThatKeepsNoGeneratedPresetHoldsItsTreeToNone: with
// presets_in_tree false a generated preset that is not there is no finding,
// one that is there is one whatever it holds, and a copy its owner unmarked
// stays theirs where the preset is copied once. Risk: a stale preset left beside a release that makes its own.
func TestARulebookThatKeepsNoGeneratedPresetHoldsItsTreeToNone(t *testing.T) {
	t.Parallel()
	marked := "# " + link.Mark() + "\n"
	for name, c := range map[string]struct {
		have            string
		extends         bool
		unwanted, owned int
	}{
		"not there":                       {"", false, 0, 0},
		"as the book made":                {marked + "wrap-errors error\n", false, 1, 0},
		"stale":                           {marked, false, 1, 0},
		"the mark removed":                {"wrap-errors warning\n", false, 0, 1},
		"the mark removed, one to extend": {"wrap-errors warning\n", true, 1, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root := unkeptWorld(t, c.have, c.extends)
			rep, err := coreapi.PresetCheck(context.Background(), w.Ports(), root)
			if err != nil || !rep.NoneKept || len(rep.Files) != c.unwanted || rep.Compared != c.unwanted || len(rep.Owned) != c.owned {
				t.Fatalf("check = %+v, %v; want %d unwanted and %d owned", rep, err, c.unwanted, c.owned)
			}
			for _, f := range rep.Files {
				if f.State != coreapi.PresetUnwanted || f.First != "the release makes it, take it out" {
					t.Errorf("the check says %+v", f)
				}
			}
		})
	}
}

// TestPresetWritesNoneWhereTheRulebookKeepsNone: the apply writes no generated
// preset and the plan says why. Risk: preset --apply making the finding the
// check then reports.
func TestPresetWritesNoneWhereTheRulebookKeepsNone(t *testing.T) {
	t.Parallel()
	w, root := unkeptWorld(t, "", false)
	ctx := context.Background()
	c, ref, err := coreapi.Preset(ctx, w.Ports(), changeAsk(root, "gragas preset"))
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	out := c.Apply(ctx, "")
	if out.Word != model.Done {
		t.Fatalf("apply ended %q (%v)", out.Word, out.Cause)
	}
	if got, ok := w.File(root, pluginPresetFile); ok {
		t.Errorf("the apply wrote %q", got)
	}
	if said := fmt.Sprint(out.Plan.Sections); !strings.Contains(said, "keeps no generated preset") {
		t.Errorf("the plan says %s", said)
	}
}

// TestCheckOfARulebookThatKeepsNoGeneratedPreset: check holds the tree to none,
// says it keeps none, and a refused entry is a finding still. Risk: the key
// turning off more than the comparison.
func TestCheckOfARulebookThatKeepsNoGeneratedPreset(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		written, refuses bool
		want             []model.GateKind
	}{
		"none in the tree": {false, false, []model.GateKind{}},
		"one in the tree":  {true, false, []model.GateKind{model.GatePreset}},
		"a refused entry":  {false, true, []model.GateKind{model.GateRefused}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// the key is in the world from its start: a second Seed would be a tree of that file alone
			more := map[string]string{"book/rulebook.yaml": noPresetsIdentity}
			if c.written {
				more[pluginPresetFile] = "# " + link.Mark() + "\nwrap-errors error\n"
			}
			w, root := presetBook(t, presetRulesActive(), more)
			seedBookRepo(w, root, presetRulesActive())
			if c.refuses {
				p := servedBy(w, root, "standin", "1.0.0", "lint-a")
				p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
				p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
					return plugin.BuildResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "no row for it", Path: "/packages/0/entries/0/value"}
				}
			}
			ports := w.Ports()
			out, ref, err := coreapi.CheckRulebook(context.Background(), ports, coreapi.CheckAsk{Root: root, BaseRef: "origin/main",
				OpenHistory: func() (port.History, error) { return ports.History, nil }})
			if ref != nil || err != nil || !out.NoPresetsKept || !slices.Equal(linkKinds(out.Gate), c.want) {
				t.Fatalf("check = %+v, %v, %v; want %v", out.Gate, ref, err, c.want)
			}
			if !coreapi.CheckDoc(out, 50).NoneKept {
				t.Error("check's document does not say none_kept")
			}
			for _, g := range out.Gate {
				if g.Kind == model.GatePreset && g.Fix != "take out "+g.File {
					t.Errorf("the fix is %q", g.Fix)
				}
			}
		})
	}
}

// TestAnUpstreamListIsHeldWhereNoPresetIsKept: a list is no preset, so one that
// is not there differs still. Risk: the key passing a missing list.
func TestAnUpstreamListIsHeldWhereNoPresetIsKept(t *testing.T) {
	t.Parallel()
	w, root, reads := upstreamWorld(t, map[string]string{"book/rulebook.yaml": noPresetsIdentity}, full()...)
	ctx := context.Background()
	rep, err := coreapi.PresetCheck(ctx, w.Ports(), root)
	if err != nil {
		t.Fatal(err)
	}
	if err := coreapi.ReadUpstreamLists(ctx, w.Ports(), root, reads, "lint-a", &rep); err != nil {
		t.Fatal(err)
	}
	if !rep.NoneKept || len(rep.Files) != 1 || rep.Files[0].State != coreapi.PresetDiffers {
		t.Errorf("check = %+v, want the list named as differing", rep)
	}
}
