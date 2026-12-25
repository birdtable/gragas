package coreapi_test

import (
	"context"
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// serveUnmarked installs for lint-a a plugin at version whose manifest asks
// for no mark and does not extend, its one file holding text.
func serveUnmarked(w *porttest.World, root model.Root, version, text string) {
	p := porttest.NewStandinPlugin()
	p.Facts.Tool = "lint-a"
	p.Facts.Version = version
	p.Facts.Extends = false
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}}
	p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) {
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Text: text, Role: plugin.RoleBuilt}}}, nil
	}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "standin", Version: version}, p)
}

// preset --check says an old unmarked file differs, check has the finding and
// preset --apply writes it again: a file that carries no mark cannot be taken
// over. The plan names that path alone, and a file beside it is left as it is.
// Risk: a rulebook ships the config of a plugin version it no longer uses.
func TestAnOldUnmarkedPresetIsFoundAndWrittenAgain(t *testing.T) {
	t.Parallel()
	const beside = "presets/lint-a/beside.conf"
	for _, c := range []struct{ name, have string }{
		{"the version before wrote it", "version one\n"},
		{"written by hand", "# mine\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, root := presetBook(t, presetRulesActive(), map[string]string{presetFile: c.have, beside: "mine\n"})
			serveUnmarked(w, root, "1.0.1", "version two\n")
			seedBookRepo(w, root, presetRulesActive())
			ctx := context.Background()
			rep, err := coreapi.PresetCheck(ctx, w.Ports(), root)
			if err != nil {
				t.Fatal(err)
			}
			if len(rep.Owned) != 0 || len(rep.Files) != 1 || rep.Files[0].State != coreapi.PresetDiffers {
				t.Errorf("preset --check: files %+v, owned %q, want the one file differing", rep.Files, rep.Owned)
			}
			out, _ := check(t, w, root, "origin/main")
			if len(out.Gate) != 1 || out.Gate[0].Kind != model.GatePreset || out.Gate[0].File != presetFile {
				t.Errorf("check: %+v, want the one preset finding", out.Gate)
			}
			ch, ref, err := coreapi.Preset(ctx, w.Ports(), changeAsk(root, "gragas preset"))
			if err != nil || ref != nil {
				t.Fatal(ref, err)
			}
			done := ch.Apply(ctx, "")
			if done.Word != model.Done || !slices.Equal(done.Changes, []string{presetFile}) {
				t.Errorf("apply ended %q, changes %q (%v), want %s alone", done.Word, done.Changes, done.Cause, presetFile)
			}
			if said, _ := ch.Closing(); said != "wrote "+presetFile+", which differed" {
				t.Errorf("the applied run says %q", said)
			}
			if got := read(t, w, root, presetFile); got != "version two\n" {
				t.Errorf("the file holds %q", got)
			}
			if got := read(t, w, root, beside); got != "mine\n" {
				t.Errorf("the file beside it holds %q", got)
			}
			rep, err = coreapi.PresetCheck(ctx, w.Ports(), root)
			if err != nil || len(rep.Files) != 1 || rep.Files[0].State != coreapi.PresetSame {
				t.Errorf("after the apply: %+v, %v", rep, err)
			}
		})
	}
}
