package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// startsNoProgram makes m a manifest with no grant, its tool the npm package
// the release is installed as, at a version inside versions.
func startsNoProgram(m *plugin.Tool, versions string) {
	from := "node_modules"
	m.Needs = []string{plugin.FeatureNoProgram}
	m.Programs = []plugin.Program{}
	m.ToolVersions = versions
	m.ResolveFrom = &from
	m.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
}

// TestCheckReadsTheConfigOfAPluginThatStartsNoProgram: with no program of the
// tool on this machine, check judges the config by the plugin's entries, and
// the plugin is told the installed package's version. With the package missing
// or outside tool_versions the plugin is not asked, and the tool's row says
// what to install.
// Risk: a tool that lives in the release's own package stays unjudged on every
// machine, or is judged at a version nobody read.
func TestCheckReadsTheConfigOfAPluginThatStartsNoProgram(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files map[string]string
		told  []string
		says  string
	}{
		"installed": {files: below(installedAt, installedFiles("1.0.0")), told: []string{"1.0.0"}},
		"missing":   {says: "the package @example/rulebook is not installed"},
		"outside":   {files: below(installedAt, installedFiles("3.0.0")), says: "is not inside >=1.0.0 <2.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := installedWorld(t, false, c.files)
			w.SeedTool("lint-a", model.Found{})
			a.Plugins.Tree = w.Ports().Tree
			var told []string
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			startsNoProgram(&p.Facts, ">=1.0.0 <2.0.0")
			p.OnPlan = func(r plugin.PlanRequest) (plugin.PlanResponse, error) {
				told = append(told, r.ToolVersion)
				return plugin.PlanResponse{Final: true}, nil
			}
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true}}}, nil
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			if told = slices.Compact(told); !slices.Equal(told, c.told) {
				t.Errorf("the plugin was told the versions %q, want %q", told, c.told)
			}
			row, unread := rowOf(got, "lint-a")
			if unread != (c.says != "") || !strings.Contains(row.Msg, c.says) {
				t.Errorf("the tool's row = %+v, %v; want one saying %q", row, unread, c.says)
			}
			for _, n := range got.NotChecked {
				if c.says == "" && strings.HasPrefix(n.Msg, "tool versions: not checked for lint-a") {
					t.Errorf("check says %q of a version it read", n.Msg)
				}
			}
		})
	}
}

// TestARecordingOfAPluginThatStartsNoProgramNeedsTheRelease: a record in a
// folder that follows no release knows no installed package, so it is refused
// with that said and the plugin is not asked.
// Risk: a case is recorded at an unknown version.
func TestARecordingOfAPluginThatStartsNoProgramNeedsTheRelease(t *testing.T) {
	t.Parallel()
	asked := false
	w, root := recordWorld(t, func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		asked = true
		return plugin.PlanResponse{Final: true}, nil
	}, func(m *plugin.Tool) { startsNoProgram(m, ">=1.0.0 <2.0.0") })
	ch, ref, err := coreapi.PluginRecord(t.Context(), w.Ports(), coreapi.PluginRecordAsk{
		Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0", Op: "entries", Apply: true,
	})
	if err != nil {
		t.Fatalf("PluginRecord: %v, want a refusal", err)
	}
	if ch != nil || ref == nil || asked || !strings.Contains(ref.Observed(), "the release the project follows could not be read") {
		t.Errorf("PluginRecord = %v, %+v, plugin asked %v; want a refusal that names the release", ch, ref, asked)
	}
}

// TestARecordingOfAPluginThatStartsNoProgramTakesTheInstalledVersion: in a
// project whose pin names a rulebook, the record is made at the version of the
// installed package, with no program of the tool here.
func TestARecordingOfAPluginThatStartsNoProgramTakesTheInstalledVersion(t *testing.T) {
	t.Parallel()
	var told []string
	w, root := recordWorld(t, func(r plugin.PlanRequest) (plugin.PlanResponse, error) {
		told = append(told, r.ToolVersion)
		return plugin.PlanResponse{Final: true}, nil
	}, func(m *plugin.Tool) { startsNoProgram(m, ">=7.0.0 <9.0.0") })
	w.SeedTool("t", model.Found{})
	files := below(installedAt, installedFiles("7.1.0"))
	files[".git"] = "gitdir: elsewhere\n"
	files[".gragas/pin.json"] = onePin(`"name":"example","source":"book"`, `"part:go"`)
	files["book/package.json"] = installedFiles("7.1.0")["package.json"]
	w.Seed("/repo", files)
	w.Seed("/repo/book", map[string]string{"package.json": installedFiles("7.1.0")["package.json"]})
	_, ref, err := coreapi.PluginRecord(t.Context(), w.Ports(), coreapi.PluginRecordAsk{
		Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0", Op: "entries",
	})
	if err != nil || ref != nil {
		t.Fatalf("PluginRecord: %v, %+v", err, ref)
	}
	if told = slices.Compact(told); !slices.Equal(told, []string{"7.1.0"}) {
		t.Errorf("the plugin was told the versions %q, want 7.1.0", told)
	}
}

// alsoServes installs a second stand-in beside pw's, for tool at version 1.0.0.
func alsoServes(pw proveWorld, tool string, edit func(*plugin.Tool)) *porttest.StandinPlugin {
	p := servedBy(pw.w, pw.root, "b-lint", "1.0.0", tool)
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Extends = true
	p.Facts.CodeConfigs = []string{}
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=2.0.0 <3.0.0", VersionArgv: []string{"--version"}}}}
	edit(&p.Facts)
	pw.w.SeedBundles(string(pw.root), map[model.PluginRef]model.PluginBundle{
		{Name: "lint-a", Version: "1.0.0"}: {Locked: proveBundle}, {Name: "b-lint", Version: "1.0.0"}: {Locked: proveBundle},
	})
	return p
}

// TestProveLeavesTheToolOfAPluginThatGivesNoFindings: a book binds one tool
// whose plugin gives findings and one whose plugin gives none, both tools found.
// The first is proved as before; the second is named as left unrun with the
// reason, its plugin is never asked for findings, and no cell is made for it.
// Risk: one plugin that only writes a preset ends the whole proof run, or gets
// a proof cell that no run made.
func TestProveLeavesTheToolOfAPluginThatGivesNoFindings(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(*plugin.Tool){
		"its program found": func(m *plugin.Tool) { m.Provides = []plugin.Op{plugin.OpPlan, plugin.OpEntries, plugin.OpBuild} },
		"it starts no program": func(m *plugin.Tool) {
			m.Provides = []plugin.Op{plugin.OpPlan, plugin.OpEntries, plugin.OpBuild}
			startsNoProgram(m, ">=7.0.0 <9.0.0")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			pw := newProveWorldOf(t, proveBookValue(lintBToo, func(b *model.Book) {
				b.Identity.Tested = &model.Tested{Tools: []model.Version{{Name: "lint-a", Version: "2.5.0"}, {Name: "lint-b", Version: "2.5.0"}}}
			}), nil)
			pw.w.SeedTool("lint-b", model.Found{Path: "/tools/lint-b", Version: "2.5.0"})
			second := alsoServes(pw, "lint-b", edit)
			second.OnFindings = func(plugin.FindingsRequest) (plugin.FindingsResponse, error) {
				t.Error("the plugin that gives no findings was asked for them")
				return plugin.FindingsResponse{}, nil
			}
			got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.Unserved, []string{"lint-b"}) || !strings.Contains(got.Missing["lint-b"], "gives no findings") {
				t.Errorf("unserved %q, missing %q; want lint-b, whose plugin gives no findings", got.Unserved, got.Missing)
			}
			if len(got.Cells) != 1 || got.Cells[0].Result != model.TruthPass {
				t.Errorf("word %s (%s), cells %+v; want the one cell of lint-a passed", got.Word, got.Why, got.Cells)
			}
			if grid := read(t, pw.w, pw.root, proveGrid); strings.Contains(grid, "lint-b") {
				t.Errorf("the grid holds a cell of lint-b:\n%s", grid)
			}
		})
	}
}

// TestProveNamesAToolThatNoInstalledPackageGivesAVersion: a rulebook's own
// repository installs no package of itself, so the tool of a plugin that gives
// findings and starts no program is not ready there. It is named with why, and
// the other tool's pairs run.
// Risk: a cell is keyed by a version nobody read, or one tool ends the run.
func TestProveNamesAToolThatNoInstalledPackageGivesAVersion(t *testing.T) {
	t.Parallel()
	pw := newProveWorldOf(t, proveBookValue(lintBToo, noTested), nil)
	pw.steps.bound = 1 // the ask of lint-a's version is the bind before its two sides
	pw.w.SeedTool("lint-b", model.Found{Path: "/tools/lint-b", Version: "2.5.0"})
	alsoServes(pw, "lint-b", func(m *plugin.Tool) { startsNoProgram(m, ">=2.0.0 <3.0.0") })
	got, err := coreapi.Prove(t.Context(), pw.ports, proveAsk(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.Unserved, []string{"lint-b"}) || !strings.Contains(got.Missing["lint-b"], "which release the project follows is not known here") {
		t.Errorf("unserved %q, missing %q; want lint-b, whose release is not known", got.Unserved, got.Missing)
	}
	if len(got.Cells) != 1 || got.Cells[0].Result != model.TruthPass {
		t.Errorf("word %s (%s), cells %+v; want the one cell of lint-a passed", got.Word, got.Why, got.Cells)
	}
}

// TestExplainReadsTheConfigOfAPluginThatStartsNoProgram: explain names the
// entry the plugin reads, at the installed package's version, with no program
// of the tool on this machine; with no package installed the config is not
// read, and explain says what is missing.
// Risk: explain says nothing of a config that check judges.
func TestExplainReadsTheConfigOfAPluginThatStartsNoProgram(t *testing.T) {
	t.Parallel()
	const tool = "golangci-lint"
	for name, installed := range map[string]bool{"installed": true, "missing": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := monorepoWorld(t)
			e.SeedTool(tool, model.Found{})
			e.ask.Plugins.Tree = e.Ports().Tree
			p := servedBy(e.World, e.root, "g-lint", "1.0.0", tool)
			startsNoProgram(&p.Facts, ">=0.9.0 <1.0.0")
			var told []string
			p.OnPlan = func(r plugin.PlanRequest) (plugin.PlanResponse, error) {
				told = append(told, r.ToolVersion)
				return plugin.PlanResponse{Final: true}, nil
			}
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "errorlint", On: true, Value: canon.Bool(true)}}}, nil
			}
			if installed {
				e.files[installedAt+"/package.json"] = installedFiles("0.9.0")["package.json"]
				e.Seed("/proj", e.files)
			}
			got, err := e.explain(t, "", tool, "errorlint")
			if err != nil {
				t.Fatal(err)
			}
			read := slices.ContainsFunc(got.Observations, func(o model.ObservedEntry) bool { return o.Key == "errorlint" && o.Word != model.ObservedAbsent })
			if told = slices.Compact(told); read != installed || slices.Equal(told, []string{"0.9.0"}) != installed {
				t.Errorf("read %v, told %q, not read %+v; want read %v at 0.9.0", read, told, got.NotRead, installed)
			}
			if said := fmt.Sprintf("%+v", got.NotRead); strings.Contains(said, "@example/rulebook is not installed") == installed {
				t.Errorf("not read = %s; want the missing package said: %v", said, !installed)
			}
		})
	}
}
