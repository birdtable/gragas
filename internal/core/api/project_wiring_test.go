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
		Root: root, Tools: []string{"eslint", "bare"}, Ignore: ".gragas/state.yaml", Line: markedLine,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []model.WiringLine{
		{Kind: model.WiringImport, Tool: "eslint", Text: "presets/eslint.json", Where: "the config of eslint at /extends, as a list"},
		{Kind: model.WiringInstall, Tool: "eslint", Text: "line<npm install --save-dev eslint>", Where: "a shell, run once, to get eslint"},
		{Kind: model.WiringHook, Tier: model.TierAgent, Text: coreapi.GuardEditLine, Where: "the agent's settings, as the hook that reads each edit"},
		{Kind: model.WiringHook, Tier: model.TierPreCommit, Text: "line<gragas check>", Where: "the pre-commit hook"},
		{Kind: model.WiringHook, Tier: model.TierPrePush, Text: "line<gragas check>", Where: "the pre-push hook"},
		{Kind: model.WiringCI, Text: "line<gragas check>", Where: "one step of your CI"},
		{Kind: model.WiringPointer, Text: "line<gragas status>", Where: "AGENTS.md, as the line that points the agent at the rules"},
		{Kind: model.WiringIgnore, Text: ".gragas/state.yaml", Where: ".gitignore"},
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
		Root: root, Tools: []string{"nosuch", "nosuch"}, Ignore: ".gragas/state.yaml", Line: markedLine,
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
		Root: root, Tools: []string{"bare"}, Ignore: ".gragas/state.yaml", Line: markedLine,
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
		Root: root, Tools: []string{"eslint"}, Ignore: ".gragas/state.yaml", Line: onlyGragas,
	})
	if err != nil || len(got.Lines) != 8 {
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
	ask := coreapi.ProjectWiringAsk{Root: root, Ignore: ".gragas/state.yaml", Line: markedLine}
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
		Root: root, Tools: []string{"eslint"}, Ignore: ".gragas/state.yaml",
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
	w, root, f := projectInitWorld(t, standIn(t))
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

// TestTheAgentHookLineNamesTheSettingsOfAnAllowedAgentFolder: the agent's
// hook line names .claude/settings.json, once, when the project allows the
// .claude folder however it is written, and no other line names a file. A
// folder gragas knows no settings file of, and a folder written to reach
// another place, name none: the lock chooses a row of the table and never
// makes a path. Risk: a check reads a file a lock points it at, or guesses a
// file a person may keep the line elsewhere. Planted failure: the folder
// joined into the path, or a file named for every folder.
func TestTheAgentHookLineNamesTheSettingsOfAnAllowedAgentFolder(t *testing.T) {
	t.Parallel()
	w, root := wiringWorld(t)
	for _, c := range []struct {
		name   string
		agents []string
		want   []string
	}{
		{"no agent folder", nil, nil},
		{".claude", []string{".claude"}, []string{".claude/settings.json"}},
		{".claude written twice and unclean", []string{"./.claude", ".claude/", ".claude"}, []string{".claude/settings.json"}},
		{"another agent's folder", []string{".cursor"}, nil},
		{"a folder that climbs out", []string{"../.claude", "../../etc"}, nil},
		{"a folder below another", []string{"x/.claude"}, nil},
	} {
		got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), coreapi.ProjectWiringAsk{
			Root: root, Ignore: ".gragas/state.yaml", Line: markedLine, Agents: c.agents,
		})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for _, l := range got.Lines {
			want := []string(nil)
			if l.Kind == model.WiringHook && l.Tier == model.TierAgent {
				want = c.want
			}
			if !slices.Equal(l.Files, want) {
				t.Errorf("%s: the %s %s line names %q, want %q", c.name, l.Kind, l.Tier, l.Files, want)
			}
		}
	}
}
