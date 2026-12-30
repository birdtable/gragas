package coreapi

import (
	"maps"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheSettingLineOfABuiltToolIsItsBuildsToSay: a tool whose build asked for a
// line gets no other setting line, and while a plugin of the release waits for its
// approval no tool with a build gets one. Risk: a person is given a line that the
// tool's own build then answers otherwise.
func TestTheSettingLineOfABuiltToolIsItsBuildsToSay(t *testing.T) {
	t.Parallel()
	setting := &plugin.Setting{Argv: &plugin.SettingArgv{File: "a.conf", Argv: []string{"--config", "{file}"}}}
	ask := ProjectWiringAsk{Line: plainWords, Tools: []string{"asked", "builds", "plain"}, Released: map[string]plugin.Tool{
		"asked":  {Tool: "asked", Setting: setting, Build: &plugin.ManifestBuild{}},
		"builds": {Tool: "builds", Setting: setting, Build: &plugin.ManifestBuild{}},
		"plain":  {Tool: "plain", Setting: setting},
	}}
	built := []model.WiringLine{{Kind: model.WiringImport, Tool: "asked"}}
	for name, c := range map[string]struct {
		brings *pluginsYes
		want   []string
	}{
		"no plugin is asked for": {nil, []string{"builds", "plain"}},
		"each is approved":       {&pluginsYes{}, []string{"builds", "plain"}},
		"one waits":              {&pluginsYes{open: []model.PluginRef{{Name: "builds", Version: "1.0.0"}}}, []string{"plain"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := sideOf(ask, wired{}, upgradeWrite{built: built, brings: c.brings}.builtSettings(ask))
			if err != nil {
				t.Fatal(err)
			}
			tools := map[string]bool{}
			for _, l := range got.lines {
				if l.Kind == model.WiringSetting {
					tools[l.Tool] = true
				}
			}
			if said := slices.Sorted(maps.Keys(tools)); !slices.Equal(said, c.want) {
				t.Errorf("setting lines for %v, want %v", said, c.want)
			}
		})
	}
}

// TestAGoneToolsBuiltFilesAreNamedByTheirFolder: of a tool the target does not
// ship, or ships and the project uses no more, and whose files were built, the
// folder of those files is said, in the config the project has. One whose files
// were not built keeps its own setting line, and one that stays has neither.
// Risk: a person is told to take out a line they never had, and the one that names
// a file which is gone stays.
func TestAGoneToolsBuiltFilesAreNamedByTheirFolder(t *testing.T) {
	t.Parallel()
	build := &plugin.ManifestBuild{}
	from := ProjectWiringAsk{Tools: []string{"dropped", "plain", "stays", "unused"}, Released: map[string]plugin.Tool{
		"dropped": {Tool: "dropped", Build: build, Config: &plugin.ToolConfig{Files: []string{"a.json", "b.json"}}},
		"plain":   {Tool: "plain"}, "stays": {Tool: "stays", Build: build}, "unused": {Tool: "unused", Build: build},
		"never": {Tool: "never", Build: build},
	}}
	to := ProjectWiringAsk{Tools: []string{"stays"}, Released: map[string]plugin.Tool{"stays": {}, "unused": {}}}
	lines, tools := goneFolders(from, to, holding("b.json"))
	if got := slices.Sorted(maps.Keys(tools)); !slices.Equal(got, []string{"dropped", "unused"}) || len(lines) != 2 {
		t.Fatalf("got %v and %+v; want the two that go and were built", got, lines)
	}
	if l := lines[0]; l.Text != ".gragas/presets/dropped/" || l.Place.File != "b.json" || l.Kind != model.WiringSetting {
		t.Errorf("got %+v; want the folder of its files, in the config that is there", l)
	}
	if lines[1].Place.Unknown == "" {
		t.Errorf("got %+v; want it to say that no config is known", lines[1])
	}
}

// TestOtherToolsAreThoseNoPackageUsesInEitherRelease: a tool is another part's
// where both releases give it to parts the project has none of. One that a release
// does not name is judged by the other, one with no parts is each project's, and
// with the packages not known there are none.
// Risk: a setting that holds this project is counted as another's.
func TestOtherToolsAreThoseNoPackageUsesInEitherRelease(t *testing.T) {
	t.Parallel()
	was := model.Book{ToolParts: map[string][]string{"any": nil, "both": {"web"}, "came": {"web"}, "held": {"web"}, "went": {"go"}}}
	now := model.Book{ToolParts: map[string][]string{"any": nil, "both": {"web"}, "came": {"go"}, "next": {"web"}, "went": {"web"}}}
	in := []project.Scope{{Parts: []string{"docs"}}, {Parts: []string{"go"}}}
	if got := otherTools(was, now, in, in); !slices.Equal(got, []string{"both", "held", "next"}) {
		t.Errorf("got %v", got)
	}
	if got := append(otherTools(was, now, nil, in), otherTools(was, now, in, nil)...); len(got) != 0 {
		t.Errorf("with packages that are not known: %v, want none", got)
	}
	if got := otherTools(model.Book{}, model.Book{ToolParts: map[string][]string{"next": {"web"}}}, in, in); !slices.Equal(got, []string{"next"}) {
		t.Errorf("with a release that gives no tool a part: %v", got)
	}
}

// TestEachHookScriptStopsAtTheFirstFailureWithNoTool: gragas's own hook lines are
// in both hooks, so each script holds set -e whatever tools a release has, and an
// upgrade has no such line to add or take out.
// Risk: a release brings the first tool of a hook, and its failure passes.
func TestEachHookScriptStopsAtTheFirstFailureWithNoTool(t *testing.T) {
	t.Parallel()
	own, err := ownLines(ProjectWiringAsk{Line: plainWords}, holding(), nil)
	if err != nil {
		t.Fatal(err)
	}
	stops := map[string]int{}
	for _, l := range stopAtTheFirst(own, project.Words{}) {
		if l.Place.How == model.WiringAsFirst && l.Text == "set -e" {
			stops[l.Tier]++
		}
	}
	if len(stops) != 2 || stops[model.TierPreCommit] != 1 || stops[model.TierPrePush] != 1 {
		t.Errorf("got %v; want one in each hook", stops)
	}
}

// TestALineThatHoldsTheTableIsThePlansToSay: of a tool whose command holds the
// release's table the setting line is given, and no run line and no hook line, since
// the plan has a section for the command. Risk: the one line that points such a tool
// at its file is said nowhere, or its command is given with the table left out.
func TestALineThatHoldsTheTableIsThePlansToSay(t *testing.T) {
	t.Parallel()
	tool := tabled()
	tool.Setting = &plugin.Setting{Argv: &plugin.SettingArgv{File: "a.conf", Argv: []string{"--config", "{file}"}}}
	ask := ProjectWiringAsk{Line: plainWords, Tools: []string{"lint"}, Released: map[string]plugin.Tool{"lint": tool}}
	got, err := sideOf(ask, wired{}, nil)
	if err != nil || len(got.lines) != 1 || got.lines[0].Kind != model.WiringSetting {
		t.Errorf("got %+v, %v; want the setting line alone", got.lines, err)
	}
}

// TestALineIsAnotherByWhatAPersonHasOfIt: a line that stands in another place is a
// changed one, though its text is the same, and a remark beside the place changes
// none. Risk: a line that has to move is not said, or each upgrade says one again
// whose remark was worded anew.
func TestALineIsAnotherByWhatAPersonHasOfIt(t *testing.T) {
	t.Parallel()
	line := func(at, where string) []model.WiringLine {
		return []model.WiringLine{{Kind: model.WiringSetting, Tool: "a", Text: "a.conf", Where: where, Place: model.WiringPlace{File: "a.json", At: at}}}
	}
	if added, changed, gone := pairedLines(line("/extends", "there"), line("/include", "there")); len(added)+len(gone) != 0 || len(changed) != 1 {
		t.Errorf("another place gives new %v, changed %v, gone %v; want one changed", added, changed, gone)
	}
	if added, changed, gone := pairedLines(line("/extends", "there"), line("/extends", "there, or elsewhere")); len(added)+len(changed)+len(gone) != 0 {
		t.Errorf("another remark gives new %v, changed %v, gone %v; want none", added, changed, gone)
	}
}

// TestTheLinesOfAnUpgradeAreForTheProjectsOwnFolder: in a project below the
// repository's root the files looked at are its own, a go.mod above it serves, and
// with none anywhere a Go checker has no run line and no hook line. Risk: a line
// names a file of another project, or a command that cannot work is given.
func TestTheLinesOfAnUpgradeAreForTheProjectsOwnFolder(t *testing.T) {
	t.Parallel()
	command := "{tool} ./..."
	needsModule := true
	tiers := TierTable{table: audit.Tiers{Wired: map[string][]string{model.TierPreCommit: {"lefthook.yml"}}}}
	ask := ProjectWiringAsk{Line: plainWords, Tiers: tiers, Tools: []string{"lint"}, Hooks: map[string]string{"lint": model.TierPreCommit}, Released: map[string]plugin.Tool{
		"lint": {Tool: "lint", Targets: []plugin.Target{plugin.TargetSource}, Wiring: &plugin.Wiring{Install: []string{"go", "install", "example.com/lint@v1.0.0"}, RunLine: &command, GoModule: &needsModule}},
	}}
	for name, c := range map[string]struct {
		files map[string]string
		lines int
		hook  string // the file the hook line goes in
	}{
		"a module above, its own hooks": {map[string]string{"go.mod": "module a\n", "svc/lefthook.yml": "pre-commit: {}\n"}, 2, "lefthook.yml"},
		"a module beside it, not above": {map[string]string{"other/go.mod": "module a\n", "svc/lefthook.yml": "pre-commit: {}\n"}, 0, ""},
		"its own module, its own hooks": {map[string]string{"svc/go.mod": "module a\n", "svc/lefthook.yml": "pre-commit: {}\n"}, 2, "lefthook.yml"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			write := upgradeWrite{r: upgradeRead{p: w.Ports(), l: project.Loaded{Root: w.Seed("/repo", c.files), Folder: "svc"}}}
			got, err := sideOf(ask, write.projectWired(), nil)
			if err != nil {
				t.Fatal(err)
			}
			hook := ""
			for _, l := range got.lines {
				if l.Kind == model.WiringHook {
					hook = l.Place.File
				}
			}
			if len(got.lines) != c.lines || hook != c.hook {
				t.Errorf("got %+v; want %d lines, the hook line in %q", got.lines, c.lines, c.hook)
			}
		})
	}
}

// TestAPlaceIsOpenForTheRulesInForceAlone: a place only a rule that is proposed or
// retired fills from is not said to be open. Risk: a person names places for rules
// that hold nothing.
func TestAPlaceIsOpenForTheRulesInForceAlone(t *testing.T) {
	t.Parallel()
	pin := model.Pin{Tags: []string{"part:std"}}
	for status, want := range map[model.Status]int{model.Active: 1, model.Trial: 1, model.Proposed: 0, model.Retired: 0} {
		book := model.Book{Rules: []model.Rule{{ID: "std.errors.2", Status: status, Bindings: []model.Binding{{Tool: "lint", Fills: map[string]any{"/deny": "views"}}}}}}
		book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where they lie", Example: `["a/**"]`}}
		if open, err := openPlaces(book, pin); err != nil || len(open) != want {
			t.Errorf("%s: open %v, %v; want %d", status, open, err, want)
		}
	}
}
