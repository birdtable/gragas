package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestProjectInitNamesTheStepForAConfigOfTheToolsOwn: where a config of the
// project's own stands for a tool that is pointed at its placed file, init says
// where its lines go, and leaves the file as it is. Risk: a project that did
// every step init named, whose first check then ends 1 for a file init never
// spoke of.
func TestProjectInitNamesTheStepForAConfigOfTheToolsOwn(t *testing.T) {
	t.Parallel()
	const step = "standin takes standin.yml when it runs without --config; " +
		"move its lines to .gragas/presets/standin/project.json and delete it, then type gragas preset --apply"
	for name, there := range map[string]bool{"one of its own": true, "none": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tree := placingRelease(t)
			at := "plugins/standin/1.0.0/plugin.json"
			changed := ownConfig()
			tree[at] = strings.Replace(tree[at], changed[0], changed[1], 1)
			w, _, f := placingWorld(t, tree)
			files := map[string]string{".git": "gitdir: elsewhere\n"}
			if there {
				files["standin.yml"] = "mine\n"
			}
			root := w.Seed("owns", files)
			hosted(w, root)
			joins(w, root).Facts.Config = &plugin.ToolConfig{Files: []string{"standin.yml"}, Beside: []string{"package.json"}}
			c := newProjectInit(t, w, root, f, true)
			out := c.Apply(t.Context(), "")
			if out.Word != model.Done {
				t.Fatalf("init = %+v %+v", out, out.Refusal)
			}
			if got := slices.Contains(c.Notes(), step); got != there {
				t.Errorf("init's notes hold the step %v, want %v: %q", got, there, c.Notes())
			}
			if got, _ := w.File(root, "standin.yml"); there && got != "mine\n" {
				t.Errorf("standin.yml holds %q", got)
			}
		})
	}
}
