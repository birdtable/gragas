package plugins_test

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestJudgeBuildHoldsTheLinesOfAnAnswer: a person pastes a line into a config
// that may be a program. Risk: a plugin's answer puts its own text there.
func TestJudgeBuildHoldsTheLinesOfAnAnswer(t *testing.T) {
	t.Parallel()
	build := &plugin.ManifestBuild{Names: []string{"lint.conf", "lint.txt"}}
	located := plugin.Tool{Build: build, Locate: &plugin.Locate{Npm: &plugin.LocateNpm{}}}
	files := []plugin.BuiltFile{{Path: "lint.conf", Role: plugin.RoleBuilt}, {Path: "lint.txt", Role: plugin.RoleShown}}
	line := func(form plugin.LineForm, at, target string) plugin.AddLine {
		return plugin.AddLine{File: "a.cfg", At: at, Form: form, Target: target}
	}
	for _, c := range []struct {
		name string
		tool plugin.Tool
		line plugin.AddLine
		at   string
	}{
		{"one string", located, line(plugin.LineFormString, "/extends", "lint.conf"), ""},
		{"a list entry below the package", located, line(plugin.LineFormList, "/extends", "{build}/a/b.yml"), ""},
		{"a module", located, line(plugin.LineFormModule, "", "{build}/index.mjs"), ""},
		{"a shown file", located, line(plugin.LineFormString, "/extends", "lint.txt"), "/lines/0/target"},
		{"a file not in the answer", located, line(plugin.LineFormString, "/extends", "other.conf"), "/lines/0/target"},
		{"a quote", located, line(plugin.LineFormModule, "", "{build}/a';x('"), "/lines/0/target"},
		{"another hole", located, line(plugin.LineFormString, "/extends", "{home}/a"), "/lines/0/target"},
		{"a step up", located, line(plugin.LineFormString, "/extends", "{build}/a/../b"), "/lines/0/target"},
		{"an empty step", located, line(plugin.LineFormString, "/extends", "{build}//b"), "/lines/0/target"},
		{"a dot step", located, line(plugin.LineFormString, "/extends", "{build}/./b"), "/lines/0/target"},
		{"no package to be below", plugin.Tool{Build: build}, line(plugin.LineFormString, "/extends", "{build}/b"), "/lines/0/target"},
		{"a module of a built file", located, line(plugin.LineFormModule, "", "lint.conf"), "/lines/0/target"},
		{"a module that names a key", located, line(plugin.LineFormModule, "/extends", "{build}/index.mjs"), "/lines/0/at"},
	} {
		answer := plugin.BuildResponse{Files: files, Lines: []plugin.AddLine{c.line}}
		err := plugins.JudgeBuild(c.tool, nil, answer, func(string) bool { return true })
		var refused *plugin.AnswerError
		switch {
		case c.at == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.at != "" && (!errors.As(err, &refused) || refused.Path != c.at):
			t.Errorf("%s: %v, want a refusal at %s", c.name, err, c.at)
		}
	}
}
