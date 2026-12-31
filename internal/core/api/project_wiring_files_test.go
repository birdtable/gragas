package coreapi

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// HookStart is the first line of a new hook's file, from
// testdata/hook-first-lines.txt, where it follows its name and a space.
func HookStart(t *testing.T) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), "hook-first-lines.txt")
	if err != nil {
		t.Fatal(err)
	}
	first, ok := strings.CutPrefix(strings.TrimSuffix(string(data), "\n"), "sh ")
	if !ok {
		t.Fatal("testdata/hook-first-lines.txt states no sh")
	}
	return first
}

// TestAWiringFileTakesAKeyAsItsPointerNamesIt: a key with / and ~ comes out of
// a new file's pointer as it went in. Risk: it lands under another name.
func TestAWiringFileTakesAKeyAsItsPointerNamesIt(t *testing.T) {
	t.Parallel()
	at := ordered.PointerOf("a/b~c", "~1")
	got := newFiles([]model.WiringLine{{Kind: model.WiringSetting, Text: "x", Place: model.WiringPlace{How: model.WiringAsValue, File: "tsconfig.json", At: at, New: true}}}, "")
	want := "{\n  \"a/b~c\": {\n    \"~1\": \"x\"\n  }\n}\n"
	if len(got) != 1 || got[0].Text != want {
		t.Errorf("%q: %+v, want %q", at, got, want)
	}
}

func TestWiringNewFiles(t *testing.T) {
	t.Parallel()
	line := func(kind model.WiringKind, how model.WiringHow, file, at, text string) model.WiringLine {
		return model.WiringLine{Kind: kind, Text: text, Place: model.WiringPlace{How: how, File: file, At: at, New: true}}
	}
	hook := func(how model.WiringHow, text string) model.WiringLine {
		l := line(model.WiringHook, how, "hooks/pre-commit", "", text)
		l.Place.Executable = true
		return l
	}
	lines := []model.WiringLine{
		line(model.WiringImport, model.WiringAsImport, "eslint.config.mjs", "", `import gragas from "a/eslint.mjs";`),
		line(model.WiringImport, model.WiringAsExported, "eslint.config.mjs", "", "...gragas,"),
		line(model.WiringImport, model.WiringAsEntry, "tsconfig.json", "/extends", "a/tsconfig.json"),
		line(model.WiringSetting, model.WiringAsValue, "tsconfig.json", "/compilerOptions/a~1b", "x"),
		hook(model.WiringAsHead, HookStart(t)),
		hook(model.WiringAsFirst, "set -e"),
		hook(model.WiringAsLine, "eslint ."),
		hook(model.WiringAsLine, "gragas check"),
		line(model.WiringCI, model.WiringAsEntry, ".github/workflows/gragas.yml", "/jobs/gragas/steps", "gragas check --ci"),
		line(model.WiringImport, model.WiringAsEntry, "sgconfig.yml", "/ruleDirs", ".gragas/presets/a"),
		line(model.WiringImport, model.WiringAsEntry, "sgconfig.yml", "/ruleDirs", "true"),
		line(model.WiringImport, model.WiringAsValue, ".markdownlint.jsonc", "/extends", ".gragas/presets/a.jsonc"),
		{Kind: model.WiringImport, Text: "a", Place: model.WiringPlace{How: model.WiringAsEntry, File: "there.yml", At: "/ruleDirs"}},
	}
	want := []model.WiringFile{
		{File: "eslint.config.mjs", Text: "import gragas from \"a/eslint.mjs\";\n\nexport default [\n  ...gragas,\n];\n"},
		{File: "tsconfig.json", Text: "{\n  \"compilerOptions\": {\n    \"a/b\": \"x\"\n  },\n" +
			"  \"extends\": [\n    \"a/tsconfig.json\"\n  ]\n}\n"},
		{File: "hooks/pre-commit", Text: HookStart(t) + "\nset -e\neslint .\ngragas check\n", Executable: true},
		{File: ".github/workflows/gragas.yml", Text: "the workflow\n"},
		{File: "sgconfig.yml", Text: "ruleDirs:\n  - .gragas/presets/a\n  - \"true\"\n"},
		{File: ".markdownlint.jsonc", Text: "{\n  \"extends\": \".gragas/presets/a.jsonc\"\n}\n"},
	}
	got := newFiles(lines, "the workflow\n")
	if len(got) != len(want) {
		t.Fatalf("files: %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s:\n%q %q\nwant\n%q %q", want[i].File, got[i].Text, got[i].Unknown, want[i].Text, want[i].Unknown)
		}
	}
	// check finds every line of a file that was saved whole
	for _, f := range got {
		for _, l := range lines {
			if l.Place.File == f.File && f.Text != "" && l.Kind == model.WiringHook && l.Place.How != model.WiringAsHead &&
				!holdsLine(f.Text, l.Text, "") {
				t.Errorf("%s does not hold %q", f.File, l.Text)
			}
		}
	}
}

// TestABuildsLinesAreInTheWholeFiles: a build's lines come after the files are made, and the files are made
// again with them; a hook held back stays held back, and a CI file is still not given whole. Planted failure: the
// files left as they were.
func TestABuildsLinesAreInTheWholeFiles(t *testing.T) {
	t.Parallel()
	at := func(how model.WiringHow, text string) model.WiringLine {
		return model.WiringLine{Kind: model.WiringImport, Tool: "a", Text: text, Place: model.WiringPlace{How: how, File: "eslint.config.mjs", New: true}}
	}
	change := &Change{ways: &lineWays{"a": {at(model.WiringAsImport, "import a;"), at(model.WiringAsExported, "...a,")}}}
	hook := model.WiringFile{File: "hooks/pre-commit", Unknown: "held", Executable: true}
	flow := model.WiringFile{File: ".github/workflows/gragas.yml", Unknown: noCI}
	got := change.OneWayIn(model.ProjectWiring{
		Lines: []model.WiringLine{
			{Kind: model.WiringHook, Text: "a", Place: model.WiringPlace{How: model.WiringAsLine, File: hook.File, New: true, Executable: true}},
			{Kind: model.WiringCI, Text: "gragas check --ci", Place: model.WiringPlace{How: model.WiringAsEntry, File: flow.File, At: "/jobs/gragas/steps", New: true}},
		},
		Files: []model.WiringFile{hook, flow},
	}).Files
	want := []model.WiringFile{{File: "eslint.config.mjs", Text: "import a;\n\nexport default [\n  ...a,\n];\n"}, hook, flow}
	if !slices.Equal(got, want) {
		t.Errorf("files: %+v, want %+v", got, want)
	}
}

// TestABuildLeavesTheCIFilesAsTheyWere: a CI file is one shipped text and not made of its lines, so a build that adds
// a line to another file changes neither the new one nor the one that goes in place of a file already there. Planted
// failure: the CI file made again of its lines; the one in place of another left out.
func TestABuildLeavesTheCIFilesAsTheyWere(t *testing.T) {
	t.Parallel()
	config := model.WiringLine{Kind: model.WiringImport, Tool: "a", Text: "import a;", Place: model.WiringPlace{How: model.WiringAsImport, File: "eslint.config.mjs", New: true}}
	for name, c := range map[string]struct {
		file model.WiringFile
		new  bool
	}{
		"a new one":                {file: model.WiringFile{File: ".github/workflows/gragas.yml", Text: "the workflow\n"}, new: true},
		"one in place of another":  {file: model.WiringFile{File: ".github/workflows/gragas.yml", Text: "the workflow\n", Instead: true}},
		"one gragas does not make": {file: model.WiringFile{File: ".gitlab-ci.yml", Unknown: noCI}, new: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			change := &Change{ways: &lineWays{"a": {config}}}
			got := change.OneWayIn(model.ProjectWiring{
				Lines: []model.WiringLine{{Kind: model.WiringCI, Text: "gragas check --ci", Place: model.WiringPlace{How: model.WiringAsEntry, File: c.file.File, New: c.new}}},
				Files: []model.WiringFile{c.file},
			}).Files
			if len(got) != 2 || got[0].File != config.Place.File || got[1] != c.file {
				t.Errorf("files: %+v, want the config and %+v", got, c.file)
			}
		})
	}
}

// TestABuildLeavesTheWeeklyWorkflow: no line goes into the workflow that asks for a newer release, and a build that
// makes the files again leaves it whole, after the others. Risk: init makes the file and never prints it. Planted
// failure: the files made again of the lines alone.
func TestABuildLeavesTheWeeklyWorkflow(t *testing.T) {
	t.Parallel()
	config := model.WiringLine{Kind: model.WiringImport, Tool: "a", Text: "import a;", Place: model.WiringPlace{How: model.WiringAsImport, File: "eslint.config.mjs", New: true}}
	check := model.WiringFile{File: ".github/workflows/gragas.yml", Text: "the workflow\n"}
	weekly := model.WiringFile{File: ".github/workflows/gragas-upgrade.yml", Text: "the weekly one\n"}
	change := &Change{ways: &lineWays{"a": {config}}}
	got := change.OneWayIn(model.ProjectWiring{
		Lines: []model.WiringLine{{Kind: model.WiringCI, Text: "gragas check --ci", Place: model.WiringPlace{How: model.WiringAsEntry, File: check.File, New: true}}},
		Files: []model.WiringFile{check, weekly},
	}).Files
	if len(got) != 3 || got[0].File != config.Place.File || got[1] != check || got[2] != weekly {
		t.Errorf("files: %+v, want the config, %+v and %+v", got, check, weekly)
	}
}

// TestABuildBringsNoWorkflowBack: init gives no whole workflow where a step spoils the line a CI file has, and a build
// that makes the files again gives none either. Planted failure: the workflow made again of the CI line.
func TestABuildBringsNoWorkflowBack(t *testing.T) {
	t.Parallel()
	config := model.WiringLine{Kind: model.WiringImport, Tool: "a", Text: "import a;", Place: model.WiringPlace{How: model.WiringAsImport, File: "eslint.config.mjs", New: true}}
	change := &Change{ways: &lineWays{"a": {config}}}
	got := change.OneWayIn(model.ProjectWiring{
		Lines:   []model.WiringLine{{Kind: model.WiringCI, Text: "gragas check --ci", Place: model.WiringPlace{How: model.WiringAsEntry, File: ".github/workflows/gragas.yml", New: true}}},
		Spoiled: "in .github/workflows/test.yml, change step 1",
	}).Files
	if len(got) != 1 || got[0].File != config.Place.File {
		t.Errorf("files: %+v, want the config alone", got)
	}
}

func TestWiringToolsWithoutTheFlag(t *testing.T) {
	t.Parallel()
	rule := func(id model.RuleID, status model.Status, bound ...model.Binding) model.Rule {
		return model.Rule{ID: id, Status: status, Bindings: bound}
	}
	bound := func(tool string, severity model.Severity) model.Binding {
		return model.Binding{Tool: tool, Severity: severity, RunPoint: model.RunLand}
	}
	book := model.Book{
		ToolParts: map[string][]string{"elsewhere": {"web"}},
		Rules: []model.Rule{
			rule("go.a.1", model.Active, bound("b", model.SeverityError), bound("off", model.SeverityOff)),
			rule("go.a.2", model.Active, bound("a", model.SeverityError), bound("b", model.SeverityError), bound("elsewhere", model.SeverityError)),
			rule("web.a.1", model.Active, bound("not-taken", model.SeverityError)),
		},
	}
	if got := usedTools(book, []project.Scope{project.DeclaredScope(book, []string{"part:go"})}); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("tools: %v", got)
	}
}
