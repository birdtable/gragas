package coreapi_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// wiringPlugin is a plugin for tool, with the wiring it names.
func wiringPlugin(tool string, w *plugin.Wiring) *porttest.StandinPlugin {
	p := porttest.NewStandinPlugin()
	p.Facts.Name, p.Facts.Tool = tool, tool
	p.Facts.Preset = &plugin.ManifestPreset{Path: "presets/" + tool + ".json", Mark: true}
	p.Facts.Wiring = w
	return p
}

// markedLine is a line maker whose text shows it was the one called.
func markedLine(argv []string) (string, error) { return "line<" + strings.Join(argv, " ") + ">", nil }

const rulesSays = "the pre-commit hook too, above check's line so that check's result is the hook's, if you want the rules of the staged files printed: it ends 0, and check does not ask for it"

// hookSays is what a hook line's place adds: check ends 0 on findings, so a
// hook that runs it as printed stops nothing.
const hookSays = ", where check lists the findings and ends 0: name with --fail-on the kinds to stop on"

func wiringWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	// a .gitignore of the project's own beside the state file, so the ignore
	// line is the person's to write
	root := w.Seed("proj", map[string]string{".gragas/.gitignore": "cache/\n"})
	st := w.PluginsOf()
	st.Install(string(root), model.PluginRef{Name: "eslint", Version: "1.0.0"}, wiringPlugin("eslint", &plugin.Wiring{
		Import:  &plugin.WiringImport{At: "/extends", Form: plugin.WiringFormList, Target: "{build}/eslint.json"},
		Install: []string{"npm", "install", "--save-dev", "eslint"},
	}))
	st.Install(string(root), model.PluginRef{Name: "bare", Version: "1.0.0"}, wiringPlugin("bare", nil))
	return w, root
}

// TestProjectWiringIsEveryLineInOneValue: the lines of an adapter's import and
// install, the hook lines per tier, the CI line, the pointer and the ignore
// line come in one value, in the order printed, and each command in it is the
// line maker's text. Planted failure: a command joined by hand, or a line
// dropped.
func TestProjectWiringIsEveryLineInOneValue(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"eslint", "bare"}, Ignore: ".gragas/state.json", Line: markedLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []model.WiringLine{
		{Kind: model.WiringImport, Tool: "eslint", Text: "<the release's package>/eslint.json", Where: "the config of eslint at /extends, as a list"},
		{Kind: model.WiringInstall, Tool: "eslint", Text: "line<npm install --save-dev eslint>", Where: "a shell, run once, to get eslint"},
		{Kind: model.WiringHook, Tier: model.TierPreCommit, Text: "line<git -c core.quotePath=false diff --cached --name-only --relative --diff-filter=ACMR> | line<gragas query rules-for-files --files-from - --hook>", Where: rulesSays, Optional: true},
		{Kind: model.WiringHook, Tier: model.TierPreCommit, Text: "line<gragas check>", Where: "the pre-commit hook" + hookSays},
		{Kind: model.WiringHook, Tier: model.TierPrePush, Text: "line<gragas check>", Where: "the pre-push hook" + hookSays},
		{Kind: model.WiringCI, Text: "line<gragas check --fail-on " + string(model.GateUpgradeOwed) + " --fail-on " + string(model.GateInstalledFileDiffers) + ">", Where: "one step of your CI, after the install"},
		{Kind: model.WiringPointer, Text: coreapi.PointerLine, Where: "AGENTS.md, as the line that points the agent at the rules"},
		{Kind: model.WiringIgnore, Text: ".gragas/state.json", Where: ".gitignore"},
	}
	if len(got.Lines) != len(want) {
		t.Fatalf("lines = %+v", got.Lines)
	}
	for i := range want {
		if !reflect.DeepEqual(got.Lines[i], want[i]) {
			t.Errorf("line %d = %+v, want %+v", i, got.Lines[i], want[i])
		}
	}
	if len(got.Without) != 0 {
		t.Errorf("Without = %v", got.Without)
	}
}

// TestAToolWithNoAdapterGetsNoLineAndTheValueNamesIt: a tool this host has no
// adapter for gets no import and no install line, and is named once.
// Planted failure: an invented line for it, or an error that ends the run.
func TestAToolWithNoAdapterGetsNoLineAndTheValueNamesIt(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"nosuch", "nosuch"}, Ignore: ".gragas/state.json", Line: markedLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Without) != 1 || got.Without[0] != "nosuch" {
		t.Errorf("Without = %v", got.Without)
	}
	for _, l := range got.Lines {
		if l.Tool != "" {
			t.Errorf("a line for a tool with no adapter: %+v", l)
		}
	}
	if row := coreapi.WithoutAdapter(got); !strings.Contains(row, "nosuch") {
		t.Errorf("the row = %q", row)
	}
}

// TestAnAdapterWithNoWiringGetsNoLine: a tool whose manifest names no wiring is
// known and has no line, and is not said to lack an adapter.
func TestAnAdapterWithNoWiringGetsNoLine(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"bare"}, Ignore: ".gragas/state.json", Line: markedLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Without) != 0 || len(got.Lines) != 6 {
		t.Errorf("value = %+v", got)
	}
}

// TestAShellThatGivesNoLineForTheInstallStepGetsItInWords: in a shell where the
// line maker writes no line for a program other than gragas (model.ErrOtherProgram),
// the install step is said in words, each word quoted, and the wiring is whole;
// gragas's own lines are still the maker's. Planted failure: the run ends as
// a usage error, or the install line is left out.
func TestAShellThatGivesNoLineForTheInstallStepGetsItInWords(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	onlyGragas := func(argv []string) (string, error) {
		if argv[0] != "gragas" {
			return "", model.ErrOtherProgram
		}
		return markedLine(argv)
	}
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"eslint"}, Ignore: ".gragas/state.json", Line: onlyGragas,
	})
	if err != nil || len(got.Lines) != 7 {
		t.Fatalf("got %+v, err %v; want the whole wiring", got, err)
	}
	want := `run the program "npm" "install" "--save-dev" "eslint" (the program, then its words), by hand`
	if l := got.Lines[1]; l.Kind != model.WiringInstall || l.Text != want {
		t.Errorf("install line = %+v; want its words %s", l, want)
	}
	if l := got.Lines[3]; l.Text != "line<gragas check>" {
		t.Errorf("a gragas line = %+v; want the maker's", l)
	}
}

// TestAFormThatNamesNoToolReadsNoPlugin: with no tool named no plugin is
// opened, so a plugin not approved ends nothing; with a tool named it ends the
// run as an UnapprovedPlugin the caller says as not ready. Planted failure:
// the plugins are opened for a form that names none.
func TestAFormThatNamesNoToolReadsNoPlugin(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "held", Version: "1.0.0"}, func() *porttest.StandinPlugin {
		p := wiringPlugin("held", nil)
		p.OpenErr = port.ErrNotApproved
		return p
	}())
	ask := coreapi.ProjectWiringAsk{Root: root, Ignore: ".gragas/state.json", Line: markedLine}
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask)
	if err != nil || len(got.Lines) != 6 || len(got.Without) != 0 {
		t.Fatalf("no tool named: %+v, %v; want the six own lines and no error", got, err)
	}
	ask.Tools = []string{"eslint"}
	if _, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), ask); !errors.Is(err, port.ErrNotApproved) {
		t.Errorf("a tool named, a plugin not approved: %v; want ErrNotApproved", err)
	} else if _, ok := errors.AsType[*coreapi.UnapprovedPlugin](err); !ok {
		t.Errorf("got %v; want an UnapprovedPlugin", err)
	}
}

// TestAWordNoLineCanCarryEndsTheWiringNamingTheLine: a line maker that refuses
// an install word gives no value at all, and the error names the line.
func TestAWordNoLineCanCarryEndsTheWiringNamingTheLine(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	refuse := errors.New("a word no line can carry")
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"eslint"}, Ignore: ".gragas/state.json",
		Line: func([]string) (string, error) { return "", refuse },
	})
	if !errors.Is(err, refuse) || !strings.Contains(err.Error(), "install line of eslint") || len(got.Lines) != 0 {
		t.Errorf("got %+v, err %v", got, err)
	}
}

// TestTheDryRunPlanNamesTheToolsWithNoAdapterInOneRow: the plan of the project
// form carries one wiring row for them, and the files it writes are the same.
func TestTheDryRunPlanNamesTheToolsWithNoAdapterInOneRow(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	f.Wiring = model.ProjectWiring{Without: []string{"nosuch", "other"}}
	pl, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v", pl)
	}
	rows := 0
	for _, s := range pl.Plan.Sections {
		if s.Title == "wiring" {
			rows += len(s.Lines)
			if !strings.Contains(s.Lines[0], "nosuch, other") {
				t.Errorf("the row = %q", s.Lines[0])
			}
		}
	}
	if rows != 1 {
		t.Errorf("rows = %d, sections %+v", rows, pl.Plan.Sections)
	}
}

// TestThePointerLineNamesTheFourCommands: the line AGENTS.md carries names
// query, schema, status and explain by an id, each as an agent types it,
// and holds no character a screen does not show as written.
func TestThePointerLineNamesTheFourCommands(t *testing.T) {
	t.Parallel()
	for _, c := range []string{"`gragas query`", "`gragas schema`", "`gragas status`", "`gragas explain <id>`"} {
		if !strings.Contains(coreapi.PointerLine, c) {
			t.Errorf("the pointer line %q does not name %s", coreapi.PointerLine, c)
		}
	}
	if strings.ContainsFunc(coreapi.PointerLine, model.Unshowable) || strings.Contains(coreapi.PointerLine, "\n") {
		t.Errorf("the pointer line %q is not one line a screen shows as written", coreapi.PointerLine)
	}
}

// TestAnInstallIntoTheProjectSaysGragasNeedsOneOutside: the install line of a
// tool whose grant names a place below the project, a script's manifest or a
// path, says that gragas starts none there and where to name another; a tool
// found on the machine alone keeps the short words. Risk: a person who
// installs the tool as init says, and whose every check then finds none.
// Planted failure: the words said of no tool (the first two rows red) or of
// every tool (the last row red).
func TestAnInstallIntoTheProjectSaysGragasNeedsOneOutside(t *testing.T) {
	t.Parallel()
	const outside = "a shell in the project, run once, to get tool-a for your own runs. gragas starts no program below the project: install one outside it too, and name it under tool-paths in the settings file or in the tools file"
	for name, c := range map[string]struct {
		grant plugin.Program
		want  string
	}{
		"a script's manifest in the project": {plugin.Program{Script: &plugin.ProgramScript{ID: "tool-a", Manifest: "node_modules/tool-a/package.json"}}, outside},
		"a path in the project":              {plugin.Program{At: &plugin.ProgramAt{ID: "tool-a", Path: "node_modules/.bin/tool-a"}}, outside},
		"found on the machine alone":         {plugin.Program{Found: &plugin.ProgramFound{ID: "tool-a"}}, "a shell, run once, to get tool-a"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed("proj", map[string]string{})
			p := wiringPlugin("tool-a", &plugin.Wiring{Install: []string{"get", "tool-a"}})
			p.Facts.Programs = []plugin.Program{c.grant}
			w.PluginsOf().Install(string(root), model.PluginRef{Name: "tool-a", Version: "1.0.0"}, p)
			got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
				Root: root, Tools: []string{"tool-a"}, Ignore: ".gragas/state.yaml", Line: markedLine,
			})
			if err != nil {
				t.Fatal(err)
			}
			if l := got.Lines[0]; l.Kind != model.WiringInstall || l.Text != "line<get tool-a>" || l.Where != c.want {
				t.Errorf("install line = %+v; want the plugin's own line at %q", l, c.want)
			}
		})
	}
}

// TestProjectWiringTellsTheToolsThatRunOnlyBehindTheBlock: a tool whose config
// may load code, said or left out, and one that reads the project's dependency
// folder, are told in the order of their names; a tool whose manifest says its
// config loads none is not, and nor is a tool with no plugin.
// Risk: init names the block for a tool that runs without it, or keeps quiet
// about one that is refused.
func TestProjectWiringTellsTheToolsThatRunOnlyBehindTheBlock(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{})
	for tool, set := range map[string]func(*plugin.Tool){
		"says": func(m *plugin.Tool) { m.ConfigLoadsCode = new(true) },
		"left": func(m *plugin.Tool) { m.ConfigLoadsCode = nil },
		"deps": func(m *plugin.Tool) { m.ConfigLoadsCode, m.ResolveFrom = new(false), new("node_modules") },
		"data": func(m *plugin.Tool) { m.ConfigLoadsCode = new(false) },
	} {
		p := wiringPlugin(tool, nil)
		set(&p.Facts)
		w.PluginsOf().Install(string(root), model.PluginRef{Name: tool, Version: "1.0.0"}, p)
	}
	var got []string
	_, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"says", "none", "left", "deps", "data"}, Ignore: ".gragas/state.json", Line: markedLine,
		Behind: func(tool string) { got = append(got, tool) },
	})
	if want := []string{"deps", "left", "says"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("told %q, %v; want %q", got, err, want)
	}
}

// TestAnInstallStepWithAnAddressIsSaidWithoutIt: a plugin whose install words
// hold an address that may hold a login gets its step said in words, naming the
// tool and nothing of the address, and every other line is there. Planted
// failures: the wiring ended by it, and the step's words printed.
func TestAnInstallStepWithAnAddressIsSaidWithoutIt(t *testing.T) {
	t.Parallel()
	refusing := func(argv []string) (string, error) {
		if why := coreapi.AddressTyped(argv); why != "" {
			return "", errors.New(why)
		}
		return markedLine(argv)
	}
	for _, address := range []string{"git+https://host.example/x@v1", "https://someone:made-up@host.example/x"} {
		w, root := wiringWorld(t)
		p := wiringPlugin("tool-a", &plugin.Wiring{Install: []string{"get", address}})
		w.PluginsOf().Install(string(root), model.PluginRef{Name: "tool-a", Version: "1.0.0"}, p)
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: root, Tools: []string{"tool-a", "eslint"}, Ignore: ".gragas/state.json", Line: refusing,
		})
		if err != nil || len(got.Lines) != 9 {
			t.Fatalf("%s: %+v, %v, want the nine lines of two tools", address, got.Lines, err)
		}
		if l := got.Lines[2]; l.Kind != model.WiringInstall || !strings.HasPrefix(l.Text, "install tool-a by hand") || !strings.HasSuffix(l.Text, "so it is not shown") || strings.Contains(l.Text, "host.example") {
			t.Errorf("%s: %+v, want the step in words without the address", address, l)
		}
		if l := got.Lines[1]; l.Text != "line<npm install --save-dev eslint>" {
			t.Errorf("%s: %+v, want the other tool's own line", address, l)
		}
	}
}

// TestAToolCutInALoginIsNotNamed: a --tools value cut at a comma in a login is
// named by none of its pieces. Planted failure: each piece named as a tool with
// no adapter.
func TestAToolCutInALoginIsNotNamed(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"https://someone:made", "up", "too@host.example"}, Ignore: ".gragas/state.json", Line: markedLine,
	})
	if err != nil || len(got.Without) != 1 || got.Without[0] != "(not shown)" {
		t.Errorf("Without = %q, %v, want one that is not shown", got.Without, err)
	}
}

// TestAPluginsSettingRunLineAndBuildAreFilled: what a plugin says of a placed
// file, of its run and of what its install raises is printed with each
// placeholder filled.
// Risk: a line a person pastes with {build} or {version} still in it.
func TestAPluginsSettingRunLineAndBuildAreFilled(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{})
	run := "$(go tool {tool}) run"
	p := wiringPlugin("vet", &plugin.Wiring{
		Import:        &plugin.WiringImport{At: "/extends", Form: plugin.WiringFormString, Target: "{build}/base.json"},
		Install:       []string{"go", "get", "{source}@v{version}"},
		RunLine:       &run,
		InstallRaises: []plugin.InstallRaise{plugin.InstallRaiseGo},
	})
	p.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	p.Facts.Setting = &plugin.Setting{Argv: &plugin.SettingArgv{File: "vet.conf", Argv: []string{"--config", "{file}"}}}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "vet", Version: "1.0.0"}, p)
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"vet"}, Ignore: ".gragas/state.json", Line: markedLine,
		Source: "https://example.test/acme/book.git", Version: "0.9.0",
		Package: func(plugin.LocateNpm) (string, error) { return "@acme/rules", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[model.WiringKind]string{
		model.WiringImport:  "@acme/rules/base.json",
		model.WiringSetting: "line<--config .gragas/presets/vet/vet.conf>",
		model.WiringInstall: "line<go get example.test/acme/book@v0.9.0>",
		model.WiringRun:     "$(go tool vet) run",
	}
	for _, l := range got.Lines {
		if text, ok := want[l.Kind]; ok {
			if l.Text != text {
				t.Errorf("%s line = %q, want %q", l.Kind, l.Text, text)
			}
			delete(want, l.Kind)
		}
		if l.Kind == model.WiringInstall && !strings.Contains(l.Where, "raises the go line") {
			t.Errorf("install line goes in %q, want what it raises said", l.Where)
		}
	}
	if len(want) != 0 {
		t.Errorf("no line of %v", want)
	}
}

// TestTheReleaseFillsTheInstallAndExtendsLines: the pin's source and version
// and the package the release is published as are read from the form.
// Risk: an extends line that names no package the install puts there.
func TestTheReleaseFillsTheInstallAndExtendsLines(t *testing.T) {
	t.Parallel()
	tag, _ := parentRelease(followed(t))
	tag["package.json"] = `{"name": "@acme/rules", "version": "0.9.0"}`
	w, root, f := projectInitWorldOf(t, tag, "")
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	ask := f.Releasing(t.Context(), w.Ports(), root, coreapi.ProjectWiringAsk{})
	if ask.Source != f.Source || ask.Version != "0.9.0" || ask.Package == nil {
		t.Fatalf("ask = %+v, want the form's source and version and a package", ask)
	}
	name, err := ask.Package(plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"})
	if err != nil || name != "@acme/rules" {
		t.Errorf("Package = %q, %v, want @acme/rules", name, err)
	}
}

// TestThePrintedExtendsLineResolvesAfterTheFixtureInstall: the release is put
// where its install puts it, and the printed line names a file there.
// Risk: a line a person pastes that their tool cannot resolve.
func TestThePrintedExtendsLineResolvesAfterTheFixtureInstall(t *testing.T) {
	t.Parallel()
	tag, _ := parentRelease(followed(t))
	tag["package.json"] = `{"name": "@acme/rules", "version": "0.9.0"}`
	tag["presets/lint.json"] = "{}\n"
	w, root, f := projectInitWorldOf(t, tag, "")
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	p := wiringPlugin("lint", &plugin.Wiring{
		Import: &plugin.WiringImport{At: "/extends", Form: plugin.WiringFormString, Target: "{build}/presets/lint.json"},
	})
	p.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "lint", Version: "1.0.0"}, p)
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), f.Releasing(t.Context(), w.Ports(), root,
		coreapi.ProjectWiringAsk{Root: root, Tools: []string{"lint"}, Ignore: ".gragas/state.json", Line: markedLine}))
	if err != nil {
		t.Fatal(err)
	}
	installed := map[string]string{}
	for file, data := range tag {
		installed["node_modules/@acme/rules/"+file] = data
	}
	after := w.Seed("installed", installed)
	for _, l := range got.Lines {
		if l.Kind != model.WiringImport {
			continue
		}
		if _, err := w.Ports().Tree.Read(after, "node_modules/"+l.Text); err != nil {
			t.Errorf("the printed line %q resolves to no file: %v", l.Text, err)
		}
		return
	}
	t.Error("no extends line was printed")
}

// TestAFurtherPresetFilesImportLineIsFilled: each preset file that names an
// import gets its extends line, filled as the first's is.
// Risk: a line that names the file and not what the config extends.
func TestAFurtherPresetFilesImportLineIsFilled(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{})
	p := wiringPlugin("vet", &plugin.Wiring{Import: &plugin.WiringImport{At: "/extends", Form: plugin.WiringFormString, Target: "{build}/base.json"}})
	p.Facts.Preset = &plugin.ManifestPreset{Path: "base.json", More: []plugin.PresetExtra{
		{Path: "library.json", Import: &plugin.PresetImport{At: "/library", Form: plugin.WiringFormList, Target: "{build}/library.json"}},
		{Path: "unnamed.json"},
	}}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "vet", Version: "1.0.0"}, p)
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{Root: root, Tools: []string{"vet"}, Line: markedLine})
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range got.Lines {
		if l.Kind == model.WiringImport {
			lines = append(lines, l.Text)
		}
	}
	if want := []string{"<the release's package>/base.json", "<the release's package>/library.json"}; !slices.Equal(lines, want) {
		t.Errorf("import lines = %q, want %q", lines, want)
	}
}

// TestAModuleImportIsTwoLines: an import in the form module prints the import
// at the top of the config and the name in the exported list, the second
// import under a name of its own.
// Risk: a config that is a program is told to set a key it has not, and the
// preset is never read.
func TestAModuleImportIsTwoLines(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{})
	p := wiringPlugin("lint", &plugin.Wiring{
		Import: &plugin.WiringImport{Form: plugin.WiringFormModule, Target: "{build}/presets/base.js"},
	})
	p.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	p.Facts.Preset.More = []plugin.PresetExtra{{Path: "presets/app.json", Import: &plugin.PresetImport{Form: plugin.WiringFormModule, Target: "{build}/presets/app.js"}}}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: "lint", Version: "1.0.0"}, p)
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
		Root: root, Tools: []string{"lint"}, Ignore: ".gragas/state.json", Line: markedLine,
		Package: func(plugin.LocateNpm) (string, error) { return "@acme/rules", nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	top, list := "the top of the config of lint, among its imports", "the list the config of lint exports"
	want := []model.WiringLine{
		{Kind: model.WiringImport, Tool: "lint", Text: `import gragas from "@acme/rules/presets/base.js";`, Where: top},
		{Kind: model.WiringImport, Tool: "lint", Text: "...gragas,", Where: list},
		{Kind: model.WiringImport, Tool: "lint", Text: `import gragas2 from "@acme/rules/presets/app.js";`, Where: top},
		{Kind: model.WiringImport, Tool: "lint", Text: "...gragas2,", Where: list},
	}
	var imports []model.WiringLine
	for _, l := range got.Lines {
		if l.Kind == model.WiringImport {
			imports = append(imports, l)
		}
	}
	if !reflect.DeepEqual(imports, want) {
		t.Errorf("import lines = %+v, want %+v", imports, want)
	}
}
