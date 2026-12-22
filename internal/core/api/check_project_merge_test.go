package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAProjectFileNothingMergesIsAFinding: a project's own settings file of a
// tool whose installed plugin merges one is one finding of check, by its path,
// since no run places the merged file; a project without the file, a plugin
// that merges none and a tool no plugin serves add none.
// Risk: a project writes a setting and the tool runs without it in silence.
func TestAProjectFileNothingMergesIsAFinding(t *testing.T) {
	t.Parallel()
	const own = ".gragas/presets/golangci-lint/project.json"
	for name, row := range map[string]struct {
		served, merges, written bool
		want                    []string
	}{
		"the file of a plugin that merges it": {served: true, merges: true, written: true, want: []string{own}},
		"no file":                             {served: true, merges: true},
		"a plugin that merges none":           {served: true, written: true},
		"no plugin of the tool":               {written: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"Taskfile.yml": taskfileWith}
			if row.written {
				files[own] = "{}\n"
			}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
			if row.served {
				p := servedBy(w.World, l.Root, "golangci-plugin", "1.0.0", "golangci-lint")
				if row.merges {
					p.Facts.Merge = &plugin.Merge{Project: "project.json", File: "standin.conf"}
				}
			}
			ports := w.Ports()
			a := asked()
			a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
				Root: l.Root, Command: "check", Engine: "v0.0.0-test", Tree: ports.Tree, Writer: ports.Writer}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var at []string
			for _, f := range got.Findings {
				if f.File == own {
					if f.Kind != model.GateToolConfig {
						t.Errorf("the finding is a %q, want %q", f.Kind, model.GateToolConfig)
					}
					at = append(at, f.File)
				}
			}
			if !slices.Equal(at, row.want) {
				t.Errorf("findings at %q, want %q", at, row.want)
			}
		})
	}
}
