package coreapi_test

import (
	"errors"
	"reflect"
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

// hookSays is what a hook line's place adds: check ends 0 on findings, so a
// hook that runs it as printed stops nothing.
const hookSays = ", where check lists the findings and ends 0: name with --fail-on the kinds to stop on"

func wiringWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{})
	st := w.PluginsOf()
	st.Install(string(root), model.PluginRef{Name: "eslint", Version: "1.0.0"}, wiringPlugin("eslint", &plugin.Wiring{
		Import:  &plugin.WiringImport{At: "/extends", Form: plugin.WiringFormList},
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
		{Kind: model.WiringImport, Tool: "eslint", Text: "presets/eslint.json", Where: "the config of eslint at /extends, as a list"},
		{Kind: model.WiringInstall, Tool: "eslint", Text: "line<npm install --save-dev eslint>", Where: "a shell, run once, to get eslint"},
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
	if len(got.Without) != 0 || len(got.Lines) != 5 {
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
	if err != nil || len(got.Lines) != 5 || len(got.Without) != 0 {
		t.Fatalf("no tool named: %+v, %v; want the five own lines and no error", got, err)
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
// help, status and explain by a path and by an id, each as an agent types it,
// and holds no character a screen does not show as written.
func TestThePointerLineNamesTheFourCommands(t *testing.T) {
	t.Parallel()
	for _, c := range []string{"`gragas --help`", "`gragas status`", "`gragas explain <path>`", "`gragas explain <id>`"} {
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
		if err != nil || len(got.Lines) != 8 {
			t.Fatalf("%s: %+v, %v, want the eight lines of two tools", address, got.Lines, err)
		}
		if l := got.Lines[2]; l.Kind != model.WiringInstall || !strings.HasPrefix(l.Text, "install tool-a by hand") || !strings.HasSuffix(l.Text, "so it is not shown") || strings.Contains(l.Text, "host.example") {
			t.Errorf("%s: %+v, want the step in words without the address", address, l)
		}
		if l := got.Lines[1]; l.Text != "line<npm install --save-dev eslint>" {
			t.Errorf("%s: %+v, want the other tool's own line", address, l)
		}
	}
}
