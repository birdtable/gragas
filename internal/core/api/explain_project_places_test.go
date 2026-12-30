package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// placedWorld is an explainWorld whose release binds go.errors.1 to a tool's
// entry that takes the place views, with the project's config text, the pin's
// places and the tool's plugin, which builds and reads a list a line.
func placedWorld(t *testing.T, config string, places map[string]any) *explained {
	t.Helper()
	return placedWorldOf(t, config, places, nil, func(*model.Book) {})
}

// placedWorldOf is placedWorld with the files of more in the project, on the
// release as edit leaves it.
func placedWorldOf(t *testing.T, config string, places map[string]any, more map[string]string, edit func(*model.Book)) *explained {
	t.Helper()
	const tool, rule = "lint-a", "go.errors.1"
	doc := releasedBook(t)
	doc.Identity.Extends, doc.Exclusions = nil, nil
	at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == rule })
	b := doc.Rules[at].Bindings[0]
	b.Tool, b.Target, b.Key, b.Rung, b.Value = tool, model.TargetType(plugin.TargetSource), "deny", 0, true
	b.Options, b.Fills = map[string]any{"deny": []any{nil}}, map[string]any{"/deny/0": "views"}
	for i := range doc.Rules {
		doc.Rules[i].Bindings, doc.Rules[i].Exemptions, doc.Rules[i].Scope = nil, nil, nil
		if doc.Rules[i].Origin == model.Imported {
			doc.Rules[i].Origin = model.Authored
		}
	}
	doc.Rules[at].Bindings = []model.Binding{b}
	edit(&doc)
	pin, err := project.RenderPin(model.Pin{Rulebook: "example", Source: explainSource, Version: "0.9.0",
		Tags: model.DeclaredTags([]string{"go"}, []string{"service"}), Format: 1, Places: places})
	if err != nil {
		t.Fatal(err)
	}
	held := map[string]string{".gragas/pin.json": string(pin), "a.json": config}
	maps.Copy(held, more)
	e := explainWorldOf(t, func(release map[string]string) {
		release[format.RulebookFile] = releaseJSON(bookText(t, doc))
		release["presets/"+tool+"/a.json"] = "\n"
	}, held)
	// the release's book declares the place, which its JSON here does not carry
	e.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		if ok {
			book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
		}
		return book, ok
	})
	// check lists the project's files from git's index
	e.SeedRepo(e.root, porttest.Repo{Index: held})
	history := e.Ports().History
	e.ask.OpenHistory = func() (port.History, error) { return history, nil }
	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Extends = tool, false
	p.Facts.Targets = []plugin.Target{plugin.TargetSource}
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"a.json"}, Beside: []string{}}
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"a.json"}}
	p.Facts.Waive = &plugin.Waive{Comment: "// off {entry} {waiver}"}
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: tool, Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnBuild = func(req plugin.BuildRequest) (plugin.BuildResponse, error) {
		var lines strings.Builder
		for _, entry := range req.Packages[0].Entries {
			options, _ := entry.Options.(canon.Object)
			for _, value := range options {
				list, _ := value.(canon.Array)
				for _, v := range list {
					s, _ := v.(canon.String)
					lines.WriteString(string(s) + "\n")
				}
			}
		}
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "a.json", Text: lines.String(), Role: plugin.RoleBuilt}}}, nil
	}
	p.OnEntries = func(req plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		list := canon.Array{}
		for line := range strings.FieldsSeq(*req.Config[0].Data.Text) {
			list = append(list, canon.String(line))
		}
		on := len(list) > 0
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "deny", On: on, Value: canon.Bool(true),
			Options: canon.Object{"deny": list}}}}, nil
	}
	e.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	e.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "1.1.0"})
	e.SeedStep(tool, plugin.Result{Kind: plugin.KindRun})
	e.PluginsOf().Install(string(e.root), model.PluginRef{Name: "a-lint", Version: "1.0.0"}, p)
	ports := e.Ports()
	e.ask.Readers = coreapi.LoadReaders(embedded(t).Ports().Assets)
	a := &e.ask.Plugins
	a.Plugins, a.Steps, a.Sandbox, a.FileJournal, a.Clock = ports.Plugins, ports.Steps, &scriptedSandbox{level: model.Isolated}, ports.FileJournal, &tickingClock{}
	a.Dependencies = ports.Dependencies
	if _, err := e.explain(t, "", untooled); err != nil {
		t.Fatal(err)
	}
	return e
}

// TestExplainFillsAPlaceAsCheckDoes: for an entry that takes a place of the
// pin, explain's word is the one check's findings give.
// Risk: explain holds the project to the release's file with the place empty.
func TestExplainFillsAPlaceAsCheckDoes(t *testing.T) {
	t.Parallel()
	named := map[string]any{"views": []any{"web/**"}}
	for name, c := range map[string]struct {
		config  string
		places  map[string]any
		word    model.ObservationWord
		reason  string
		finding string
	}{
		"as set":     {config: "web/**\n", places: named, word: model.ObservedAsSet},
		"weaker":     {config: "\n", places: named, word: model.ObservedWeaker, finding: "deny is off"},
		"not judged": {config: "other/**\n", places: named, reason: "differs from the rulebook's rule", finding: "differs from the rulebook's rule"},
		"no place":   {config: "\n", reason: "waits for views"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := placedWorld(t, c.config, c.places)
			got, err := e.explain(t, "", "go.errors.1")
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Observations) != 1 {
				t.Fatalf("observations = %+v, not read = %+v; want the one entry", got.Observations, got.NotRead)
			}
			if o := got.Observations[0]; o.Word != c.word || !strings.Contains(o.Reason, c.reason) {
				t.Errorf("%s: %q (%s), want %q %q", o.Key, o.Word, o.Reason, c.word, c.reason)
			}
			o := got.Observations[0]
			if want := "lint-a: // off deny <waiver id>"; o.Suppress != want || !slices.Equal(o.Takes, []string{"views"}) {
				t.Errorf("suppress %q, takes %v; want %q and views", o.Suppress, o.Takes, want)
			}
			check, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, f := range ofKind(check, model.GateToolConfig) {
				said = append(said, f.Msg)
			}
			if all := strings.Join(said, "\n"); (c.finding == "") != (all == "") || !strings.Contains(all, c.finding) {
				t.Errorf("check found %q, rows %+v; want %q", all, check.NotChecked, c.finding)
			}
		})
	}
}

// TestExplainAndCheckReadTheModuleOfAPlaceFilledAsImports: the release's side
// of a folder's import is read from the project's go.mod by both, so a config
// that names the project's own packages is as set.
// Risk: a command hands no reader on, and a right config is never judged.
func TestExplainAndCheckReadTheModuleOfAPlaceFilledAsImports(t *testing.T) {
	t.Parallel()
	e := placedWorldOf(t, "example.com/mine/ui$\nexample.com/mine/ui/\n", map[string]any{"views": []any{"ui/**"}},
		map[string]string{"go.mod": "module"}, func(book *model.Book) {
			for _, r := range book.Rules {
				for _, b := range r.Bindings {
					b.Fills.(map[string]any)["/deny/0"] = "views|imports"
				}
			}
		})
	e.SeedModule(e.root, "go.mod", "example.com/mine")
	got, err := e.explain(t, "", "go.errors.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Observations) != 1 || got.Observations[0].Word != model.ObservedAsSet {
		t.Errorf("observations = %+v, not read = %+v; want the entry as set", got.Observations, got.NotRead)
	}
	check, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
	if err != nil {
		t.Fatal(err)
	}
	if found := ofKind(check, model.GateToolConfig); len(found) > 0 || strings.Contains(placeRows(check), "module") {
		t.Errorf("check found %+v, rows %+v", found, check.NotChecked)
	}
}

// TestExplainHidesAListedPlaceTheEntryTakes: a place of the pin whose id the
// names list holds is masked where the answer says the entry takes it.
// Risk: a listed name reaches the screen and the document through the release.
func TestExplainHidesAListedPlaceTheEntryTakes(t *testing.T) {
	t.Parallel()
	e := placedWorld(t, "web/**\n", map[string]any{"views": []any{"web/**"}})
	e.SeedOutside("/names", "views\n")
	e.ask.NamesFile = "/names"
	got, err := e.explain(t, "", "go.errors.1")
	if err != nil || len(got.Observations) != 1 {
		t.Fatalf("observations = %+v, %v; want the one entry", got.Observations, err)
	}
	if takes := got.Observations[0].Takes; len(takes) != 1 || strings.Contains(takes[0], "views") {
		t.Errorf("takes %q, want the listed name hidden", takes)
	}
}
