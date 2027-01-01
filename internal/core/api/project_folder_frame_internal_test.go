package coreapi

import (
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestFrameTurnsABuildAndItsAnswer. Risk: a tool is asked in folders it does
// not count from, so what is placed matches nothing, or the answer's folders
// are not the ones check holds.
func TestFrameTurnsABuildAndItsAnswer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		frame          frame
		held, asked    []string
		line, turned   plugin.AddLine
		rootLineFolder string
	}{
		"check, a tool that counts from the project": {
			frame: frame{held: "svc"}, held: []string{"svc", "svc/web"}, asked: []string{"", "web"},
			line:           plugin.AddLine{Folder: "web", File: "web/app.json"},
			turned:         plugin.AddLine{Folder: "svc/web", File: "svc/web/app.json"},
			rootLineFolder: "svc",
		},
		"init, a tool that counts from the repository": {
			frame: frame{added: "svc"}, held: []string{"", "web"}, asked: []string{"svc", "svc/web"},
			line:   plugin.AddLine{Folder: "svc/web", File: "svc/web/app.json"},
			turned: plugin.AddLine{Folder: "web", File: "web/app.json"},
		},
		"at the root": {
			held: []string{"", "web"}, asked: []string{"", "web"},
			line:   plugin.AddLine{Folder: "web", File: "web/app.json"},
			turned: plugin.AddLine{Folder: "web", File: "web/app.json"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			req := plugin.BuildRequest{LeftOut: []plugin.RuleLeftOut{{Folders: slices.Clone(c.held)}}}
			for _, dir := range c.held {
				req.Packages = append(req.Packages, plugin.BuildPackage{Folder: dir})
			}
			asked, _ := c.frame.ask(req)
			var folders []string
			for i, p := range asked.Packages {
				folders = append(folders, p.Folder)
				if req.Packages[i].Folder != c.held[i] {
					t.Errorf("the request asked from was changed: %v", req.Packages[i].Folder)
				}
			}
			if !slices.Equal(folders, c.asked) || !slices.Equal(asked.LeftOut[0].Folders, c.asked) || !slices.Equal(req.LeftOut[0].Folders, c.held) {
				t.Errorf("asked in %v, left out in %v", folders, asked.LeftOut[0].Folders)
			}
			got := c.frame.answer(plugin.BuildResponse{
				Lines:   []plugin.AddLine{c.line, {File: "root.cfg"}},
				NotDone: []plugin.NotDone{{Folders: slices.Clone(c.asked)}},
			})
			root := plugin.AddLine{Folder: c.rootLineFolder, File: "root.cfg"}
			if !reflect.DeepEqual(got.Lines[0], c.turned) || got.Lines[1] != root || !slices.Equal(got.NotDone[0].Folders, c.held) {
				t.Errorf("answer turned to %+v, not done in %v", got.Lines, got.NotDone[0].Folders)
			}
		})
	}
}

// TestFrameLeadsALineToTheProjectsOwnFiles. Risk: a tool that counts from the
// repository writes a package's line up to the root's .gragas, where a project
// in a folder keeps nothing, so the line loads nothing.
func TestFrameLeadsALineToTheProjectsOwnFiles(t *testing.T) {
	t.Parallel()
	const built = ".gragas/presets/a/a.json"
	for name, c := range map[string]struct {
		frame       frame
		line, wants plugin.AddLine
	}{
		"check, a package below the project's folder": {
			frame: frame{below: "svc"},
			line:  plugin.AddLine{Folder: "svc/web", File: "svc/web/app.json", Target: "../../" + built},
			wants: plugin.AddLine{Folder: "svc/web", File: "svc/web/app.json", Target: "../" + built},
		},
		"init, the package in the project's own folder": {
			frame: frame{added: "svc", below: "svc"},
			line:  plugin.AddLine{Folder: "svc", File: "svc/app.json", Target: "../" + built},
			wants: plugin.AddLine{File: "app.json", Target: "./" + built},
		},
		"the line of the project's own folder is from there already": {
			frame: frame{below: "svc"},
			line:  plugin.AddLine{File: "app.json", Target: "./" + built},
			wants: plugin.AddLine{File: "app.json", Target: "./" + built},
		},
		"a target that is no file gragas places": {
			frame: frame{below: "svc"},
			line:  plugin.AddLine{Folder: "svc/web", File: "svc/web/app.json", Target: "a-package"},
			wants: plugin.AddLine{Folder: "svc/web", File: "svc/web/app.json", Target: "a-package"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := c.frame.answer(plugin.BuildResponse{Lines: []plugin.AddLine{c.line}})
			if got.Lines[0] != c.wants {
				t.Errorf("turned to %+v, want %+v", got.Lines[0], c.wants)
			}
		})
	}
}

// noRepository is a tree that finds no repository around a folder.
type noRepository struct{ port.Tree }

func (noRepository) Locate(string, string) (model.Root, error) { return "", fs.ErrNotExist }

// TestFrameForKnowsTheProjectsFolder. Risk: check asks a tool that counts from
// the repository in a frame that knows no project folder, so no line is turned.
func TestFrameForKnowsTheProjectsFolder(t *testing.T) {
	t.Parallel()
	o := ownSettings{tree: noRepository{}, folder: "svc", folders: map[string]string{"a": countsRepository}}
	if got, err := o.frameFor("a"); err != nil || got != (frame{below: "svc"}) {
		t.Errorf("in a folder: %+v, %v", got, err)
	}
	o.folder = "."
	if got, err := o.frameFor("a"); err != nil || got != (frame{}) {
		t.Errorf("at the root: %+v, %v", got, err)
	}
}

// TestTheReadersFileSaysWhereEachToolCountsFrom. Risk: a tool is dropped from
// the table, or a word nobody reads stands in it and the tool is served wrong.
func TestTheReadersFileSaysWhereEachToolCountsFrom(t *testing.T) {
	t.Parallel()
	got, err := toolFolders([]byte(`{"folders":{"a":"project","b":"repository"}}`))
	if err != nil || !reflect.DeepEqual(got, map[string]string{"a": "project", "b": "repository"}) {
		t.Errorf("read %v, %v", got, err)
	}
	if _, err := toolFolders([]byte(`{"folders":{"a":"here"}}`)); err == nil {
		t.Error("a folder that is neither is taken")
	}
}

// TestCheckNamesTheRulesMeantFromTheRoot. Risk: in a folder, a rule about the
// repository's workflows reads as held though no file it names is looked at.
func TestCheckNamesTheRulesMeantFromTheRoot(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "a.b.1", Strength: model.Must, Files: []string{".github/workflows/*.yml"}},
		{ID: "a.b.2", Strength: model.Should, Files: []string{"**/.github/workflows/*.yml", "**/*.go"}},
		{ID: "a.b.3", Strength: model.Must, Files: []string{"**/*.go"}},
		{ID: "a.b.4", Strength: model.Must, Files: []string{".github/dependabot.yml"}},
	}
	judged := func(id model.RuleID) bool { return id != "a.b.4" }
	got := fromTheRoot(model.ProjectCheck{}, project.Loaded{Folder: "svc"}, rules, judged, nil)
	if !slices.Equal(got.Unread, []model.RuleID{"a.b.1"}) || len(got.NotChecked) != 2 ||
		!strings.HasSuffix(got.NotChecked[0].Msg, "not judged: a.b.1") || !strings.HasSuffix(got.NotChecked[1].Msg, "they are not judged: a.b.2") {
		t.Errorf("unread %v, rows %+v", got.Unread, got.NotChecked)
	}
	if got := fromTheRoot(model.ProjectCheck{}, project.Loaded{}, rules, judged, nil); len(got.NotChecked) != 0 || len(got.Unread) != 0 {
		t.Errorf("at the root: %+v", got)
	}
}

// entryBuild is a request of one package in svc with one entry of one rule.
func entryBuild(files, exempt []string) plugin.BuildRequest {
	return plugin.BuildRequest{Packages: []plugin.BuildPackage{{Folder: "svc", Entries: []plugin.BuildEntry{
		{Rules: []string{"a.b.1"}, Files: files, Exempt: exempt},
	}}}}
}

// TestFrameWritesGlobsFromTheRepositorysRoot. Risk: the built file of a tool
// that counts from the repository holds a glob that means other files than the
// rule does.
func TestFrameWritesGlobsFromTheRepositorysRoot(t *testing.T) {
	t.Parallel()
	globs := []string{"*.go", "**/*.go", "*/src/**", "src/**", ".github/**"}
	req := entryBuild(slices.Clone(globs), []string{"src/gen/**"})
	asked, not := frame{below: "svc"}.ask(req)
	e := asked.Packages[0].Entries[0]
	if len(not) != 0 || !slices.Equal(e.Files, []string{"svc/*.go", "svc/**/*.go", "svc/*/src/**", "svc/src/**", ".github/**"}) || !slices.Equal(e.Exempt, []string{"svc/src/gen/**"}) {
		t.Fatalf("turned: %v, %v, %v", e.Files, e.Exempt, not)
	}
	if !slices.Equal(req.Packages[0].Entries[0].Files, globs) || req.Packages[0].Entries[0].Exempt[0] != "src/gen/**" {
		t.Error("the request was changed")
	}
	cut := project.InFolder("svc", project.PathGlob)
	for i, g := range globs {
		for _, at := range []string{"svc/a.go", "svc/src/a.go", "svc/x/src/a.go", "svc2/src/a.go", "a.go", "src/a.go", ".github/w.yml", "svc/.github/w.yml"} {
			if project.PathGlob(e.Files[i], at) != cut(g, at) {
				t.Errorf("%s on %s: the tool has %v", g, at, project.PathGlob(e.Files[i], at))
			}
		}
	}
	if asked, not := (frame{held: "svc"}).ask(req); len(not) != 0 || !slices.Equal(asked.Packages[0].Entries[0].Files, globs) {
		t.Errorf("a tool that counts from the project: %v, %v", asked.Packages[0].Entries[0].Files, not)
	}
}

// TestFrameSendsNoGlobItCannotWrite. Risk: a glob character in the project's
// folder makes a glob mean more, or an entry with no glob holds everywhere.
func TestFrameSendsNoGlobItCannotWrite(t *testing.T) {
	t.Parallel()
	for name, req := range map[string]plugin.BuildRequest{"files": entryBuild([]string{"src/**"}, nil), "exempt": entryBuild(nil, []string{"src/**"})} {
		asked, not := frame{below: "s[c"}.ask(req)
		if len(asked.Packages[0].Entries) != 0 || len(not) != 1 || not[0].Rule != "a.b.1" || !slices.Equal(not[0].Folders, []string{"svc"}) {
			t.Errorf("%s: sent %v, said %v", name, asked.Packages[0].Entries, not)
		}
	}
	if asked, not := (frame{below: "s[c"}).ask(entryBuild(nil, nil)); len(not) != 0 || len(asked.Packages[0].Entries) != 1 {
		t.Errorf("an entry with no glob: %v, %v", asked.Packages[0].Entries, not)
	}
}

// TestCheckNamesWhatAProjectsFolderKeepsFromItsRules. Risk: a rule that
// reaches no file, or that no built file can hold, is read as a pass.
func TestCheckNamesWhatAProjectsFolderKeepsFromItsRules(t *testing.T) {
	t.Parallel()
	bound := []model.Binding{{Tool: "a", Key: "k"}}
	rules := []model.Rule{
		{ID: "a.b.1", Strength: model.Must, Bindings: bound, Scope: &model.RuleScope{Paths: []string{".github/**"}}},
		{ID: "a.b.2", Bindings: bound, Exemptions: []model.Exemption{{Paths: []string{".github/**"}}}},
		{ID: "a.b.3", Strength: model.Must, Bindings: bound, Scope: &model.RuleScope{Paths: []string{"src/**"}}},
	}
	all := func(model.RuleID) bool { return true }
	folders := map[string]string{"a": countsRepository}
	got := fromTheRoot(model.ProjectCheck{}, project.Loaded{Folder: "s*c"}, rules, all, folders)
	var said []string
	for _, n := range got.NotChecked {
		said = append(said, n.Msg)
	}
	text := strings.Join(said, "\n")
	for _, want := range []string{"not judged: a.b.1\n", "lift nothing here: a.b.2", "glob character, so these rules are not judged: a.b.3"} {
		if !strings.Contains(text+"\n", want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
	if !slices.Equal(got.Unread, []model.RuleID{"a.b.1", "a.b.3"}) {
		t.Errorf("unread: %v", got.Unread)
	}
	if got := fromTheRoot(model.ProjectCheck{}, project.Loaded{Folder: "svc"}, rules[2:], all, folders); len(got.NotChecked) != 0 {
		t.Errorf("a plain folder: %v", got.NotChecked)
	}
}

// TestCompareReadsTheGlobsTheBuiltFileHolds. Risk: check hands a tool that
// counts from the repository other globs than its built file has, and the
// project's own config is found weaker or covering where it is not.
func TestCompareReadsTheGlobsTheBuiltFileHolds(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "server.a.1", Status: model.Active, Scope: &model.RuleScope{Paths: []string{"src/**"}},
		Bindings: []model.Binding{{Tool: "standin", Target: model.TargetType(plugin.TargetSource), Key: "k", Severity: model.SeverityError, Rung: 1}}}}}
	w := porttest.NewWorld(t)
	for from, want := range map[string]string{countsRepository: "svc/src/**", countsProject: "src/**"} {
		c := placedCheck{tree: noRepository{}, read: &pinnedRelease{whole: model.Whole(book)}, l: project.Loaded{Folder: "svc"}, from: toPlace{targets: map[string][]plugin.Target{"standin": {plugin.TargetSource}}},
			units: []unit{{dir: "svc", root: "svc", scope: project.Scope{Parts: []string{"server"}}}}}
		c.ask.Plugins.Plugins, c.ask.Plugins.Root = noPlugins{}, w.Seed("/proj-"+from, nil)
		c.ask.Readers.Folders = map[string]string{"standin": from}
		req, _, err := c.compareRequest(t.Context(), "standin", nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(req.Packages) != 1 || len(req.Packages[0].Entries) != 1 || !slices.Equal(req.Packages[0].Entries[0].Files, []string{want}) {
			t.Errorf("from the %s: compare is handed %+v, want %s", from, req.Packages, want)
		}
	}
}

// TestTheReadersFileSaysWhichToolsWereShownInAFolder. Risk: a name that is
// served nowhere stands in the list, or the list is not read.
func TestTheReadersFileSaysWhichToolsWereShownInAFolder(t *testing.T) {
	t.Parallel()
	folders := map[string]string{"a": "project"}
	got, err := shownTools([]byte(`{"shown_in_folders":["a"]}`), folders)
	if err != nil || !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("read %v, %v", got, err)
	}
	if _, err := shownTools([]byte(`{"shown_in_folders":["b"]}`), folders); err == nil {
		t.Error("a tool that folders does not hold is taken")
	}
}
