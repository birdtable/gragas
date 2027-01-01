package coreapi_test

import (
	"path"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFolderProjectsRuleFilesAreReadByTheirName: a plugin whose tool extends
// a preset takes the release's rules of a project in a folder as rules.yml, the
// name of the file gragas places.
// Planted: the folder put in front of the name handed over (red).
// Risk: the plugin refuses the name, so a rule of a project in a folder is not
// judged.
func TestAFolderProjectsRuleFilesAreReadByTheirName(t *testing.T) {
	t.Parallel()
	const folder = "svc"
	var plugged *porttest.StandinPlugin
	got := astGrepCheckPinned(t, func(p *porttest.StandinPlugin) {
		p.Facts.Extends, plugged = true, p
	}, func(w projWorld, l *project.Loaded, a *coreapi.ProjectAsk) {
		at := w.Seed(path.Join(string(l.Root), folder), nil)
		w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
		w.PluginsOf().Install(string(at), model.PluginRef{Name: "ast-grep", Version: "1.0.0"}, plugged)
		l.Folder, a.Plugins.Root = folder, at
		ports := w.Ports()
		a.Plugins.Tree, a.Plugins.Writer = ports.Tree, ports.Writer
		pinAstGrepRelease(t, w, l, a, "pattern", false)
	}, goRules(evalRule()), map[string]string{folder + "/sgconfig.yml": sgconfig, folder + "/rules/a.yml": asSet})
	findings, rows := astGrepSays(got)
	if len(findings) != 0 || slices.ContainsFunc(rows, func(r string) bool { return strings.Contains(r, "rules.yml") }) {
		t.Errorf("the rules of the project in %s were not read: %q with the rows %q", folder, findings, rows)
	}
}

// TestAFolderProjectsCompareIsHandedThePlacedPathFromTheTop: compare gets a
// placed file by its path from the repository's top, as it gets the project's
// own, so a plugin finds the project's folder there.
// Planted: the built file handed by its name in the folder (red).
// Risk: a plugin finds no folder and no config of the project's own, and check is red for a
// correct project while a weaker line goes unnamed.
func TestAFolderProjectsCompareIsHandedThePlacedPathFromTheTop(t *testing.T) {
	t.Parallel()
	const folder, root = "svc", "standin.conf"
	var handed, owned []string
	c := rootedRelease()
	c.folder = folder
	c.files = map[string]string{root: presetKeys + c.own, "x.go": "package p\n"}
	c.rootHeld = presetKeys + c.own
	c.manifest = append(c.manifest,
		`"needs": ["root-file"]`, `"needs": ["root-file", "built-results"]`)
	install := c.install
	c.install = func(w *porttest.World, at model.Root) *porttest.StandinPlugin {
		w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
		p := install(w, w.Seed(path.Join(string(at), folder), nil))
		p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureBuiltResults)
		readsTheProject(p)
		day := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
		p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
			day = day.Add(time.Second)
			w.Instant(day)
			if len(in.Have) > 0 {
				return plugin.PlanResponse{Final: true}, nil
			}
			w.SeedRead("package.json", nil)
			return plugin.PlanResponse{Steps: []plugin.Step{{Read: &plugin.Read{Glob: "package.json"}}}}, nil
		}
		p.OnCompare = func(in plugin.CompareRequest) (plugin.CompareResponse, error) {
			for _, f := range in.Built {
				handed = append(handed, f.Path)
			}
			for _, f := range in.Own {
				owned = append(owned, f.Path)
			}
			return plugin.CompareResponse{}, nil
		}
		return p
	}
	c.wrap = func(ports *port.Ports, a *coreapi.ProjectAsk) {
		readsScratch(ports, a)
		a.Plugins.Root = opened(t, ports.Tree, path.Join(string(a.Plugins.Root), folder))
		a.Plugins.Sandbox = &scriptedSandbox{level: model.Isolated}
	}
	got, _, err := c.check(t)
	if err != nil {
		t.Fatal(err)
	}
	at, under := strings.CutSuffix(path.Dir(strings.Join(handed, "")), "/.gragas/presets/standin")
	if !under || at != folder || len(owned) == 0 || !strings.HasPrefix(owned[0], at+"/") {
		t.Errorf("compare was handed the placed files %q beside the project's own %q: no folder of the project is found by them: %+v", handed, owned, got.NotChecked)
	}
}

// opened is the Root the tree answers for a folder a test seeded.
func opened(t *testing.T, tree port.Tree, dir string) model.Root {
	t.Helper()
	root, err := tree.Open(dir)
	if err != nil {
		t.Error(err)
	}
	return root
}
