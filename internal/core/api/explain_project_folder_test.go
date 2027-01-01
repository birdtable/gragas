package coreapi_test

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// linksAsked is linkedWhere that keeps each folder asked for and not under it:
// a read that is refused can leave the answer as it was.
type linksAsked struct {
	linkedWhere
	elsewhere *[]string
}

func (l linksAsked) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	sc, err := l.linkedWhere.Prepare(ctx, p)
	if err != nil {
		*l.elsewhere = append(*l.elsewhere, p.Resolve.Dir)
	}
	return sc, err
}

// projectFolders are a project's own folder and one below it: a command is
// called from either, and answers the same.
func projectFolders() []string { return []string{"svc", "svc/src"} }

// TestCheckAndExplainCalledInOrBelowAProjectsFolderReadItsRuleFiles: a project
// in a folder, its packages there alone, whose tool keeps each rule in a file:
// check and explain called in that folder, or below it, read them and say the
// same of the entry. A tool that loads code is given the project's packages.
// Planted: explain's reads start at the working folder (ofProject out of
// readProject); the rules are given to the plugin by a bare name
// (readRuleFiles); the release's file is read as one at the repository's top
// (fill.read, releaseReader); the folder stands in the name the plugin is handed
// (configIn).
// Risk: a tool is not read from where its user stands.
//
// The shipped ast-grep manifest says it extends and its config loads no code;
// the stand-in says it extends, with code and without.
func TestCheckAndExplainCalledInOrBelowAProjectsFolderReadItsRuleFiles(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		changed, pattern string
		word             model.ObservationWord
		code             bool
	}{
		"the release's pattern":       {word: model.ObservedAsSet},
		"the release's pattern, code": {word: model.ObservedAsSet, code: true},
		"the pin's pattern":           {changed: "zzz", word: model.ObservedAsSet},
		"the pin's pattern, code":     {changed: "zzz", word: model.ObservedAsSet, code: true},
		"another pattern":             {pattern: "other($A)", word: ""},
		"another pattern, loads code": {pattern: "other($A)", word: "", code: true},
	} {
		for _, from := range projectFolders() {
			t.Run(name+" from "+from, func(t *testing.T) {
				t.Parallel()
				rule := asSet
				if with := cmp.Or(c.changed, c.pattern); with != "" {
					rule = strings.Replace(asSet, "eval($A)", with, 1)
				}
				var installed *porttest.StandinPlugin
				e := astGrepWorld(t, model.SeverityWarning, map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": rule}, func(p *porttest.StandinPlugin) {
					p.Facts.ConfigLoadsCode, p.Facts.ResolveFrom = new(c.code), new("node_modules")
					// as the shipped plugin: it merges into a config it extends, and reads a
					// rule file by the name its manifest says, to the letter
					p.Facts.Extends = true
					p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
						if len(in.Config) != 0 && in.Config[0].Path != "rules.yml" {
							return plugin.PlanResponse{}, fmt.Errorf("the config file %q is not rules.yml", in.Config[0].Path)
						}
						return plugin.PlanResponse{Final: true}, nil
					}
					installed = p
				})
				if c.changed != "" {
					line := `{"rule":"go.errors.1","tool":"ast-grep","key":"no-eval","value":{"pattern":"` + c.changed + `"},"reason":"r"}`
					e.files[".gragas/pin.json"] = strings.Replace(e.files[".gragas/pin.json"], `"tags":`, `"change":[`+line+`],"tags":`, 1)
				}
				moved := map[string]string{".git": e.files[".git"], "svc/node_modules/a/i.js": "", "svc/src/x.js": ""}
				for at, text := range e.files {
					if at != ".git" {
						moved[path.Join("svc", at)] = text
					}
				}
				e.files = moved
				e.Seed(string(e.root), e.files)
				e.ask.Plugins.Sandbox = &scriptedSandbox{level: model.Isolated}
				e.ask.Plugins.Tree, e.ask.Plugins.Writer = e.Ports().Tree, e.Ports().Writer
				var elsewhere []string
				if c.code {
					e.ask.Plugins.Sandbox = linksAsked{linkedWhere{&scriptedSandbox{level: model.Isolated}, "/svc/node_modules"}, &elsewhere}
				}
				e.ask.Plugins.Root = e.Seed(path.Join(string(e.root), from), nil) // the reads are journalled there
				e.PluginsOf().Install(string(e.ask.Plugins.Root), model.PluginRef{Name: "ast-grep", Version: "1.0.0"}, installed)
				got, err := e.explain(t, from, "go.errors.1")
				if err != nil {
					t.Fatal(err)
				}
				o := got.Observations
				if len(o) != 1 || o[0].Word != c.word {
					t.Errorf("observations = %+v, not read = %+v; want %q", got.Observations, got.NotRead, c.word)
				}
				check, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), path.Join(string(e.root), from), ".gragas/pin.json", e.ask)
				if err != nil {
					t.Fatal(err)
				}
				found, rows := astGrepSays(check)
				// an entry with no word has the reason check's finding gives
				said := c.word != "" && len(found) == 0 || c.word == "" && len(found) == 1 && len(o) == 1 && o[0].Reason != "" && strings.Contains(found[0], o[0].Reason)
				if len(rows) != 0 || !said {
					t.Errorf("check finds %q, not checked %q; explain says %+v", found, rows, o)
				}
				if len(elsewhere) != 0 {
					t.Errorf("packages were looked for outside the project's folder: %q", elsewhere)
				}
			})
		}
	}
}

// TestCheckAndExplainCalledInOrBelowAProjectsFolderSayTheSameOfALine: the same
// for a tool whose config is one file: check ends alike from both folders, and
// of the entry it finds to differ from the release's preset, explain gives
// check's reason.
// Planted: explain's reads start at the working folder (ofProject out of
// readProject); heldWords gives no word for a project in a folder.
// Risk: check passes, or explain says less of a line, from below the folder.
func TestCheckAndExplainCalledInOrBelowAProjectsFolderSayTheSameOfALine(t *testing.T) {
	t.Parallel()
	const folder, config, own = "svc", "standin.yml", "a on\nb on {\"max\":5}\n"
	doc := twoStandinRules(t)
	var root model.Root
	var ask *coreapi.ProjectAsk
	var world *porttest.World
	var held *porttest.StandinPlugin
	_, _, err := (placedProject{
		held: presetKeys, folder: folder, files: map[string]string{config: own, "x.go": "package p\n", "src/y.go": "package p\n", "node_modules/a/i.js": ""},
		manifest: []string{
			`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml"]}, "wiring": {"run_line": "standin run"}, `,
			`"needs": []`, `"needs": ["entry-except"]`,
		},
		bundle: func(string) string { return bookText(t, doc) },
		install: func(w *porttest.World, at model.Root) *porttest.StandinPlugin {
			root = at
			w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
			w.SeedRepo(at, porttest.Repo{Bases: noBases(), Index: map[string]string{path.Join(folder, config): own}})
			p := excepting(w, w.Seed(path.Join(string(at), folder), nil))
			world, held = w, p
			p.Facts.ConfigLoadsCode, p.Facts.ResolveFrom = new(true), new("node_modules")
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			return p
		},
		wrap: func(ports *port.Ports, a *coreapi.ProjectAsk) {
			readsScratch(ports, a)
			a.Plugins.Root = opened(t, ports.Tree, path.Join(string(a.Plugins.Root), folder))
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
			for _, from := range projectFolders() {
				here := *ask
				here.Plugins.Root = world.Seed(path.Join(string(root), from), nil)
				world.PluginsOf().Install(string(here.Plugins.Root), model.PluginRef{Name: held.Facts.Name, Version: held.Facts.Version}, held)
				at := path.Join(string(root), from)
				again, err := coreapi.CheckProjectAt(t.Context(), ports, at, ".gragas/pin.json", here)
				if err != nil {
					t.Fatal(err)
				}
				if again.Word() != check.Word() || !slices.ContainsFunc(again.Findings, func(f model.GateFinding) bool { return f.Rule == "go.errors.2" && f.Msg == found }) {
					t.Errorf("from %s check ends %q with %+v; want %q and %q", from, again.Word(), again.Findings, check.Word(), found)
				}
				got, err := coreapi.ExplainProject(t.Context(), ports, at, ".gragas/pin.json", []string{"go.errors.2"}, here)
				if err != nil {
					t.Fatal(err)
				}
				if o := got.Observations; len(o) != 1 || o[0].Word != "" || !strings.Contains(o[0].Reason, "differ from the release's") || !strings.Contains(found, o[0].Reason) {
					t.Errorf("from %s observations = %+v, not read = %+v; check finds %q", from, got.Observations, got.NotRead, found)
				}
			}
		},
	}).check(t)
	if err != nil {
		t.Fatal(err)
	}
}
