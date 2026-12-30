package coreapi

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

func holding(names ...string) wired {
	m := fstest.MapFS{}
	for _, name := range names {
		m[name] = &fstest.MapFile{}
	}
	return wired{repo: m}
}

func TestWiringPlaceOfAHook(t *testing.T) {
	t.Parallel()
	places := []string{"hooks/pre-commit", ".husky/pre-commit", ".git/hooks/pre-commit", ".pre-commit-config.yaml", "lefthook.yml"}
	for name, row := range map[string]struct {
		files wired
		want  model.WiringPlace
	}{
		"nothing": {
			holding(),
			model.WiringPlace{How: model.WiringAsLine, File: ".git/hooks/pre-commit", New: true, Executable: true},
		},
		"a husky dir":   {holding(".husky/pre-push"), model.WiringPlace{How: model.WiringAsLine, File: ".husky/pre-commit", New: true, Executable: true}},
		"a hook script": {holding("hooks/pre-commit"), model.WiringPlace{How: model.WiringAsLine, File: "hooks/pre-commit"}},
		"a hooks dir":   {holding("hooks/pre-push"), model.WiringPlace{How: model.WiringAsLine, File: "hooks/pre-commit", New: true, Executable: true}},
		"lefthook": {
			holding("lefthook.yml"),
			model.WiringPlace{How: model.WiringAsValue, File: "lefthook.yml", At: "/pre-commit/commands/k/run"},
		},
	} {
		if got := row.files.hook(model.TierPreCommit, "k", places); got != row.want {
			t.Errorf("%s: %+v, want %+v", name, got, row.want)
		}
	}
	if got := holding(".pre-commit-config.yaml").hook(model.TierPreCommit, "k", places); got.File != "" || got.Unknown == "" {
		t.Errorf("the pre-commit framework: %+v", got)
	}
}

func TestWiringPlaceInAGitWorktree(t *testing.T) {
	t.Parallel()
	got := holding(".git").hook(model.TierPreCommit, "k", nil)
	if got.File != "" || got.Unknown == "" {
		t.Errorf("a .git that is a file: %+v", got)
	}
}

func TestWiringPlaceOfCIAndConfig(t *testing.T) {
	t.Parallel()
	if got := holding().ci(); got.File != "" || got.Unknown == "" {
		t.Errorf("no CI: %+v", got)
	}
	if got := holding(".github/ISSUE_TEMPLATE/a.yml").ci(); got.File != "" {
		t.Errorf("issue forms are no CI: %+v", got)
	}
	if got := holding(".github/workflows/x.yml").ci(); got.File != ".github/workflows/gragas.yml" || !got.New {
		t.Errorf("GitHub: %+v", got)
	}
	config := &modelplugin.ToolConfig{Files: []string{"../out", "a.yml", "b.yml"}}
	if got := holding("b.yml").config(config, model.WiringAsValue, "/x"); got.File != "b.yml" || got.New {
		t.Errorf("the config that is there: %+v", got)
	}
	if got := holding().config(config, model.WiringAsValue, "/x"); got.File != "a.yml" || !got.New {
		t.Errorf("the first name in the folder: %+v", got)
	}
	below := &modelplugin.ToolConfig{Files: []string{"cfg/a.yml"}}
	if got := holding().config(below, model.WiringAsValue, "/x"); got.File != "cfg/a.yml" || !got.New {
		t.Errorf("a config in a folder: %+v", got)
	}
	if got := holding().config(nil, model.WiringAsValue, "/x"); got.Unknown == "" {
		t.Errorf("a plugin with no config: %+v", got)
	}
}

func TestWiringHookTimeAndOrder(t *testing.T) {
	t.Parallel()
	on := func(tool string, at model.RunPoint) model.Binding {
		return model.Binding{Tool: tool, Severity: model.SeverityError, RunPoint: at}
	}
	off := on("off", model.RunCommit)
	off.Severity = model.SeverityOff
	book := model.Book{Rules: []model.Rule{
		{ID: "go.a", Status: model.Active, Bindings: []model.Binding{
			on("a", model.RunPush), on("a", model.RunCommit), on("b", model.RunPush), on("c", model.RunLand), off,
		}},
		// a part the project does not follow moves no tool to the commit
		{ID: "ts.a", Status: model.Active, Bindings: []model.Binding{on("b", model.RunCommit)}},
	}}
	got := hookTiers(book, []project.Scope{project.DeclaredScope(book, []string{"part:go"})})
	if len(got) != 2 || got["a"] != model.TierPreCommit || got["b"] != model.TierPrePush {
		t.Errorf("hooks by run point: %v", got)
	}
	script := model.WiringPlace{How: model.WiringAsLine, File: "hooks/pre-commit"}
	lint := model.WiringLine{Kind: model.WiringHook, Tier: model.TierPreCommit, Text: "lint", Place: script}
	words := project.Words{HookFirstLine: HookStart(t)}
	lines := stopAtTheFirst([]model.WiringLine{lint}, words)
	if len(lines) != 2 || lines[0].Text != "set -e" || lines[0].Place.How != model.WiringAsFirst || lines[1].Text != "lint" {
		t.Errorf("a script stops at its first failure: %+v", lines)
	}
	if lines[0].Optional {
		t.Error("check reads a tracked script for set -e")
	}
	lint.Place.New = true
	lines = stopAtTheFirst([]model.WiringLine{lint}, words)
	if len(lines) != 3 || lines[0].Text != HookStart(t) || lines[0].Place.How != model.WiringAsHead {
		t.Errorf("a new script names its shell first: %+v", lines)
	}
	// without the words no first line is made, never an empty one, and the file
	// that would be given whole says why instead
	none := project.Words{}
	bare := stopAtTheFirst([]model.WiringLine{lint}, none)
	if len(bare) != 2 || bare[0].Text != "set -e" {
		t.Errorf("no first line without the words: %+v", bare)
	}
	files := withoutFirstLine([]model.WiringFile{{File: "hooks/pre-commit", Text: "set -e\nlint\n", Executable: true}}, none)
	if files[0].Text != "" || none.Missing() == "" || !strings.Contains(files[0].Unknown, none.Missing()) {
		t.Errorf("the file says why it is not given: %+v", files[0])
	}
	lint.Place.How = model.WiringAsValue
	if lines := stopAtTheFirst([]model.WiringLine{lint}, words); len(lines) != 1 {
		t.Errorf("a hook manager's entry: %+v", lines)
	}
}

func TestWiringPlaceThroughALink(t *testing.T) {
	t.Parallel()
	link := &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("../out")}
	for name, files := range map[string]wired{
		"a link that leads nowhere": {repo: fstest.MapFS{"a.json": link}},
		"a folder that is a link":   {repo: fstest.MapFS{"hooks": link}},
	} {
		at := "a.json"
		if name == "a folder that is a link" {
			at = "hooks/pre-commit"
		}
		if got := files.in(model.WiringAsValue, at, "/x"); got.New || got.File != "" || got.Unknown == "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestWiringStagedAndRealInstallWords(t *testing.T) {
	t.Parallel()
	command := "scan --staged"
	if _, why := hookLine("scan", command, model.TierPrePush, holding()); why != noStaged {
		t.Errorf("--staged at a push: %q", why)
	}
	if line, why := hookLine("scan", command, model.TierPreCommit, holding()); why != "" || line.Text != command {
		t.Errorf("--staged at a commit: %q %q", line.Text, why)
	}
	words := []string{"go", "get", "-modfile=tools/go.mod", "-tool", "example.test/a/v3@v{version}"}
	got, err := installText("go-vet", words, ProjectWiringAsk{Source: "https://example.test/r", Version: "3.0.0", Line: plainWords}, packageManager{})
	if err != nil || got != "go get -modfile=tools/go.mod -tool example.test/a/v3@v3.0.0" {
		t.Errorf("a path the manifest writes out: %q, %v", got, err)
	}
	if got, err := moduleFirst("t", []string{"go", "get", "-modfile=-p/go.mod"}, plainWords, holding()); err != nil || len(got) != 0 {
		t.Errorf("a folder that reads as an option: %+v, %v", got, err)
	}
}

// TestWiringPackagesNamedByHand: words that name the packages hold only what a line's words may hold, else the
// sentence stands without them.
func TestWiringPackagesNamedByHand(t *testing.T) {
	t.Parallel()
	yarn := packageManager{Name: managerYarn}
	for name, c := range map[string]struct {
		word    string
		version string
		named   string
	}{
		"filled":                 {"alpha@{version}", "3.0.0", ". Its packages are alpha@3.0.0"},
		"a hole with no release": {"alpha@{version}", "", ""},
		"a login in an address":  {"https://made-up:kumquat@host.example/a", "3.0.0", ""},
		"a word with no version": {"alpha", "3.0.0", ""},
		"a scope with none":      {"@made-up/alpha", "3.0.0", ""},
	} {
		words := []string{"npm", "install", "--legacy-peer-deps", c.word}
		got, err := installText("t", words, ProjectWiringAsk{Version: c.version, Line: plainWords}, yarn)
		if err != nil || !strings.HasPrefix(got, "install t by hand: ") || strings.Contains(got, "kumquat") {
			t.Errorf("%s: %q, %v", name, got, err)
		}
		if _, after, _ := strings.Cut(got, "yarn's"); after != c.named {
			t.Errorf("%s: after the reason %q, want %q", name, after, c.named)
		}
	}
}

func TestWiringModuleBeforeInstall(t *testing.T) {
	t.Parallel()
	words := []string{"go", "get", "-modfile=tools/go.mod", "-tool", "example.test/a/v3@v3.0.0"}
	texts := func(files wired) []string {
		lines, err := moduleFirst("go-vet", words, plainWords, files)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, l := range lines {
			out = append(out, l.Text)
		}
		return out
	}
	initLine := "go mod init -modfile=tools/go.mod tools"
	words = []string{"go", "get", "-modfile=tools.mod", "-tool", "example.test/a/v3@v3.0.0"}
	if got := texts(holding()); len(got) != 0 {
		t.Errorf("a module file at the root: %q", got)
	}
	words = []string{"go", "get", "-modfile=tools/go.mod", "-tool", "example.test/a/v3@v3.0.0"}
	if got := texts(holding()); !slices.Equal(got, []string{"mkdir -p tools", initLine}) {
		t.Errorf("no tools folder: %q", got)
	}
	if got := texts(holding("tools/x.go")); !slices.Equal(got, []string{initLine}) {
		t.Errorf("a folder without the module: %q", got)
	}
	if got := texts(holding("tools/go.mod")); len(got) != 0 {
		t.Errorf("the module is there: %q", got)
	}
}

// TestEveryWordOfAWiringIsMasked: each word of the value that a project, a
// plugin or a rulebook wrote is said through the list, and the value asked
// about is left as it was.
//
// Risk: the text form hides a listed name and the --json document gives it.
func TestEveryWordOfAWiringIsMasked(t *testing.T) {
	t.Parallel()
	in := model.ProjectWiring{
		From: "quux",
		Lines: []model.WiringLine{{
			Tool: "quux-lint", Text: "quux", Where: "quux",
			Place: model.WiringPlace{Unknown: "quux is a link"},
			Was:   &model.WiringLine{Tool: "quux-lint", Text: "quux", Where: "quux", Place: model.WiringPlace{File: "quux", At: "quux"}},
		}},
		Files:     []model.WiringFile{{File: "a", Unknown: "quux cannot be read"}},
		Without:   []string{"quux-a"},
		FromRules: []string{"quux-b"},
		NoHook:    []model.WiringNoHook{{Tool: "quux-c", Why: noCommand}, {Tool: "a", Why: "no run line: quux is no package's name"}},
		Proposed:  []string{"go (quux/go.mod)"},
		Remove:    []model.WiringRemoved{{File: "quux/hook", Line: 1, Command: "gragas guard quux"}},
		Plain:     []model.WiringPlain{{File: "quux.yml", Line: 1}},
		Unjudged:  []string{"quux.yml cannot be read"},
		Spoiled:   "in quux.yml, change step 1",
	}
	before, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(SaidWiring(func(s string) string { return strings.ReplaceAll(s, "quux", "***") }, in))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(got), "quux") {
		t.Errorf("a listed name stands in %s", got)
	}
	after, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("the value asked about changed: %s", after)
	}
}
