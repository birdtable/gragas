package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestCheckSaysItDoesNotMergeAProjectsOwnFile: a project's own settings file
// of a tool whose installed plugin merges one is one row of what check did not
// check, by its path and with the command that compares it, and no finding; a
// project without the file, a plugin that merges none and a tool no plugin
// serves add no row.
// Risk: a changed setting that was never placed, and a check that reads as if
// it had looked.
func TestCheckSaysItDoesNotMergeAProjectsOwnFile(t *testing.T) {
	t.Parallel()
	const own = ".gragas/presets/golangci-lint/project.json"
	for name, row := range map[string]struct {
		served, merges, written bool
		want                    int
	}{
		"the file of a plugin that merges it": {served: true, merges: true, written: true, want: 1},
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
			if slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.File == own }) {
				t.Errorf("the findings %+v name %s, want none", got.Findings, own)
			}
			rows := 0
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, own) {
					rows++
					if n.Tool != "" || !strings.Contains(n.Msg, "gragas preset --check") {
						t.Errorf("the row is %+v, want one that ends no run and names the command", n)
					}
				}
			}
			if rows != row.want {
				t.Errorf("%d rows name %s in %+v, want %d", rows, own, got.NotChecked, row.want)
			}
		})
	}
}
