package coreapi

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheLinesABuildAnswersAreSaidAtTheirPlaces: one row a line, never twice,
// and a listed name in a target is held back.
func TestTheLinesABuildAnswersAreSaidAtTheirPlaces(t *testing.T) {
	t.Parallel()
	listed := plugin.AddLine{File: "a.yml", At: "/extends", Form: plugin.LineFormList, Target: "gragas-listed.yml"}
	answered := []plugin.AddLine{
		listed, listed,
		{Folder: "web", File: "web/b.yml", At: "/include", Form: plugin.LineFormString, Target: "{build}/base.yml"},
		{File: "c.config.mjs", Form: plugin.LineFormModule, Target: "{build}/index.mjs"},
	}
	lines, err := builtLines(plugin.Tool{Tool: "lint"}, answered, "made-up", wired{repo: fstest.MapFS{}})
	if err != nil {
		t.Fatal(err)
	}
	var to toPlace
	noteLines(lines, &to)
	held := func(s string) string { return strings.ReplaceAll(s, "listed", "***") }
	var got []string
	for _, said := range to.said {
		got = append(got, said(held))
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{"it holds a listed name", "a.yml", "made-up/base.yml", "web/b.yml", "made-up/index.mjs", "...gragas,"} {
		if !strings.Contains(all, want) {
			t.Errorf("no row holds %q in\n%s", want, all)
		}
	}
	if len(got) != 4 || strings.Contains(all, "gragas-listed") {
		t.Errorf("want four rows and the listed name held back:\n%s", all)
	}
}

// TestWithNoBuildOneLineSaysTheLinesComeLater: with the plugin not approved no
// line is guessed, and none is left out in silence.
func TestWithNoBuildOneLineSaysTheLinesComeLater(t *testing.T) {
	t.Parallel()
	o := ownSettings{release: &pluginsYes{open: []model.PluginRef{{}}}, again: "gragas init", say: asIs, ways: &lineWays{}}
	files := []project.PlaceFile{{Tool: "lint", Name: "a"}, {Tool: "lint", Name: "b"}}
	out, err := o.built(t.Context(), toPlace{files: files}, projectBooked{})
	if err != nil {
		t.Fatal(err)
	}
	want := "the lines for lint's own config come with its first build, after the approval: then `gragas init` shows them"
	if len(out.notes) != 1 || out.notes[0] != want {
		t.Errorf("said %q, want %q alone", out.notes, want)
	}
	// its setting's line waits too, so a person is not told one place now and
	// another after the approval
	if _, waits := (*o.ways)["lint"]; !waits {
		t.Error("the setting's line of a tool whose build waits is still said")
	}
}
