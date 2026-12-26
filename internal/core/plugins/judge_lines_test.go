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
	located := plugin.Tool{Tool: "lint", Build: build, Locate: &plugin.Locate{Npm: &plugin.LocateNpm{}}}
	files := []plugin.BuiltFile{{Path: "lint.conf", Role: plugin.RoleBuilt}, {Path: "lint.txt", Role: plugin.RoleShown}}
	asked := []plugin.BuildPackage{{Folder: ""}, {Folder: "apps/web"}}
	line := func(form plugin.LineForm, at, target string) plugin.AddLine {
		return plugin.AddLine{File: "a.cfg", At: at, Form: form, Target: target}
	}
	str := func(target string) plugin.AddLine { return line(plugin.LineFormString, "/extends", target) }
	list := func(target string) plugin.AddLine { return line(plugin.LineFormList, "/extends", target) }
	module := func(target string) plugin.AddLine { return line(plugin.LineFormModule, "", target) }
	deep := func(folder, file, target string) plugin.AddLine {
		return plugin.AddLine{Folder: folder, File: file, At: "/extends", Form: plugin.LineFormString, Target: target}
	}
	const at = ".gragas/presets/lint/lint.conf"
	for _, c := range []struct {
		name string
		tool plugin.Tool
		line plugin.AddLine
		at   string
	}{
		{"one string", located, str(at), ""},
		{"one string from here", located, str("./" + at), ""},
		{"a list entry that is the folder", located, list(".gragas/presets/lint"), ""},
		{"a module", located, module("./" + at), ""},
		{"a line of a package", located, deep("apps/web", "apps/web/a.cfg", "../../"+at), ""},
		{"a list entry below the package", located, list("{build}/a/b.yml"), ""},
		{"a module of the npm package", located, module("{build}/index.mjs"), ""},
		{"a shown file", located, str(".gragas/presets/lint/lint.txt"), "/lines/0/target"},
		{"a file not in the answer", located, str(".gragas/presets/lint/other.conf"), "/lines/0/target"},
		{"a bare name", located, str("lint.conf"), "/lines/0/target"},
		{"another tool's folder", located, str(".gragas/presets/other/lint.conf"), "/lines/0/target"},
		{"the folder of all tools", located, list(".gragas/presets"), "/lines/0/target"},
		{"a folder as one string", located, str(".gragas/presets/lint"), "/lines/0/target"},
		{"an absolute path", located, str("/" + at), "/lines/0/target"},
		{"one step up too many", located, deep("apps/web", "apps/web/a.cfg", "../../../"+at), "/lines/0/target"},
		{"one step up too few", located, deep("apps/web", "apps/web/a.cfg", "../"+at), "/lines/0/target"},
		{"out of the project and back", located, str("../proj/" + at), "/lines/0/target"},
		{"through another folder", located, str("sub/../" + at), "/lines/0/target"},
		{"a module with no dot step first", located, module(at), "/lines/0/target"},
		{"a quote", located, module("{build}/a';x('"), "/lines/0/target"},
		{"another hole", located, str("{home}/a"), "/lines/0/target"},
		{"a step up below the package", located, str("{build}/a/../b"), "/lines/0/target"},
		{"an empty step", located, str("{build}//b"), "/lines/0/target"},
		{"a dot step", located, str("{build}/./b"), "/lines/0/target"},
		{"no package to be below", plugin.Tool{Tool: "lint", Build: build}, str("{build}/b"), "/lines/0/target"},
		{"a module that names a key", located, line(plugin.LineFormModule, "/extends", "{build}/index.mjs"), "/lines/0/at"},
		{"a folder that is no package", located, deep("apps/api", "apps/api/a.cfg", "../../"+at), "/lines/0/folder"},
		{"a file not below its folder", located, deep("apps/web", "a.cfg", at), "/lines/0/file"},
	} {
		answer := plugin.BuildResponse{Files: files, Lines: []plugin.AddLine{c.line}}
		err := plugins.JudgeBuild(c.tool, ".gragas/presets/lint", asked, answer, func(string) bool { return true })
		var refused *plugin.AnswerError
		switch {
		case c.at == "" && err != nil:
			t.Errorf("%s: %v", c.name, err)
		case c.at != "" && (!errors.As(err, &refused) || refused.Path != c.at):
			t.Errorf("%s: %v, want a refusal at %s", c.name, err, c.at)
		}
	}
}
