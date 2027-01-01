package coreapi_test

import (
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestExplainCalledInAProjectsFolderReadsItsRuleFiles: a project in a folder,
// its packages there alone, whose tool keeps each rule in a file: explain called
// in that folder says as-set of the entry that is the release's, and of the one
// that is as a line of the pin's change gives it.
// Planted: explain's reads start at the repository's top (ofProject in
// readProject).
// Risk: explain reads nothing of such a project where it is called.
//
// The stand-in says its config loads code, so that a read links the packages.
// The shipped ast-grep manifest says it does not.
func TestExplainCalledInAProjectsFolderReadsItsRuleFiles(t *testing.T) {
	t.Parallel()
	for name, changed := range map[string]string{"the release's pattern": "", "the pin's pattern": "zzz"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rule := asSet
			if changed != "" {
				rule = strings.Replace(asSet, "eval($A)", changed, 1)
			}
			var installed *porttest.StandinPlugin
			e := astGrepWorld(t, model.SeverityWarning, map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": rule}, func(p *porttest.StandinPlugin) {
				p.Facts.ConfigLoadsCode, p.Facts.ResolveFrom = new(true), new("node_modules")
				installed = p
			})
			if changed != "" {
				line := `{"rule":"go.errors.1","tool":"ast-grep","key":"no-eval","value":{"pattern":"` + changed + `"},"reason":"r"}`
				e.files[".gragas/pin.json"] = strings.Replace(e.files[".gragas/pin.json"], `"tags":`, `"change":[`+line+`],"tags":`, 1)
			}
			moved := map[string]string{".git": e.files[".git"], "svc/node_modules/a/i.js": ""}
			for at, text := range e.files {
				if at != ".git" {
					moved[path.Join("svc", at)] = text
				}
			}
			e.files = moved
			e.Seed(string(e.root), e.files)
			e.ask.Plugins.Sandbox = linkedWhere{&scriptedSandbox{level: model.Isolated}, "/svc/node_modules"}
			e.ask.Plugins.Root = model.Root(path.Join(string(e.root), "svc"))
			e.Seed(string(e.ask.Plugins.Root), nil) // the reads are journalled there
			e.PluginsOf().Install(string(e.ask.Plugins.Root), model.PluginRef{Name: "ast-grep", Version: "1.0.0"}, installed)
			got, err := e.explain(t, "svc", "go.errors.1")
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Observations) != 1 || got.Observations[0].Word != model.ObservedAsSet {
				t.Errorf("observations = %+v, not read = %+v; want the entry as set", got.Observations, got.NotRead)
			}
		})
	}
}

// TestExplainCalledInAProjectsFolderSaysWhatCheckFinds: the same for a tool
// whose config is one file: of the entry check finds to differ from the
// release's preset, explain called in the folder gives check's reason.
// Planted: heldWords gives no word for a project in a folder.
// Risk: explain says less of a line than check does.
func TestExplainCalledInAProjectsFolderSaysWhatCheckFinds(t *testing.T) {
	t.Parallel()
	const folder, config, own = "svc", "standin.yml", "a on\nb on {\"max\":5}\n"
	doc := twoStandinRules(t)
	var root model.Root
	var ask *coreapi.ProjectAsk
	_, _, err := (placedProject{
		held: presetKeys, folder: folder, files: map[string]string{config: own, "x.go": "package p\n", "node_modules/a/i.js": ""},
		manifest: []string{
			`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml"]}, "wiring": {"run_line": "standin run"}, `,
			`"needs": []`, `"needs": ["entry-except"]`,
		},
		bundle: func(string) string { return bookText(t, doc) },
		install: func(w *porttest.World, at model.Root) *porttest.StandinPlugin {
			root = at
			w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
			w.SeedRepo(at, porttest.Repo{Bases: noBases(), Index: map[string]string{path.Join(folder, config): own}})
			p := excepting(w, model.Root(path.Join(string(at), folder)))
			p.Facts.ConfigLoadsCode, p.Facts.ResolveFrom = new(true), new("node_modules")
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			return p
		},
		wrap: func(ports *port.Ports, a *coreapi.ProjectAsk) {
			readsScratch(ports, a)
			a.Plugins.Root = model.Root(path.Join(string(a.Plugins.Root), folder))
			a.Plugins.Sandbox = linkedWhere{&scriptedSandbox{level: model.Sandboxed}, "/" + folder + "/node_modules"}
			a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			ask = a
		},
		after: func(_ *porttest.World, _ model.Root, ports port.Ports, check model.ProjectCheck, _ func() (model.ProjectCheck, error)) {
			found := ""
			for _, f := range check.Findings {
				if f.Rule == "go.errors.2" {
					found = f.Msg
				}
			}
			if found == "" {
				t.Fatalf("check finds nothing of go.errors.2: %+v, %+v", check.Findings, check.NotChecked)
			}
			got, err := coreapi.ExplainProject(t.Context(), ports, path.Join(string(root), folder), ".gragas/pin.json", []string{"go.errors.2"}, *ask)
			if err != nil {
				t.Fatal(err)
			}
			if o := got.Observations; len(o) != 1 || o[0].Word != "" || !strings.Contains(o[0].Reason, "differ from the release's") || !strings.Contains(found, o[0].Reason) {
				t.Errorf("observations = %+v, not read = %+v; check finds %q", got.Observations, got.NotRead, found)
			}
		},
	}).check(t)
	if err != nil {
		t.Fatal(err)
	}
}
