package coreapi

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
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
			asked := c.frame.ask(req)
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
			if !reflect.DeepEqual(got.Lines[0], c.turned) || c.frame.held != "" && got.Lines[1] != root || !slices.Equal(got.NotDone[0].Folders, c.held) {
				t.Errorf("answer turned to %+v, not done in %v", got.Lines, got.NotDone[0].Folders)
			}
		})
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
	got := fromTheRoot(model.ProjectCheck{}, project.Loaded{Folder: "svc"}, rules, judged)
	if !slices.Equal(got.Unread, []model.RuleID{"a.b.1"}) || len(got.NotChecked) != 2 ||
		!strings.HasSuffix(got.NotChecked[0].Msg, "not judged: a.b.1") || !strings.HasSuffix(got.NotChecked[1].Msg, "they are not judged: a.b.2") {
		t.Errorf("unread %v, rows %+v", got.Unread, got.NotChecked)
	}
	if got := fromTheRoot(model.ProjectCheck{}, project.Loaded{}, rules, judged); len(got.NotChecked) != 0 || len(got.Unread) != 0 {
		t.Errorf("at the root: %+v", got)
	}
}
